package skill

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSkillCatalogCompatibility(t *testing.T) {
	r := fixture(t, "0.1.0")
	e := r.Entries["ega-a"]
	e.MinCLI = "99.0.0"
	r.Entries["ega-a"] = e
	p := Project{CLI: "0.6.8"}
	if _, err := BuildPlan(p, Request{Operation: "install", Names: []string{"ega-a"}, Release: r}); err == nil || !strings.Contains(err.Error(), "--root") {
		t.Fatal(err)
	}
	plan := mustPlan(t, p, Request{Operation: "list", Release: r})
	if plan.HasChanges() || len(plan.Rows) != 2 || plan.Rows[0].Status != "incompatible" {
		t.Fatalf("%+v", plan.Rows)
	}
}

func TestSkillInterruptedTransaction(t *testing.T) {
	p := Project{Root: t.TempDir()}
	r := fixture(t, "1.0.0")
	plan := mustPlan(t, p, Request{Operation: "install", Names: []string{"ega-a"}, Release: r})
	write(t, p.Root, transaction+"/old-ega-a/a.md", "backup")
	if err := plan.Apply(); err == nil || !strings.Contains(err.Error(), "临时目录") {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(p.Root, transaction, "old-ega-a", "a.md")); err != nil || string(b) != "backup" {
		t.Fatal("破坏了已有备份")
	}
}

func TestSkillExecutableMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不使用 Unix 文件执行位")
	}
	p := Project{Root: t.TempDir()}
	r := fixture(t, "1.0.0")
	const script = "ega-a/scripts/test.sh"
	write(t, r.dir, "skills/"+script, "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(r.dir, "skills", script), 0755); err != nil {
		t.Fatal(err)
	}
	plan := mustPlan(t, p, Request{Operation: "install", Names: []string{"ega-a"}, Release: r})
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(p.Root, skillsDir, script)); err != nil || info.Mode()&0100 == 0 {
		t.Fatal("脚本丢失执行权限", err)
	}
}
