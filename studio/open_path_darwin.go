//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

// openLocalPath 使用 macOS 的 open 命令在 Finder 或默认应用中打开本地目录或文件。
func openLocalPath(path string) error {
	out, err := exec.Command("open", path).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("无法打开路径：%s", msg)
		}
		return fmt.Errorf("无法打开路径：%w", err)
	}
	return nil
}
