//go:build linux

package main

import (
	"errors"
	"fmt"
	"os/exec"
)

// openLocalPath 使用 xdg-open 在 Linux 桌面环境中打开本地目录或文件。
// 采用非阻塞启动，避免部分桌面环境下子进程继承句柄导致界面卡顿。
func openLocalPath(path string) error {
	bin, err := exec.LookPath("xdg-open")
	if err != nil {
		return errors.New("未找到 xdg-open，请先安装 xdg-utils")
	}
	cmd := exec.Command(bin, path)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法打开路径：%w", err)
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}
