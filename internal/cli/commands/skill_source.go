package commands

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/skill"
)

func loadSkillRelease(upstream, requested string, progress io.Writer) (*skill.Release, func(), error) {
	url := skill.DefaultUpstream
	if upstream != "" {
		abs, err := filepath.Abs(upstream)
		if err != nil {
			return nil, nil, err
		}
		dir, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, nil, fmt.Errorf("--upstream 请指定本地 Skills Git 仓库目录：%w", err)
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, nil, fmt.Errorf("--upstream 请指定本地 Skills Git 仓库目录：%s", abs)
		}
		url = dir
	}
	var pr *ui.Printer
	if progress != nil {
		pr = ui.NewWithWriters(progress, progress)
	}
	var tagSp *ui.Spinner
	if pr != nil {
		tagSp = pr.StartSpinner("正在查询 Skills 仓库稳定版本...")
	}
	tags, err := listStableTagsWithin(os.TempDir(), url, updateGitTimeout)
	if tagSp != nil {
		if err != nil {
			tagSp.Stop(ui.StatusError, "查询 Skills 仓库失败")
		} else {
			tagSp.Stop("", "")
		}
	}
	if err != nil {
		return nil, nil, fmt.Errorf("查询 Skills 仓库 %s 失败：%w", url, err)
	}
	if len(tags) == 0 {
		return nil, nil, errors.New("Skills 仓库还没有稳定版本标签（vX.Y.Z）")
	}
	tag, err := resolveSyncTargetTag(tags, requested)
	if err != nil {
		return nil, nil, err
	}
	var pullSp *ui.Spinner
	if pr != nil {
		pullSp = pr.StartSpinner(fmt.Sprintf("正在拉取 Skills 仓库 %s...", tag.name))
	}
	dir, err := fetchUpstreamTagToTemp(url, tag.name)
	if pullSp != nil {
		if err != nil {
			pullSp.Stop(ui.StatusError, fmt.Sprintf("拉取 Skills 仓库 %s 失败", tag.name))
		} else {
			pullSp.Stop(ui.StatusOK, fmt.Sprintf("已加载 Skills 仓库 %s", pr.Style.BrightCyan(tag.name)))
		}
	}
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	// Windows 上 Git 可能把符号链接检出为文本文件，因此也要检查 Git 树中的原始模式。
	tree, err := gitCapture(dir, updateGitTimeout, nil, "ls-tree", "-r", "-z", "HEAD", "--", "skills", "catalog.toml")
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	if tree.code != 0 {
		cleanup()
		return nil, nil, fmt.Errorf("读取 Skills 文件列表失败：%s", tree.stderr)
	}
	for line := range strings.SplitSeq(tree.stdout, "\x00") {
		if line != "" && !strings.HasPrefix(line, "100644 blob ") && !strings.HasPrefix(line, "100755 blob ") {
			cleanup()
			return nil, nil, errors.New("Skills 仓库包含符号链接或子模块，仅支持普通文件")
		}
	}
	commit, err := gitCapture(dir, updateGitTimeout, nil, "rev-parse", "HEAD")
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	if commit.code != 0 {
		cleanup()
		return nil, nil, fmt.Errorf("读取 Skills 提交号失败：%s", commit.stderr)
	}
	release, err := skill.LoadRelease(dir, tag.name, strings.TrimSpace(commit.stdout))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return release, cleanup, nil
}
