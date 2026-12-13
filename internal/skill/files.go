package skill

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

const (
	skillsDir = ".agents/skills"
	lockPath  = ".agents/ega-skills.lock"
)

type record struct {
	Version    string `toml:"version"`
	Release    string `toml:"release"`
	Commit     string `toml:"commit"`
	SHA256     string `toml:"sha256"`
	Repository string `toml:"repository,omitempty"`
	Local      bool   `toml:"local,omitempty"` // 兼容早期只记录来源类型的锁文件。
}

type lockFile struct {
	Version int               `toml:"lock_version"`
	Skills  map[string]record `toml:"skills"`
}

func checkDir(root *os.Root, path string) error {
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s 必须是普通目录，请检查是否为链接", path)
	}
	return nil
}

func regularFile(root *os.Root, path string) ([]byte, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s 必须是普通文件", path)
	}
	return root.ReadFile(path)
}

func readLock(root *os.Root) (lockFile, error) {
	lock := lockFile{Skills: map[string]record{}}
	for _, dir := range []string{".agents", skillsDir} {
		if err := checkDir(root, dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			return lock, err
		}
	}
	data, err := regularFile(root, lockPath)
	if errors.Is(err, os.ErrNotExist) {
		return lock, nil
	}
	if err != nil {
		return lock, err
	}
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&lock)
	if err != nil {
		return lock, fmt.Errorf("解析 %s 失败：%w", lockPath, err)
	}
	if lock.Version != 1 || len(md.Undecoded()) != 0 {
		return lock, fmt.Errorf("%s 格式或版本不受支持", lockPath)
	}
	for name, rec := range lock.Skills {
		if !validName(name) || !stable(rec.Version) || !stable(rec.Release) || !commitPattern.MatchString(rec.Commit) || !hashPattern.MatchString(rec.SHA256) {
			return lock, fmt.Errorf("%s 中 %q 的记录无效", lockPath, name)
		}
	}
	return lock, nil
}

// treeHash 只校验文件路径和内容；权限在不同平台间有差异。文本统一换行，二进制按原始字节校验。
func treeHash(root *os.Root, dir string) (string, error) {
	h := sha256.New()
	base := filepath.ToSlash(dir)
	err := fs.WalkDir(root.FS(), base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == base && !d.IsDir() {
			return fmt.Errorf("%s 必须是普通目录", dir)
		}
		if d.IsDir() {
			return nil
		}
		data, err := regularFile(root, path)
		if err != nil {
			return err
		}
		if utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
			data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		}
		fmt.Fprintf(h, "%s\x00%x\n", strings.TrimPrefix(path, base+"/"), sha256.Sum256(data))
		return nil
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func installedHash(root *os.Root, name string) (string, error) {
	dir := filepath.Join(skillsDir, name)
	if err := checkDir(root, dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	return treeHash(root, dir)
}
