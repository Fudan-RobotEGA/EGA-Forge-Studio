// Package skill 管理 Forge 工程 .agents/skills 下由 EGA 安装的 Skill。
package skill

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"

	"egaforge/studio/internal/update"
)

const (
	OfficialRepository = "Fudan-RobotEGA/ega-forge-skills"
	DefaultUpstream    = "https://github.com/" + OfficialRepository
)

// Entry 的版本独立于整个仓库的发布标签。
type Entry struct {
	Title          string `toml:"title" json:"title"`
	Description    string `toml:"description" json:"description"`
	Version        string `toml:"version" json:"version"`
	MinCLI         string `toml:"min_cli" json:"min_cli,omitempty"`
	MinForge       string `toml:"min_forge" json:"min_forge,omitempty"`
	SupportsLegacy bool   `toml:"supports_legacy" json:"supports_legacy,omitempty"`
	Category       string `toml:"category" json:"category,omitempty"`
	Recommended    bool   `toml:"recommended" json:"recommended,omitempty"`
}

type Release struct {
	Tag, Commit string
	Repository  string
	Entries     map[string]Entry
	dir         string
}

var (
	namePattern   = regexp.MustCompile(`^ega-[a-z0-9]+(-[a-z0-9]+)*$`)
	commitPattern = regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`)
	hashPattern   = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

func validName(name string) bool { return len(name) <= 64 && namePattern.MatchString(name) }

func stable(version string) bool {
	_, err := update.NormalizeReleaseTag(version)
	return err == nil && strings.TrimSpace(version) == version
}

// LoadRelease 读取已检出的稳定版本，安装前再检查选中的 Skill 内容。
func LoadRelease(dir, tag, commit, repository string) (*Release, error) {
	if !stable(tag) || !commitPattern.MatchString(commit) {
		return nil, errors.New("Skills 仓库的版本标签或提交号无效")
	}
	var catalog struct {
		Version int              `toml:"catalog_version"`
		Skills  map[string]Entry `toml:"skills"`
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, err := regularFile(root, "catalog.toml")
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(data, &catalog); err != nil {
		return nil, fmt.Errorf("解析 catalog.toml 失败：%w", err)
	}
	if catalog.Version != 1 || len(catalog.Skills) == 0 {
		return nil, errors.New("catalog.toml 需要 catalog_version = 1 和非空的 skills 列表")
	}
	for name, item := range catalog.Skills {
		if !validName(name) || strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Description) == "" || !stable(item.Version) ||
			(item.MinCLI != "" && !stable(item.MinCLI)) || (item.MinForge != "" && !stable(item.MinForge)) {
			return nil, fmt.Errorf("catalog.toml 中 %q 的名称、说明或版本无效", name)
		}
	}
	return &Release{Tag: tag, Commit: commit, Repository: repository, Entries: catalog.Skills, dir: dir}, nil
}

func (r *Release) inspect(name string) (string, error) {
	root, err := os.OpenRoot(r.dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := checkDir(root, "skills"); err != nil {
		return "", err
	}
	dir := filepath.Join("skills", name)
	if err := checkDir(root, dir); err != nil {
		return "", err
	}
	data, err := regularFile(root, filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return "", err
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	body, header := bytes.CutPrefix(data, []byte("---\n"))
	meta, instructions, end := bytes.Cut(body, []byte("\n---\n"))
	var fields struct{ Name, Description string }
	if !header || !end || !utf8.Valid(data) || yaml.Unmarshal(meta, &fields) != nil || fields.Name != name ||
		strings.TrimSpace(fields.Description) == "" || utf8.RuneCountInString(fields.Description) > 1024 || len(bytes.TrimSpace(instructions)) == 0 {
		return "", fmt.Errorf("%s/SKILL.md 需要与目录同名的 name、有效的 description 和正文", name)
	}
	return treeHash(root, dir)
}
