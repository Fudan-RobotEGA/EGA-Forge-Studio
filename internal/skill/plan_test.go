package skill

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, version string) *Release {
	t.Helper()
	dir := t.TempDir()
	catalog := "catalog_version = 1\n"
	for _, name := range []string{"ega-a", "ega-b"} {
		catalog += fmt.Sprintf("[skills.%s]\ntitle='标题'\ndescription='说明'\nversion='%s'\n", name, version)
		write(t, dir, "skills/"+name+"/SKILL.md", "---\nname: "+name+"\ndescription: test\n---\n"+version+"\n")
	}
	write(t, dir, "catalog.toml", catalog)
	r, err := LoadRelease(dir, "v"+version, strings.Repeat("a", 40), OfficialRepository)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mustPlan(t *testing.T, project Project, req Request) *Plan {
	t.Helper()
	plan, err := BuildPlan(project, req)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestRollbackAfterPreview(t *testing.T) {
	p := Project{Root: t.TempDir()}
	install := mustPlan(t, p, Request{Operation: "install", Names: []string{"ega-a", "ega-b"}, Release: fixture(t, "1.0.0")})
	if err := install.Apply(); err != nil {
		t.Fatal(err)
	}
	update := mustPlan(t, p, Request{Operation: "update", Release: fixture(t, "2.0.0")})
	// 模拟确认窗口期间编辑第二项：已替换的第一项需要连同锁文件一起恢复。
	write(t, p.Root, skillsDir+"/ega-b/extra.md", "edited")
	if err := update.Apply(); err == nil {
		t.Fatal("应拒绝覆盖预览后的改动")
	}
	rows := mustPlan(t, p, Request{Operation: "list"}).Rows
	if len(rows) != 2 || rows[0].Installed != "1.0.0" || rows[0].Status != "已安装" || rows[1].Status != "本地有修改" {
		t.Fatalf("%+v", rows)
	}
	if _, err := os.Stat(filepath.Join(p.Root, transaction)); !os.IsNotExist(err) {
		t.Fatal("临时目录未清理")
	}
}

func TestProtectLocalFiles(t *testing.T) {
	p := Project{Root: t.TempDir()}
	r := fixture(t, "1.0.0")
	req := Request{Operation: "install", Names: []string{"ega-a"}, Release: r}
	plan := mustPlan(t, p, req)
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(); err == nil {
		t.Fatal("锁文件变化后仍能复用旧计划")
	}
	dir := skillsDir + "/ega-a"
	data, err := os.ReadFile(filepath.Join(p.Root, dir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, p.Root, dir+"/SKILL.md", strings.ReplaceAll(string(data), "\n", "\r\n"))
	if got := mustPlan(t, p, Request{Operation: "list"}).Rows[0].Status; got != "已安装" {
		t.Fatal(got)
	}
	if err := os.RemoveAll(filepath.Join(p.Root, dir)); err != nil {
		t.Fatal(err)
	}
	repair := mustPlan(t, p, Request{Operation: "update", Release: r})
	if !repair.HasChanges() {
		t.Fatal("未识别缺失的目录")
	}
	if err := repair.Apply(); err != nil {
		t.Fatal(err)
	}
	write(t, p.Root, skillsDir+"/ega-b/mine.md", "mine")
	req.Names = []string{"ega-b"}
	if _, err := BuildPlan(p, req); err == nil {
		t.Fatal("应拒绝覆盖用户目录")
	}
	req.Operation = "remove"
	req.Force = true
	if _, err := BuildPlan(p, req); err == nil {
		t.Fatal("应拒绝卸载用户目录")
	}
}

func TestInvalidSourcesAndLock(t *testing.T) {
	p := Project{Root: t.TempDir(), CLI: "1.0.0", Forge: "0.5.0"}
	r := fixture(t, "1.0.0")
	for _, name := range []string{"../ega-a", "ega-a/b", "ega-a\\b", "ega--a", "ega-a.", "ega-A"} {
		if _, err := BuildPlan(p, Request{Operation: "install", Names: []string{name}, Release: r}); err == nil {
			t.Fatal(name)
		}
	}
	req := Request{Operation: "install", Names: []string{"ega-a"}, Release: r}
	orig := r.Entries["ega-a"]
	for _, e := range []Entry{{MinCLI: "2.0.0"}, {MinForge: "1.0.0"}} {
		r.Entries["ega-a"] = e
		if _, err := BuildPlan(p, req); err == nil {
			t.Fatal("应拒绝不兼容版本")
		}
	}
	r.Entries["ega-a"] = orig
	write(t, r.dir, "skills/ega-a/SKILL.md", "---\nname: ega-b\ndescription: test\n---\nwrong name")
	if _, err := BuildPlan(p, req); err == nil {
		t.Fatal("应拒绝错误的 frontmatter")
	}
	write(t, r.dir, "catalog.toml", "catalog_version=1\n[skills.'../outside']\nversion='1.0.0'\ntitle='a'\ndescription='b'")
	if _, err := LoadRelease(r.dir, r.Tag, r.Commit, OfficialRepository); err == nil {
		t.Fatal("未拦截非法名称")
	}
	write(t, p.Root, lockPath, "lock_version=1\n[skills.'../outside']\nversion='1.0.0'")
	if _, err := BuildPlan(p, Request{Operation: "list"}); err == nil {
		t.Fatal("忽略了无效锁文件")
	}
}

func TestRejectLinks(t *testing.T) {
	p := Project{Root: t.TempDir()}
	r := fixture(t, "1.0.0")
	req := Request{Operation: "install", Names: []string{"ega-a"}, Release: r}
	linkDir := func(parent, name string) {
		t.Helper()
		if runtime.GOOS == "windows" {
			// 目录联接无需 Windows 的符号链接创建权限。
			cmd := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", name, "..")
			cmd.Dir = parent
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("创建目录联接失败：%v：%s", err, out)
			}
		} else if err := os.Symlink("..", filepath.Join(parent, name)); err != nil {
			t.Fatal(err)
		}
	}
	linkDir(p.Root, ".agents")
	if _, err := BuildPlan(p, req); err == nil {
		t.Fatal("允许链接到工程外")
	}
	p.Root = t.TempDir()
	linkDir(filepath.Join(r.dir, "skills", "ega-a"), "link")
	if _, err := BuildPlan(p, req); err == nil {
		t.Fatal("允许源目录内存在链接")
	}
}
