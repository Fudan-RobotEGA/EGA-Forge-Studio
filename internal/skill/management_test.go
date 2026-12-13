package skill

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSkillPreviewCompatibility(t *testing.T) {
	r := fixture(t, "0.1.0")
	e := r.Entries["ega-a"]
	e.MinCLI, e.Recommended = "99.0.0", true
	r.Entries["ega-a"] = e
	p := Project{CLI: "0.6.8"}
	if _, err := BuildPlan(p, Request{Operation: "install", Names: []string{"ega-a"}, Release: r}); err == nil || !strings.Contains(err.Error(), "需要 CLI") {
		t.Fatal(err)
	}
	plan := mustPlan(t, p, Request{Operation: "install", All: true, Release: r})
	if plan.HasChanges() || len(plan.Rows) != 2 || plan.Rows[0].State != "incompatible" || plan.Rows[1].Result != "planned" {
		t.Fatalf("%+v", plan.Rows)
	}
	p.Root = t.TempDir()
	p.Legacy = true
	e = r.Entries["ega-b"]
	e.SupportsLegacy = true
	r.Entries["ega-b"] = e
	plan = mustPlan(t, p, Request{Operation: "install", All: true, Release: r})
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if plan.Rows[0].Applied || !plan.Rows[1].Applied {
		t.Fatalf("%+v", plan.Rows)
	}
}

func TestSkillLegacyLockAndRestore(t *testing.T) {
	p := Project{Root: t.TempDir()}
	old := fixture(t, "1.0.0")
	hash, err := old.inspect("ega-a")
	if err != nil {
		t.Fatal(err)
	}
	lock := fmt.Sprintf(`# 旧格式
lock_version = 1
[skills.ega-a]
version = "1.0.0"
release = "v1.0.0"
commit = %q
sha256 = %q
local = true
`, old.Commit, hash)
	write(t, p.Root, lockPath, lock)
	resolve := func(tag string) (*Release, error) {
		if tag != old.Tag {
			return nil, errors.New("未知标签")
		}
		return old, nil
	}
	plan := mustPlan(t, p, Request{Operation: "restore", Resolve: resolve})
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(p.Root, lockPath)); err != nil || string(b) != lock {
		t.Fatal("恢复应保留旧锁文件", err)
	}
	newer := fixture(t, "2.0.0")
	newer.Commit = strings.Repeat("b", 40)
	req := Request{Operation: "update", Release: newer, Resolve: resolve}
	old.Commit = strings.Repeat("c", 40)
	if got := mustPlan(t, p, req); got.HasChanges() || got.Rows[0].State != "source_mismatch" {
		t.Fatalf("%+v", got.Rows)
	}
	old.Commit = strings.Repeat("a", 40)
	plan = mustPlan(t, p, req)
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(p.Root, lockPath)); err != nil || !strings.Contains(string(b), OfficialRepository) || strings.Contains(string(b), "local = true") {
		t.Fatal(string(b), err)
	}
}

func TestSkillInterruptedTransactionAndRestoreDrift(t *testing.T) {
	p := Project{Root: t.TempDir()}
	r := fixture(t, "1.0.0")
	plan := mustPlan(t, p, Request{Operation: "install", Names: []string{"ega-a"}, Release: r})
	write(t, p.Root, transaction+"/old-ega-a/a.md", "backup")
	if err := plan.Apply(); err == nil || !strings.Contains(err.Error(), "备份") {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(p.Root, transaction, "old-ega-a", "a.md")); err != nil || string(b) != "backup" {
		t.Fatal("破坏了已有备份")
	}
	p.Root = t.TempDir()
	plan = mustPlan(t, p, Request{Operation: "install", Names: []string{"ega-a"}, Release: r})
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(p.Root, skillsDir, "ega-a")); err != nil {
		t.Fatal(err)
	}
	write(t, r.dir, "skills/ega-a/a.md", "changed")
	_, err := BuildPlan(p, Request{Operation: "restore", Force: true, Resolve: func(string) (*Release, error) { return r, nil }})
	if err == nil || !strings.Contains(err.Error(), "内容与锁文件不符") {
		t.Fatal(err)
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
