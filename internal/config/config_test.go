package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// studioRoot 定位 Studio 源码根目录。
func studioRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("定位 Studio 根目录失败: %v", err)
	}
	return root
}

// brokenFixture 覆盖各类校验规则的错误文案与出现顺序。
func TestBrokenFixtureMatchesExpectedErrors(t *testing.T) {
	source, err := os.ReadFile(filepath.Join(studioRoot(t), "testdata", "config", "broken.yaml"))
	if err != nil {
		t.Fatalf("读取测试配置失败: %v", err)
	}
	loaded, err := Parse(".", "data/broken.yaml", "broken", source)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	problems := Validate(loaded)
	got := make([]string, 0, len(problems))
	for _, problem := range problems {
		got = append(got, problem.Path+": "+problem.Message)
	}

	expectedSource, err := os.ReadFile(filepath.Join(studioRoot(t), "testdata", "config", "broken.errors.txt"))
	if err != nil {
		t.Fatalf("读取期望错误失败: %v", err)
	}
	want := make([]string, 0, 48)
	for _, line := range strings.Split(string(expectedSource), "\n") {
		if strings.TrimSpace(line) != "" {
			want = append(want, line)
		}
	}

	if len(got) != len(want) {
		t.Fatalf("问题数量 = %d，期望 %d\n实际：\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("第 %d 条不一致\n got: %s\nwant: %s", index+1, got[index], want[index])
		}
	}
}

func validateSources(t *testing.T, source string) map[string]string {
	t.Helper()
	loaded, err := Parse(".", "x.yaml", "robot", []byte(source))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	messages := map[string]string{}
	for _, problem := range Validate(loaded) {
		messages[problem.Path] = problem.Message
	}
	return messages
}

func TestValidateBmi088RejectsNonSensorFields(t *testing.T) {
	source := `schema_version: 1
devices:
  imu:
    type: bmi088
    port: can1
    tx_id: 0x200
    safety:
      timeout_ms: 100
      on_offline: ignore
`
	messages := validateSources(t, source)
	for _, path := range []string{"devices.imu.tx_id", "devices.imu.safety"} {
		if messages[path] != "不支持的配置字段" {
			t.Errorf("%s 应报告不支持的配置字段，实际 %q", path, messages[path])
		}
	}
	if messages["devices.imu.port"] != "BMI088 使用板上 SPI，不需要配置 port" {
		t.Errorf("port 报错不符: %q", messages["devices.imu.port"])
	}
}
