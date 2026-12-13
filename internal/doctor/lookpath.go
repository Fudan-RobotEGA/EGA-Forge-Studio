package doctor

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// lookPathInPATH 在 PATH 中查找可执行文件，忽略当前工作目录中的同名文件。
// Windows 上 exec.LookPath 会先检查当前目录，若存在旧版工程的 ega.cmd 等文件，
// 会直接返回 exec.ErrDot 而不继续搜索 PATH，导致误报工具缺失。
func lookPathInPATH(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err == nil || !errors.Is(err, exec.ErrDot) {
		return path, err
	}
	return searchEnvPATH(name, os.Getenv("PATH"), os.Getenv("PATHEXT"), runtime.GOOS)
}

func searchEnvPATH(name, pathEnv, pathExt, goos string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return "", exec.ErrNotFound
	}
	var exts []string
	if goos == "windows" {
		exts = windowsPathExts(pathExt)
	}
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" || filepath.Clean(dir) == "." {
			continue
		}
		if goos == "windows" {
			if candidate, ok := findWindowsExecutable(dir, name, exts); ok {
				return candidate, nil
			}
			continue
		}
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", exec.ErrNotFound
}

func windowsPathExts(pathExt string) []string {
	if strings.TrimSpace(pathExt) == "" {
		return []string{".com", ".exe", ".bat", ".cmd"}
	}
	parts := strings.Split(pathExt, ";")
	exts := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, raw := range parts {
		ext := strings.ToLower(strings.TrimSpace(raw))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		if !seen[ext] {
			seen[ext] = true
			exts = append(exts, ext)
		}
	}
	if len(exts) == 0 {
		return []string{".com", ".exe", ".bat", ".cmd"}
	}
	return exts
}

func findWindowsExecutable(dir, name string, exts []string) (string, bool) {
	if strings.Contains(name, ".") {
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	for _, ext := range exts {
		candidate := filepath.Join(dir, name+ext)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	return "", false
}
