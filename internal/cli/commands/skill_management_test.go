package commands

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/skill"
)

const skillLock = ".agents/ega-skills.lock"
const guideReference = ".agents/skills/ega-guide/references/cli.md"

func TestSkillBatchInstallAndResults(t *testing.T) {
	root, repo := skillFixture(t)
	for _, args := range [][]string{{"--upstream", repo}, {"list", "--upstream", repo}, {"--all", "--upstream", repo}} {
		if got := skillCLI(t, root, "", args...); !strings.Contains(got, "ega-migrate") {
			t.Fatal(got)
		}
	}
	jsonl := func(op, mode string) map[string]any {
		t.Helper()
		cmd := NewSkillCommand(&utils.Options{Root: root, CLIVersion: "0.6.8", Format: "jsonl"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		args := []string{op, "ega-guide", mode}
		if op == "install" {
			args = append(args, "--upstream", repo)
		}
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var row map[string]any
		if err := json.Unmarshal(out.Bytes(), &row); err != nil {
			t.Fatalf("%v: %s", err, out.String())
		}
		return row
	}
	preview := jsonl("install", "--dry-run")
	if preview["preview"] != true || preview["applied"] != false || preview["result"] != "planned" || preview["status"] != "not_installed" {
		t.Fatal(preview)
	}
	installed := jsonl("install", "--yes")
	if installed["preview"] != false || installed["applied"] != true || installed["result"] != "installed" || installed["status"] != "installed" || installed["installed"] != "1.1.0" {
		t.Fatal(installed)
	}
	writeTestFile(t, root, guideReference, "local edit")
	got := skillCLI(t, root, "", "install", "ega-guide", "ega-migrate", "--upstream", repo, "--yes")
	if !strings.Contains(got, `"result":"unchanged"`) || !strings.Contains(got, `"result":"installed"`) || readTestFile(t, root, guideReference) != "local edit" {
		t.Fatal(got)
	}
	got = skillCLI(t, root, "", "install", "ega-guide", "ega-migrate", "--upstream", repo, "--yes")
	if strings.Contains(got, `"applied":true`) {
		t.Fatal(got)
	}
	skillCLI(t, root, "本地有修改", "update", "ega-guide", "--upstream", repo, "--yes")
	skillCLI(t, root, "", "update", "ega-guide", "--upstream", repo, "--yes", "--force")
	removed := jsonl("remove", "--yes")
	if removed["result"] != "removed" || removed["applied"] != true || removed["installed"] != nil || removed["previous_version"] != "1.1.0" {
		t.Fatal(removed)
	}
}

func TestSkillUpdateRejectsOlderVersionsAndMovedTags(t *testing.T) {
	root, repo := skillFixture(t)
	skillCLI(t, root, "", "install", "ega-guide", "--release", "v1.0.0", "--upstream", repo, "--yes")
	skillCLI(t, root, "", "update", "ega-guide", "--upstream", repo, "--yes")
	lock := readTestFile(t, root, skillLock)
	if strings.Contains(lock, repo) || !strings.Contains(lock, "repository") {
		t.Fatal(lock)
	}
	skillCLI(t, root, "已安装版本较新", "update", "ega-guide", "--upstream", repo, "--release", "v1.0.0", "--yes", "--force")
	gitIn(t, repo, "tag", "-f", "v1.1.0", "v1.0.0")
	skillCLI(t, root, "提交与锁文件不符", "update", "ega-guide", "--upstream", repo, "--yes", "--force")
	if readTestFile(t, root, guideReference) != "1.1.0" || readTestFile(t, root, skillLock) != lock {
		t.Fatal("拒绝更新后仍修改了工程")
	}
}

func TestSkillDifferentSourcesAndContent(t *testing.T) {
	root, repo := skillFixture(t)
	other := t.TempDir()
	gitIn(t, other, "clone", "--quiet", repo, ".")
	skillCLI(t, root, "", "install", "ega-guide", "ega-migrate", "--release", "1.0.0", "--upstream", repo, "--yes")
	skillCLI(t, root, "来源不同", "update", "ega-guide", "--upstream", other, "--force", "--yes")
	writeTestFile(t, repo, "skills/ega-migrate/new.md", "changed without version bump")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-qm", "inconsistent content")
	gitIn(t, repo, "tag", "v1.2.0")
	got := skillCLI(t, root, "", "update", "--check", "--upstream", repo)
	if !strings.Contains(got, "version_conflict") || !strings.Contains(got, "update_available") {
		t.Fatal(got)
	}
	skillCLI(t, root, "同版本内容", "update", "ega-guide", "ega-migrate", "--force", "--yes", "--upstream", repo)
	if readTestFile(t, root, guideReference) != "1.0.0" {
		t.Fatal("指定更新发生了部分写入")
	}
	got = skillCLI(t, root, "", "update", "--yes", "--upstream", repo)
	if !strings.Contains(got, `"result":"skipped"`) || !strings.Contains(got, `"result":"updated"`) || readTestFile(t, root, guideReference) != "1.1.0" {
		t.Fatal(got)
	}
	gitIn(t, repo, "remote", "add", "origin", "git@github.com:"+skill.OfficialRepository+".git")
	src, err := newSkillSource(repo)
	if err != nil || src.repository != skill.OfficialRepository {
		t.Fatalf("官方克隆来源识别失败：%v", err)
	}
}
