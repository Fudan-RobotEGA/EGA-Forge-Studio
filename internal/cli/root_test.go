package cli

import (
	"bytes"
	"strings"
	"testing"

	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/daq"
)

const testVersion = "0.1.2-dev"

func TestRootCommandRegistration(t *testing.T) {
	root := newRootCommand(&utils.Options{}, testVersion)
	for _, path := range [][]string{
		{"version"}, {"studio"}, {"update"}, {"init"}, {"sync"}, {"migrate"}, {"config"}, {"config", "generate"}, {"device"},
		{"debug"}, {"var"}, {"bench"}, {"firmware"}, {"doctor"},
		{"device", "ports"}, {"debug", "monitor"}, {"debug", "send"}, {"debug", "record"},
		{"bench", "run"}, {"bench", "report"}, {"firmware", "deploy"},
	} {
		command, remaining, err := root.Find(path)
		if err != nil || len(remaining) != 0 || command.Name() != path[len(path)-1] {
			t.Errorf("命令 %v 注册异常：command=%v remaining=%v err=%v", path, command, remaining, err)
		}
	}
}

func TestSyncAndUpdateCommandHelp(t *testing.T) {
	for _, tc := range []struct {
		cmd    string
		want   []string
		forbid string
	}{
		{"sync", []string{"ega sync [version]", "--yes", "--force"}, "ega update"},
		{"update", []string{"ega update [version]", "--check", "--cli-only", "--studio", "--force"}, ""},
	} {
		root := newRootCommand(&utils.Options{}, testVersion)
		var output bytes.Buffer
		root.SetOut(&output)
		root.SetErr(&output)
		root.SetArgs([]string{tc.cmd, "--help"})
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		help := output.String()
		for _, text := range tc.want {
			if !strings.Contains(help, text) {
				t.Errorf("%s 帮助缺少 %q：\n%s", tc.cmd, text, help)
			}
		}
		if tc.forbid != "" && strings.Contains(help, tc.forbid) {
			t.Fatalf("%s 帮助残留 %q：\n%s", tc.cmd, tc.forbid, help)
		}
	}
}

func TestRootGlobalOptionsAndVersion(t *testing.T) {
	previousTool := daq.ToolVersion
	t.Cleanup(func() { daq.ToolVersion = previousTool })
	version := "0.0.0-layout-test"
	settings := &utils.Options{}
	root := newRootCommand(settings, version)
	if daq.ToolVersion != version {
		t.Fatalf("Bench 元数据版本 = %q，期望 %q", daq.ToolVersion, version)
	}
	project := t.TempDir()
	if err := root.ParseFlags([]string{"--root", project, "--target", "test", "--format", "json", "--no-update-check"}); err != nil {
		t.Fatal(err)
	}
	want := utils.Options{Root: project, Target: "test", Format: "json", SkipUpdateCheck: true, CLIVersion: version}
	if *settings != want {
		t.Fatalf("全局选项 = %+v，期望 %+v", *settings, want)
	}
}
