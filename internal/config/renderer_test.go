package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScaffoldProject(t *testing.T) {
	cases := []struct {
		name     string
		diskMain string
		wantMain string
	}{
		{"uses disk main template", "// template\n", "// template\n"},
		{"falls back to embedded main template", "", "ega::runtime::init()"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work := t.TempDir()
			if tc.diskMain != "" {
				appDir := filepath.Join(work, "app")
				if err := os.MkdirAll(appDir, 0o755); err != nil {
					t.Fatalf("创建目录失败: %v", err)
				}
				if err := os.WriteFile(filepath.Join(appDir, "main.cpp.template"), []byte(tc.diskMain), 0o644); err != nil {
					t.Fatalf("写入模板失败: %v", err)
				}
			}
			created, err := scaffoldProject(&Config{Root: work})
			if err != nil {
				t.Fatalf("补齐模板失败: %v", err)
			}
			if len(created) != len(scaffoldFiles)+1 {
				t.Errorf("应创建 %d 个文件，实际 %d", len(scaffoldFiles)+1, len(created))
			}
			again, err := scaffoldProject(&Config{Root: work})
			if err != nil || len(again) != 0 {
				t.Errorf("重复补齐应幂等，实际 len=%d err=%v", len(again), err)
			}
			mainSource, err := os.ReadFile(filepath.Join(work, "app", "main.cpp"))
			if err != nil || !strings.Contains(string(mainSource), tc.wantMain) {
				t.Errorf("main.cpp 内容不符: err=%v content=%q", err, string(mainSource))
			}
		})
	}
}
