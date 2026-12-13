package doctor

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLookPathInPATHIgnoresCurrentDirectoryShadow(t *testing.T) {
	workDir := t.TempDir()
	binDir := t.TempDir()

	var want string
	if runtime.GOOS == "windows" {
		// 模拟旧版 0.3.x / 0.4.x 工程根目录下的 ega.cmd，复现 exec.LookPath 返回 exec.ErrDot 的场景。
		put(t, workDir, "ega.cmd", "@echo off\r\necho legacy\r\n")
		want = filepath.Join(binDir, "ega.exe")
		put(t, binDir, "ega.exe", "stub")
		t.Setenv("PATH", binDir)
	} else {
		shadow := filepath.Join(workDir, "ega")
		if err := os.WriteFile(shadow, []byte("#!/bin/sh\necho legacy\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		want = filepath.Join(binDir, "ega")
		if err := os.WriteFile(want, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", "."+string(os.PathListSeparator)+binDir)
	}

	t.Chdir(workDir)

	if _, err := exec.LookPath("ega"); !errors.Is(err, exec.ErrDot) {
		t.Fatalf("前置条件未触发 exec.ErrDot：got err=%v", err)
	}

	got, err := lookPathInPATH("ega")
	if err != nil {
		t.Fatalf("lookPathInPATH 应忽略当前目录并命中 PATH 中的 ega，却返回错误：%v", err)
	}
	if !sameFilePath(t, got, want) {
		t.Fatalf("lookPathInPATH 路径不符：got %q, want %q", got, want)
	}
}

func TestLookPathInPATHStillFailsWhenMissingFromPATH(t *testing.T) {
	workDir := t.TempDir()
	emptyBin := t.TempDir()

	if runtime.GOOS == "windows" {
		put(t, workDir, "ega.cmd", "@echo off\r\necho legacy\r\n")
		t.Setenv("PATH", emptyBin)
	} else {
		if err := os.WriteFile(filepath.Join(workDir, "ega"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", "."+string(os.PathListSeparator)+emptyBin)
	}

	t.Chdir(workDir)

	if _, err := lookPathInPATH("ega"); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("PATH 中不存在 ega 时应返回 ErrNotFound，got %v", err)
	}
}

func TestInspectCLIIgnoresLocalEgaCmd(t *testing.T) {
	workDir := t.TempDir()
	binDir := t.TempDir()

	if runtime.GOOS == "windows" {
		put(t, workDir, "ega.cmd", "@echo off\r\necho legacy wrapper\r\n")
		put(t, binDir, "ega.cmd", "@echo off\r\necho EGA Forge Host CLI 0.6.5\r\n")
		// 保留系统目录以便 cmd.exe 可执行 .cmd 桩脚本。
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		if err := os.WriteFile(filepath.Join(workDir, "ega"), []byte("#!/bin/sh\necho legacy\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(binDir, "ega"), []byte("#!/bin/sh\necho 'EGA Forge Host CLI 0.6.5'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", "."+string(os.PathListSeparator)+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}

	t.Chdir(workDir)

	check, version := InspectCLI("0.6.5")
	if check.Status != OK {
		t.Fatalf("InspectCLI 应返回 OK，got %+v", check)
	}
	if version != "0.6.5" {
		t.Fatalf("version 不符：got %q, want %q", version, "0.6.5")
	}
	if filepath.Dir(check.Path) != binDir {
		t.Fatalf("应解析到 PATH 目录 %q 中的 ega，got %q", binDir, check.Path)
	}
}

func TestSearchEnvPATHWindowsExtensions(t *testing.T) {
	binDir := t.TempDir()
	put(t, binDir, "ega.cmd", "cmd")
	put(t, binDir, "ega.exe", "exe")

	got, err := searchEnvPATH("ega", binDir, ".COM;.EXE;.BAT;.CMD", "windows")
	if err != nil {
		t.Fatalf("searchEnvPATH 失败：%v", err)
	}
	want := filepath.Join(binDir, "ega.exe")
	if !sameFilePath(t, got, want) {
		t.Fatalf("应按 PATHEXT 顺序优先命中 .exe：got %q, want %q", got, want)
	}
}

func sameFilePath(t *testing.T, a, b string) bool {
	t.Helper()
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}
