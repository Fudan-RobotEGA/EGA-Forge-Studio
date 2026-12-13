package commands

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"egaforge/studio/internal/skill"
)

// 核对旧锁文件来源时可能需要历史标签。同一标签只拉取一次，操作结束后统一清理。
type skillSource struct {
	url, repository string
	tags            []versionTag
	releases        map[string]*skill.Release
	dirs            []string
}

func newSkillSource(upstream string) (*skillSource, error) {
	s := &skillSource{url: skill.DefaultUpstream, repository: skill.OfficialRepository, releases: make(map[string]*skill.Release)}
	if upstream == "" {
		return s, nil
	}
	abs, err := filepath.Abs(upstream)
	if err != nil {
		return nil, err
	}
	dir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("--upstream 请指定本地 Skills Git 仓库目录：%w", err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("--upstream 请指定本地 Skills Git 仓库目录：%s", abs)
	}
	s.url = dir
	// 官方仓库的 HTTPS、SSH 克隆及子模块视为同一来源。其余本地仓库按实际路径隔离，锁文件中不写入机器路径。
	origin, err := gitCapture(dir, updateGitTimeout, nil, "config", "--local", "--get", "remote.origin.url")
	if err != nil {
		return nil, err
	}
	url := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(origin.stdout)), "/"), ".git")
	id := strings.ToLower(skill.OfficialRepository)
	switch url {
	case "https://github.com/" + id, "git@github.com:" + id, "ssh://git@github.com/" + id:
	default:
		if runtime.GOOS == "windows" {
			dir = strings.ToLower(dir)
		}
		s.repository = fmt.Sprintf("local:%x", sha256.Sum256([]byte(filepath.ToSlash(dir))))
	}
	return s, nil
}

func (s *skillSource) close() {
	for _, dir := range s.dirs {
		_ = os.RemoveAll(dir)
	}
}

func (s *skillSource) load(requested string) (*skill.Release, error) {
	if s.tags == nil {
		tags, err := listStableTagsWithin(os.TempDir(), s.url, updateGitTimeout)
		if err != nil {
			return nil, fmt.Errorf("查询 Skills 仓库 %s 失败：%w", s.url, err)
		}
		if len(tags) == 0 {
			return nil, errors.New("Skills 仓库还没有稳定版本标签（vX.Y.Z）")
		}
		s.tags = tags
	}
	tag, err := resolveSyncTargetTag(s.tags, requested)
	if err != nil {
		return nil, err
	}
	if r := s.releases[tag.name]; r != nil {
		return r, nil
	}
	dir, err := fetchUpstreamTagToTemp(s.url, tag.name)
	if err != nil {
		return nil, err
	}
	s.dirs = append(s.dirs, dir)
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
	r, err := skill.LoadRelease(dir, tag.name, strings.TrimSpace(commit.stdout), s.repository)
	if err != nil {
		return nil, err
	}
	s.releases[tag.name] = r
	return r, nil
}
