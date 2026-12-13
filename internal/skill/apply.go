package skill

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// 在目标文件系统内暂存，目录同时防止两个 ega skill 进程交叉写入。
const transaction = ".agents/.ega-skill-txn"

func (p *Plan) Apply() (result error) {
	if !p.HasChanges() {
		return nil
	}
	root, err := os.OpenRoot(p.project.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Mkdir(".agents", 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := checkDir(root, ".agents"); err != nil {
		return err
	}
	if err := root.Mkdir(transaction, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("检测到未完成的操作 %s。请先确认其他 ega skill 进程已结束，再备份 .agents/，核对 old-* 备份、安装目录和锁文件后移走该临时目录并重试", transaction)
		}
		return fmt.Errorf("创建 %s 失败：%w", transaction, err)
	}
	var undo []func() error
	defer func() {
		if result != nil {
			var rollback error
			for i := len(undo) - 1; i >= 0; i-- {
				rollback = errors.Join(rollback, undo[i]())
			}
			if rollback != nil {
				result = errors.Join(result, fmt.Errorf("回滚未完成，备份保留在 %s：%w", transaction, rollback))
				return
			}
		}
		result = errors.Join(result, root.RemoveAll(transaction))
	}()
	lock, err := readLock(root)
	if err != nil {
		return err
	}
	if lock.Version != p.lock.Version || !maps.Equal(lock.Skills, p.lock.Skills) {
		return errors.New("锁文件已改变，请重新运行命令")
	}
	lock.Version = 1
	for _, c := range p.changes {
		if c.after.Version == "" {
			delete(lock.Skills, c.name)
			continue
		}
		if err := p.stage(root, c); err != nil {
			return err
		}
		lock.Skills[c.name] = c.after
	}
	// 精确恢复只补回文件，保留原锁文件（包括旧格式、注释及换行）。
	writeLock := !maps.Equal(lock.Skills, p.lock.Skills)
	if writeLock {
		var buf bytes.Buffer
		if err := toml.NewEncoder(&buf).Encode(lock); err != nil {
			return err
		}
		if err := root.WriteFile(transaction+"/lock", buf.Bytes(), 0644); err != nil {
			return err
		}
	}
	if err := root.MkdirAll(skillsDir, 0755); err != nil {
		return err
	}
	if err := checkDir(root, skillsDir); err != nil {
		return err
	}
	for _, c := range p.changes {
		current, err := installedHash(root, c.name)
		if err != nil {
			return err
		}
		if current != c.before {
			return fmt.Errorf("%s 在预览后发生变化，请重新运行命令", c.name)
		}
		dest := filepath.Join(skillsDir, c.name)
		if current != "" {
			backup := filepath.Join(transaction, "old-"+c.name)
			if err := root.Rename(dest, backup); err != nil {
				return err
			}
			undo = append(undo, func() error { return root.Rename(backup, dest) })
		}
		if c.after.Version != "" {
			if err := root.Rename(filepath.Join(transaction, c.name), dest); err != nil {
				return err
			}
			undo = append(undo, func() error { return root.RemoveAll(dest) })
		}
	}
	// 最后替换锁文件；此前任何一步失败都可从临时目录恢复原来的文件。
	if writeLock {
		if err := root.Rename(transaction+"/lock", lockPath); err != nil {
			return err
		}
	}
	for _, c := range p.changes {
		r := &p.Rows[c.row]
		r.PreviousVersion, r.Installed, r.InstalledRelease = r.Installed, c.after.Version, c.after.Release
		r.Applied = true
		r.Result = map[string]string{"install": "installed", "update": "updated", "remove": "removed", "restore": "restored"}[r.Action]
		if c.after.Version == "" {
			r.state("not_installed", "未安装")
		} else {
			r.state("installed", "已安装")
		}
	}
	return nil
}

func (p *Plan) stage(dest *os.Root, c change) error {
	src, err := os.OpenRoot(filepath.Join(c.source.dir, "skills", c.name))
	if err != nil {
		return err
	}
	defer src.Close()
	base := filepath.Join(transaction, c.name)
	err = fs.WalkDir(src.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(base, path)
		if d.IsDir() {
			return dest.Mkdir(target, 0755)
		}
		data, err := regularFile(src, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return dest.WriteFile(target, data, 0644|info.Mode().Perm()&0111)
	})
	if err != nil {
		return err
	}
	hash, err := treeHash(dest, base)
	if err != nil {
		return err
	}
	if hash != c.after.SHA256 {
		return fmt.Errorf("%s 的暂存内容校验失败", c.name)
	}
	return nil
}
