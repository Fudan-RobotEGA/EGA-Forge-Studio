package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"egaforge/studio/internal/skill"
)

// 复用 sync 的标签选择与浅拉取。来源仅取自 CLI 参数或官方地址，不执行工程锁文件中的指令。
func fetchSkills(opts skillOptions) (*skill.Release, func(), error) {
	url := skill.DefaultUpstream
	local := opts.upstream != ""
	if local {
		abs, err := filepath.Abs(opts.upstream)
		if err != nil {
			return nil, nil, err
		}
		if info, err := os.Stat(abs); err != nil || !info.IsDir() {
			return nil, nil, fmt.Errorf("--upstream 请指定本地 Skills Git 仓库目录：%s", abs)
		}
		url = abs
	}
	tags, err := listStableTagsWithin(os.TempDir(), url, updateGitTimeout)
	if err != nil {
		return nil, nil, fmt.Errorf("查询 Skills 仓库 %s 失败：%w", url, err)
	}
	if len(tags) == 0 {
		return nil, nil, errors.New("Skills 仓库还没有稳定版本标签（vX.Y.Z）")
	}
	tag, err := resolveSyncTargetTag(tags, opts.release)
	if err != nil {
		return nil, nil, err
	}
	dir, err := fetchUpstreamTagToTemp(url, tag.name)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	r, err := readSkillRelease(dir, tag.name, local)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return r, cleanup, nil
}

func readSkillRelease(dir, tag string, local bool) (*skill.Release, error) {
	// Windows 上 Git 可能把符号链接检出为文本文件，因此也要检查 Git 树中的原始模式。
	tree, err := gitCapture(dir, updateGitTimeout, nil, "ls-tree", "-r", "-z", "HEAD", "--", "skills", "catalog.toml")
	if err != nil {
		return nil, err
	}
	if tree.code != 0 {
		return nil, fmt.Errorf("读取 Skills 文件列表失败：%s", tree.stderr)
	}
	for line := range strings.SplitSeq(tree.stdout, "\x00") {
		if line != "" && !strings.HasPrefix(line, "100644 blob ") && !strings.HasPrefix(line, "100755 blob ") {
			return nil, errors.New("Skills 仓库中含链接或子模块，请仅使用普通文件")
		}
	}
	commit, err := gitCapture(dir, updateGitTimeout, nil, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	if commit.code != 0 {
		return nil, fmt.Errorf("读取 Skills 提交号失败：%s", commit.stderr)
	}
	return skill.LoadRelease(dir, tag, strings.TrimSpace(commit.stdout), local)
}
