//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"egaforge/studio/internal/update"
)

// ensureGUIPath 补充 macOS/Linux 桌面启动器下缺失的常用工具目录到 PATH，
// 避免从 Finder / Dock 或桌面图标启动时找不到 ega、Homebrew 或用户本地工具链。
func ensureGUIPath() {
	home, _ := os.UserHomeDir()
	egaHome, _ := update.EGAHomeDir()
	candidates := defaultUnixToolDirs(runtime.GOOS, home, egaHome)
	merged := mergePathEntries(os.Getenv("PATH"), candidates, isExistingDir)
	if merged != "" && merged != os.Getenv("PATH") {
		_ = os.Setenv("PATH", merged)
	}
}

func defaultUnixToolDirs(goos, home, egaHome string) []string {
	var dirs []string
	if strings.TrimSpace(egaHome) != "" {
		dirs = append(dirs, filepath.Join(egaHome, "cli"))
	}
	if strings.TrimSpace(home) != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, "bin"),
		)
	}
	if goos == "darwin" {
		dirs = append(dirs, "/opt/homebrew/bin", "/opt/homebrew/sbin")
	}
	dirs = append(dirs, "/usr/local/bin", "/usr/local/sbin")
	return dirs
}

func isExistingDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func mergePathEntries(current string, extra []string, exists func(string) bool) string {
	entries := filepath.SplitList(current)
	seen := make(map[string]bool, len(entries)+len(extra))
	out := make([]string, 0, len(entries)+len(extra))
	for _, entry := range entries {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		cleaned := filepath.Clean(trimmed)
		if seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		out = append(out, trimmed)
	}
	for _, dir := range extra {
		trimmed := strings.TrimSpace(dir)
		if trimmed == "" {
			continue
		}
		cleaned := filepath.Clean(trimmed)
		if seen[cleaned] {
			continue
		}
		if exists != nil && !exists(cleaned) {
			continue
		}
		seen[cleaned] = true
		out = append(out, cleaned)
	}
	return strings.Join(out, string(os.PathListSeparator))
}
