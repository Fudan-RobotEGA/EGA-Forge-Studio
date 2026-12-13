package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/skill"
)

func skillFixture(t *testing.T) (string, string) {
	t.Helper()
	initSyncTestGitEnv(t)
	t.Setenv("EGA_ROOT", "")
	project := t.TempDir()
	writeTestFile(t, project, "egaproject.toml", manifestWithUpstream("robot", "0.5.0", "", nil))
	upstream := filepath.Join(t.TempDir(), "Skills 仓库")
	if err := os.Mkdir(upstream, 0755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, upstream, "init", "--quiet")
	for _, version := range []string{"1.0.0", "1.1.0"} {
		writeTestFile(t, upstream, "catalog.toml", fmt.Sprintf(`catalog_version = 1
[skills.ega-guide]
title = "指南"
description = "了解 Forge"
version = "%s"
min_cli = "0.6.0"
min_forge = "0.5.0"
[skills.ega-migrate]
title = "迁移"
description = "迁移旧版工程"
version = "1.0.0"
supports_legacy = true
`, version))
		for _, name := range []string{"ega-guide", "ega-migrate"} {
			writeTestFile(t, upstream, "skills/"+name+"/SKILL.md", "---\nname: "+name+"\ndescription: 测试\n---\n使用说明\n")
		}
		writeTestFile(t, upstream, "skills/ega-guide/references/cli.md", version)
		gitIn(t, upstream, "add", ".")
		gitIn(t, upstream, "commit", "--quiet", "-m", version)
		gitIn(t, upstream, "tag", "v"+version)
	}
	gitIn(t, upstream, "tag", "v2.0.0-beta")
	return project, upstream
}

func skillCLI(t *testing.T, root string, wantErr string, args ...string) string {
	t.Helper()
	var buf bytes.Buffer
	cmd := NewSkillCommand(&utils.Options{Root: root, CLIVersion: "0.6.8", Format: "json"})
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	if wantErr != "" {
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("%v: want %q, got %v", args, wantErr, err)
		}
	} else if err != nil || !json.Valid(buf.Bytes()) {
		t.Fatalf("%v: %v\n%s", args, err, buf.String())
	}
	return buf.String()
}

func TestSkillOutsideProject(t *testing.T) {
	project, repo := skillFixture(t)
	// 将默认仓库映射到测试仓库，禁止测试访问外网。
	gitIn(t, repo, "config", "--global", "url."+filepath.ToSlash(repo)+".insteadOf", skill.DefaultUpstream)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	outside := t.TempDir()
	t.Chdir(outside)
	for _, args := range [][]string{
		{}, {"list"}, {"list", "--all", "--upstream", repo},
		{"list", "--upstream", repo, "--release", "v1.0.0"},
		{"info", "ega-guide"}, {"install", "ega-guide", "--dry-run", "--yes"},
		{"update", "--check"}, {"update", "ega-guide", "--dry-run"},
	} {
		got := skillCLI(t, "", "", args...)
		if !strings.Contains(got, `"catalog_only":true`) || !strings.Contains(got, "了解 Forge") || strings.Contains(got, `"status"`) || strings.Contains(got, `"applied":true`) {
			t.Fatalf("%v: %s", args, got)
		}
	}
	if got := skillCLI(t, "", "", "remove", "ega-guide", "--dry-run"); !strings.Contains(got, `"catalog_only":true`) {
		t.Fatal(got)
	}
	for _, op := range []string{"install", "update", "remove"} {
		skillCLI(t, "", "--root", op, "ega-guide", "--yes")
	}
	if _, err := os.Stat(filepath.Join(outside, ".agents")); !os.IsNotExist(err) {
		t.Fatal("工程外创建了 .agents")
	}
	// 指定工程时继续读取本地状态；已有清单错误也应正常报告。
	if got := skillCLI(t, project, "", "list"); strings.Contains(got, "catalog_only") || strings.Contains(got, "ega-guide") {
		t.Fatal(got)
	}
	skillCLI(t, filepath.Join(outside, "missing"), "--root", "list")
	writeTestFile(t, outside, "egaproject.toml", "[broken")
	skillCLI(t, "", "egaproject.toml", "list")
}

