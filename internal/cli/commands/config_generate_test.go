package commands

import (
	"os"
	"path/filepath"
	"testing"

	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/config"
)

func TestConfigGenerateAndCheckPerTarget(t *testing.T) {
	root := t.TempDir()
	const manifest = `manifest_version = 1

[project]
name = "CheckDemo"
type = "robot"

[forge]
version = "0.5.0"
min_cli = "0.4.0"

[targets]
default = "robot"

[targets.robot]
config = "config/targets/robot.yaml"
generated_dir = "app/generated/"
preset = "arm-release"
`
	if err := os.WriteFile(filepath.Join(root, config.ManifestFileName), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	targetsDir := filepath.Join(root, "config", "targets")
	if err := os.MkdirAll(targetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	minimal := "schema_version: 1\ndevices: {}\n"
	if err := os.WriteFile(filepath.Join(targetsDir, "robot.yaml"), []byte(minimal), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app", "main.cpp.template"), []byte("int main() { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) error {
		cmd := NewConfigCommand(&utils.Options{Root: root, Format: "human"})
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs(args)
		return cmd.Execute()
	}

	// 尚未生成时，--check 应严格报错。
	if err := run("generate", "--check"); err == nil {
		t.Fatal("尚未生成时 --check 应报错")
	}

	// 不传 target 时按 [targets].default 生成；显式 target 与默认目标等价。
	if err := run("generate"); err != nil {
		t.Fatalf("生成默认目标失败: %v", err)
	}
	if err := run("generate", "--check"); err != nil {
		t.Fatalf("检查默认目标失败: %v", err)
	}
	if err := run("generate", "--check", "robot"); err != nil {
		t.Fatalf("检查显式目标失败: %v", err)
	}

	// 篡改生成文件后 --check 报错。
	canHeader := filepath.Join(root, "app", "generated", "can_config.hpp")
	if err := os.WriteFile(canHeader, []byte("// drifted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run("generate", "--check", "robot"); err == nil {
		t.Fatal("生成目录内容漂移时 --check 应报错")
	}
}
