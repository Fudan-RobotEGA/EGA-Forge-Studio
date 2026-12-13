package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 覆盖项：匹配行可以停在三种状态——已应用、待应用、其它值。
//
// 三种都能应用：apply 把那一行的值改成声明值。换声明值因此不需要先把文件
// 退回 base——上一版声明留下的值也能直接改掉。这是修复前的死锁：文件停在
// 旧声明值上时，检查判定「当前值不匹配 base_value」，apply 跟着拒绝，
// 换个声明值就没有路可走了。

// overrideProject 造一个只有覆盖项的临时项目。
//
// current 是匹配行里现在写着的值，value 与 base 是配置里声明的值。
func overrideProject(t *testing.T, current string, value string, base string) string {
	t.Helper()
	root := t.TempDir()
	source := "void MX_USART1_UART_Init(void)\n{\n  huart1.Init.BaudRate = " +
		current + ";\n}\n"
	path := filepath.Join(root, "_third_party", "usart.c")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatalf("写入源文件失败: %v", err)
	}
	yaml := "schema_version: 1\noverrides:\n  uart1_baudrate:\n" +
		"    file: _third_party/usart.c\n" +
		"    match: huart1.Init.BaudRate\n" +
		"    value: " + value + "\n" +
		"    base_value: " + base + "\n"
	configPath := filepath.Join(root, "config", "targets", "robot.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(configPath, []byte(yaml), 0o644); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	if err := os.WriteFile(ManifestPath(root), []byte(validManifestSample), 0o644); err != nil {
		t.Fatalf("写入项目清单失败: %v", err)
	}
	return root
}

// overrideLoad 读回临时项目的配置。
func overrideLoad(t *testing.T, root string) *Config {
	t.Helper()
	loaded, err := Load(root, "robot")
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	return loaded
}

// overrideSource 读回被覆盖的源文件。
func overrideSource(t *testing.T, root string) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(root, "_third_party", "usart.c"))
	if err != nil {
		t.Fatalf("读取源文件失败: %v", err)
	}
	return string(source)
}

func TestCheckOverrides(t *testing.T) {
	for _, current := range []string{"115200", "3000000"} {
		root := overrideProject(t, current, "3000000", "115200")
		if problems := CheckOverrides(overrideLoad(t, root)); len(problems) > 0 {
			t.Errorf("current=%s 不该算问题: %v", current, problems)
		}
	}

	root := overrideProject(t, "115200", "3000000", "115200")
	if err := os.WriteFile(filepath.Join(root, "_third_party", "usart.c"), []byte("void other(void)\n{\n}\n"), 0o644); err != nil {
		t.Fatalf("写入源文件失败: %v", err)
	}
	if problems := CheckOverrides(overrideLoad(t, root)); len(problems) == 0 || !strings.Contains(problems[0], "必须恰好一行") {
		t.Errorf("match 定位不到行时应当报错: %v", problems)
	}

	root = overrideProject(t, "115200", "3000000", "115200")
	cfgPath := filepath.Join(root, "config", "targets", "robot.yaml")
	source, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("读取配置失败: %v", err)
	}
	if err := os.WriteFile(cfgPath, []byte(strings.Replace(string(source), "    base_value: 115200\n", "", 1)), 0o644); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	if problems := CheckOverrides(overrideLoad(t, root)); len(problems) == 0 || !strings.Contains(problems[0], "base_value") {
		t.Errorf("缺 base_value 时应当报错: %v", problems)
	}
}

func TestApplyOverrides(t *testing.T) {
	cases := []struct {
		name        string
		current     string
		declared    string
		wantChanged int
		wantLine    string
	}{
		{"writes declared", "115200", "3000000", 1, "BaudRate = 3000000;"},
		{"noop when applied", "3000000", "3000000", 0, "BaudRate = 3000000;"},
		// 修复前的死锁：文件里是上一版声明的值，声明又改回基准值。
		{"replaces previous declaration", "3000000", "115200", 1, "BaudRate = 115200;"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := overrideProject(t, tc.current, tc.declared, "115200")
			changed, err := ApplyOverrides(overrideLoad(t, root))
			if err != nil {
				t.Fatalf("应用失败: %v", err)
			}
			if len(changed) != tc.wantChanged {
				t.Errorf("changed=%d，期望 %d: %v", len(changed), tc.wantChanged, changed)
			}
			if got := overrideSource(t, root); !strings.Contains(got, tc.wantLine) {
				t.Errorf("期望包含 %q:\n%s", tc.wantLine, got)
			}
		})
	}
}

func TestOverrideStatusesReportsEachState(t *testing.T) {
	root := overrideProject(t, "115200", "3000000", "115200")
	statuses := OverrideStatuses(overrideLoad(t, root))
	if len(statuses) != 1 {
		t.Fatalf("应当有一个覆盖项，实际 %d 个", len(statuses))
	}
	status := statuses[0]
	if status.Current != "115200" || status.Declared != "3000000" || status.Base != "115200" {
		t.Errorf("状态不对: %+v", status)
	}
	if !status.AtBase || status.Applied {
		t.Errorf("应当是待应用状态: %+v", status)
	}
}

func TestFindOverrideValueRespectsNumberBoundary(t *testing.T) {
	// 115200 不能被当成 1152000 的一部分。
	line := "  huart1.Init.BaudRate = 1152000;"
	if index := findOverrideValue(line, 115200); index >= 0 {
		t.Errorf("115200 不该在 1152000 里被认出来（位置 %d）", index)
	}
	if index := findOverrideValue(line, 1152000); index < 0 {
		t.Error("应当找出 1152000")
	}
}