func TestSkillLifecycle(t *testing.T) {
	root, repo := skillFixture(t)
	manifest := readTestFile(t, root, "egaproject.toml")
	if got := skillCLI(t, root, "", "list", "--all", "--upstream", repo); !strings.Contains(got, `"release":"v1.1.0"`) {
		t.Fatal(got)
	}
	if got := skillCLI(t, root, "", "info", "ega-guide", "--upstream", repo); !strings.Contains(got, "了解 Forge") {
		t.Fatal(got)
	}
	skillCLI(t, root, "", "install", "ega-guide", "--upstream", repo, "--dry-run")
	skillCLI(t, root, "--yes", "install", "ega-guide", "--upstream", repo)
	if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatal("预览或未确认操作修改了工程")
	}
	skillCLI(t, root, "", "install", "ega-guide", "ega-migrate", "--release", "1.0.0", "--upstream", repo, "--yes")
	const file = ".agents/skills/ega-guide/references/cli.md"
	const lock = ".agents/ega-skills.lock"
	initial := readTestFile(t, root, lock)
	if !strings.Contains(initial, gitIn(t, repo, "rev-parse", "v1.0.0")) {
		t.Fatal(initial)
	}
	if got := skillCLI(t, root, "", "update", "--check", "--upstream", repo); !strings.Contains(got, "可更新") || !strings.Contains(got, "已是最新") {
		t.Fatal(got)
	}
	if readTestFile(t, root, file) != "1.0.0" || readTestFile(t, root, lock) != initial {
		t.Fatal("检查更新修改了工程")
	}
	writeTestFile(t, root, file, "local")
	writeTestFile(t, root, ".agents/skills/my-skill/SKILL.md", "custom")
	if got := skillCLI(t, root, "", "update", "--yes", "--upstream", repo); !strings.Contains(got, "本地有修改") || readTestFile(t, root, file) != "local" {
		t.Fatal(got)
	}
	skillCLI(t, root, "本地有修改", "remove", "ega-guide", "--yes")
	skillCLI(t, root, "", "update", "ega-guide", "--force", "--yes", "--upstream", repo)
	if readTestFile(t, root, file) != "1.1.0" {
		t.Fatal("更新失败")
	}
	t.Setenv("PATH", "")
	if got := skillCLI(t, root, ""); !strings.Contains(got, "my-skill") {
		t.Fatal(got)
	}
	skillCLI(t, root, "", "remove", "ega-guide", "ega-migrate", "--yes")
	if _, err := os.Stat(filepath.Join(root, file)); !os.IsNotExist(err) {
		t.Fatal("卸载后仍有文件")
	}
	if readTestFile(t, root, "egaproject.toml") != manifest || readTestFile(t, root, ".agents/skills/my-skill/SKILL.md") != "custom" {
		t.Fatal("工程文件被修改")
	}
	if got := skillCLI(t, root, "", "list"); strings.Contains(got, "ega-guide") {
		t.Fatal(got)
	}
}

func TestSkillRejectGitLinkEvenWhenCheckedOutAsText(t *testing.T) {
	root, repo := skillFixture(t)
	blob := gitIn(t, repo, "rev-parse", "HEAD:skills/ega-guide/references/cli.md")
	gitIn(t, repo, "update-index", "--add", "--cacheinfo", "120000,"+blob+",skills/ega-guide/link")
	gitIn(t, repo, "commit", "--quiet", "-m", "add link")
	gitIn(t, repo, "tag", "v1.2.0")
	skillCLI(t, root, "链接", "install", "ega-guide", "--upstream", repo, "--yes")
	if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatal("拒绝非法仓库时修改了工程")
	}
}

func TestSkillLegacyProject(t *testing.T) {
	_, repo := skillFixture(t)
	root := t.TempDir()
	for _, file := range []string{"_ega/a", "config/targets/a", "CMakeLists.txt"} {
		writeTestFile(t, root, file, "")
	}
	t.Chdir(filepath.Join(root, "config"))
	skillCLI(t, "", "不支持旧版工程", "install", "ega-guide", "--upstream", repo, "--yes")
	skillCLI(t, "", "", "install", "ega-migrate", "--upstream", repo, "--yes")
	if got := skillCLI(t, root, "", "list"); !strings.Contains(got, "ega-migrate") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(root, "egaproject.toml")); !os.IsNotExist(err) {
		t.Fatal("写入了清单")
	}
}
