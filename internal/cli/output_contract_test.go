package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
)

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	t.Setenv("NO_COLOR", "1")
	t.Setenv("FORCE_COLOR", "")
	cmd := newRootCommand(&utils.Options{}, "0.8.2")
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func makeContractFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"egaproject.toml": `manifest_version = 1
[project]
name = "HeroBot"
type = "robot"
[forge]
version = "0.5.0"
min_cli = "0.4.0"
[sync]
managed = ["_egadapter/"]
[targets]
default = "hero"
[targets.hero]
config = "config/targets/hero.yaml"
generated_dir = "app/generated"
preset = "arm-release"
`,
		"config/targets/hero.yaml": `schema_version: 1
devices: {}
fsm: [drive]
variables:
  chassis_vx:
    id: 1
    type: float32
    access: read_write
    units: m/s
    description: 底盘线速度
`,
		"config/fsm/drive.md": "```mermaid\nstateDiagram-v2\n    [*] --> idle\n    idle --> run : when(ready) via(enter_run)\n    run --> idle : timeout(500)\n```\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestVersionHumanAndJSON(t *testing.T) {
	root := makeContractFixture(t)
	human, err := runCLI(t, "--root", root, "version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(human, "0.8.2") || strings.Contains(human, "\x1b[") {
		t.Fatalf("version human 输出异常：%q", human)
	}

	rawJSON, err := runCLI(t, "--root", root, "--format", "json", "version")
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Version      string `json:"version"`
		Project      string `json:"project"`
		ForgeVersion string `json:"forgeVersion"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
		t.Fatalf("version json 解析失败：%v\n%s", err, rawJSON)
	}
	if payload.Version != "0.8.2" || payload.Project != "HeroBot" || payload.ForgeVersion != "0.5.0" {
		t.Fatalf("version json 字段异常：%+v", payload)
	}
}

func TestConfigShowCollapsesSyntheticViaAndSupportsJSON(t *testing.T) {
	root := makeContractFixture(t)
	human, err := runCLI(t, "--root", root, "config", "show")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(human, "__via_") {
		t.Fatalf("config show 应折叠内部 __via_* 状态：\n%s", human)
	}
	if !strings.Contains(human, "via enter_run") || !strings.Contains(human, "500ms") {
		t.Fatalf("config show 缺少折叠后的流转信息：\n%s", human)
	}
	if strings.Contains(human, "\x1b[") {
		t.Fatalf("NO_COLOR=1 时不应包含 ANSI 转义符：\n%s", human)
	}

	rawJSON, err := runCLI(t, "--root", root, "--format", "json", "config", "show")
	if err != nil || !json.Valid([]byte(rawJSON)) {
		t.Fatalf("config show --format json 异常：%v\n%s", err, rawJSON)
	}
}

func TestVarListAndCheckFormats(t *testing.T) {
	root := makeContractFixture(t)
	human, err := runCLI(t, "--root", root, "var", "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(human, "chassis_vx") || !strings.Contains(human, "0x01") || !strings.Contains(human, "底盘线速度") {
		t.Fatalf("var list human 输出异常：\n%s", human)
	}

	rawJSON, err := runCLI(t, "--root", root, "--format", "json", "var", "list")
	if err != nil || !json.Valid([]byte(rawJSON)) {
		t.Fatalf("var list --format json 异常：%v\n%s", err, rawJSON)
	}

	rawJSONL, err := runCLI(t, "--root", root, "--format", "jsonl", "var", "list")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(rawJSONL), "\n")
	if len(lines) != 1 || !json.Valid([]byte(lines[0])) {
		t.Fatalf("var list --format jsonl 异常：%q", rawJSONL)
	}

	checkJSON, err := runCLI(t, "--root", root, "--format", "json", "var", "check")
	if err != nil || !json.Valid([]byte(checkJSON)) {
		t.Fatalf("var check --format json 异常：%v\n%s", err, checkJSON)
	}
}

func TestUnsupportedAndInvalidFormatsRejected(t *testing.T) {
	root := makeContractFixture(t)
	cases := [][]string{
		{"--format", "yaml", "version"},
		{"--format", "jsonl", "version"},
		{"--root", root, "--format", "json", "firmware", "build"},
		{"--root", root, "--format", "json", "sync"},
		{"--root", root, "--format", "json", "migrate"},
		{"--format", "json", "studio"},
		{"--format", "json", "completion", "bash"},
		{"--format", "json", "update"},
	}
	for _, args := range cases {
		_, err := runCLI(t, args...)
		if err == nil {
			t.Errorf("参数 %v 应拒绝不支持的输出格式", args)
			continue
		}
		var errBuf bytes.Buffer
		ui.RenderError(&errBuf, "json", err)
		if !json.Valid(errBuf.Bytes()) {
			t.Errorf("参数 %v 错误渲染不是合法 JSON：%q", args, errBuf.String())
		}
	}
}
