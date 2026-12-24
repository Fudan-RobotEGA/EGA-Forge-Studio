package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScaffoldProject(t *testing.T) {
	work := t.TempDir()
	created, err := scaffoldProject(&Config{Root: work})
	if err != nil {
		t.Fatalf("补齐模板失败: %v", err)
	}
	if len(created) != len(scaffoldFiles) {
		t.Errorf("应创建 %d 个文件，实际 %d", len(scaffoldFiles), len(created))
	}
	again, err := scaffoldProject(&Config{Root: work})
	if err != nil || len(again) != 0 {
		t.Errorf("重复补齐应幂等，实际 len=%d err=%v", len(again), err)
	}
	mainSource, err := os.ReadFile(filepath.Join(work, "app", "main.cpp"))
	if err != nil || !strings.Contains(string(mainSource), "ega::runtime::init()") {
		t.Errorf("main.cpp 内容不符: err=%v content=%q", err, string(mainSource))
	}
}
