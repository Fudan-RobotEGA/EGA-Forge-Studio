package skill

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"egaforge/studio/internal/update"
)

type Project struct {
	Root, CLI, Forge string
	Legacy           bool
}

type Request struct {
	Operation string
	Names     []string
	Release   *Release
	Force     bool
}

// Status 和 Result 供脚本判断，Message 仅用于显示。
type Row struct {
	Name             string `json:"name"`
	Installed        string `json:"installed,omitempty"`
	InstalledRelease string `json:"installed_release,omitempty"`
	PreviousVersion  string `json:"previous_version,omitempty"`
	Available        *Entry `json:"available,omitempty"`
	Status           string `json:"status,omitempty"`
	Message          string `json:"message,omitempty"`
	Action           string `json:"action,omitempty"`
	Result           string `json:"result"`
	Applied          bool   `json:"applied"`
}

func (r *Row) state(code, text string) { r.Status, r.Message = code, text }

func (r *Row) skip(code, text string) {
	r.state(code, text)
	r.Result = "skipped"
}

type change struct {
	name, before string
	after        record // 卸载时为空
	source       *Release
	row          int
}

type Plan struct {
	Rows        []Row  `json:"skills"`
	Release     string `json:"release,omitempty"`
	CatalogOnly bool   `json:"catalog_only,omitempty"`
	project     Project
	lock        lockFile
	changes     []change
}

func (p *Plan) HasChanges() bool { return len(p.changes) != 0 }

func (p *Plan) Skipped() []string {
	var skipped []string
	for _, r := range p.Rows {
		if r.Result == "skipped" {
			skipped = append(skipped, r.Name+"："+r.Message)
		}
	}
	return skipped
}

func isDevVersion(version string) bool {
	lower := strings.ToLower(strings.TrimSpace(version))
	return lower == "" || lower == "dev" || strings.HasPrefix(lower, "dev-") || strings.HasSuffix(lower, "-dev")
}

func (p Project) incompatible(e Entry) string {
	if e.MinCLI != "" && !isDevVersion(p.CLI) {
		if cmp, ok := update.CompareSemver(p.CLI, e.MinCLI); !ok || cmp < 0 {
			return "需要 CLI >= " + e.MinCLI
		}
	}
	if p.Root == "" {
		return ""
	}
	if p.Legacy && !e.SupportsLegacy {
		return "不支持旧版工程"
	}
	if cmp, ok := update.CompareSemver(p.Forge, e.MinForge); e.MinForge != "" && (!ok || cmp < 0) {
		return "需要 Forge >= " + e.MinForge
	}
	return ""
}

// Validate 在访问上游前检查命令参数。
func (req Request) Validate() error {
	if req.Operation == "install" && len(req.Names) == 0 {
		return errors.New("请指定 Skill 名称")
	}
	for _, name := range req.Names {
		if !validName(name) {
			return fmt.Errorf("无效的 Skill 名称 %q，请使用 ega- 开头的小写英文、数字和连字符", name)
		}
	}
	return nil
}

func (req Request) selection() (map[string]bool, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, name := range req.Names {
		names[name] = true
	}
	switch req.Operation {
	case "list", "remove":
	case "info", "install", "update":
		if req.Release == nil {
			return nil, errors.New("请指定 Skills 仓库版本")
		}
	default:
		return nil, fmt.Errorf("未知操作 %q", req.Operation)
	}
	return names, nil
}

// BuildPlan 只读检查。工程外只浏览发布内容，不推断本地安装状态。
func BuildPlan(project Project, req Request) (*Plan, error) {
	names, err := req.selection()
	if err != nil {
		return nil, err
	}
	p := &Plan{project: project, Rows: []Row{}, CatalogOnly: project.Root == ""}
	if req.Release != nil {
		p.Release = req.Release.Tag
		if req.Operation == "list" {
			for name := range req.Release.Entries {
				names[name] = true
			}
		}
	}
	var root *os.Root
	if p.CatalogOnly {
		if req.Release == nil || (req.Operation != "list" && req.Operation != "info") {
			return nil, errors.New("请在 Forge 工程中执行，或使用 --root 指定工程根目录")
		}
	} else {
		root, err = os.OpenRoot(project.Root)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		p.lock, err = readLock(root)
		if err != nil {
			return nil, err
		}
		if req.Operation == "list" {
			dirs, err := fs.ReadDir(root.FS(), skillsDir)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			for _, dir := range dirs {
				if dir.IsDir() {
					names[dir.Name()] = true
				}
			}
		}
		if req.Operation == "list" || (req.Operation == "update" && len(names) == 0) {
			for name := range p.lock.Skills {
				names[name] = true
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		row := Row{Name: name, Result: "unchanged"}
		if err := p.inspect(root, &row, req); err != nil {
			return nil, fmt.Errorf("%s：%w", name, err)
		}
		p.Rows = append(p.Rows, row)
	}
	return p, nil
}

func (p *Plan) inspect(root *os.Root, row *Row, req Request) error {
	name := row.Name
	old, managed := p.lock.Skills[name]
	current := ""
	if managed {
		row.Installed, row.InstalledRelease = old.Version, old.Release
		var err error
		current, err = installedHash(root, name)
		if err != nil {
			return err
		}
		switch current {
		case "":
			row.state("missing", "目录缺失")
		case old.SHA256:
			row.state("installed", "已安装")
		default:
			row.state("modified", "本地有修改")
		}
	} else if root != nil {
		row.state("not_installed", "未安装")
		_, err := root.Lstat(filepath.Join(skillsDir, name))
		if err == nil {
			row.state("unmanaged", "非 EGA 安装")
			if req.Operation == "install" {
				return errors.New("目录已存在且非 EGA 安装，请先手动备份或移走")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if req.Operation == "remove" || req.Operation == "update" {
			return errors.New("该 Skill 未通过 EGA 安装")
		}
	}
	modified := managed && current != "" && current != old.SHA256
	if req.Operation == "remove" {
		if modified && !req.Force {
			return errors.New("本地有修改，请先备份；确认卸载请加 --force")
		}
		p.schedule(row, req.Operation, current, record{}, nil)
		return nil
	}
	src := req.Release
	if src == nil {
		return nil
	}
	entry, found := src.Entries[name]
	if !found {
		if req.Operation == "info" || req.Operation == "install" {
			return errors.New("当前仓库版本未包含该 Skill")
		}
		if managed {
			row.skip("unavailable", "仓库中不存在")
		}
		return nil
	}
	row.Available = &entry
	if req.Operation == "install" && managed {
		if current == "" {
			row.skip("missing", "目录缺失，可运行 ega skill update 重新拉取")
		}
		return nil // 重复安装保留已有版本及本地修改。
	}
	if reason := p.project.incompatible(entry); reason != "" {
		if req.Operation == "install" {
			return errors.New(reason)
		}
		row.skip("incompatible", reason)
		return nil
	}
	if !managed && req.Operation != "install" {
		return nil
	}
	if managed && old.Release == src.Tag && old.Commit != src.Commit {
		row.skip("release_conflict", "标签对应的提交与本地记录不一致")
		return nil
	}
	cmp, _ := update.CompareSemver(old.Version, entry.Version)
	if managed && cmp > 0 {
		row.skip("newer_installed", "已安装版本较新")
		return nil
	}
	// 同版本也校验发布内容，避免将改过内容却未提升版本的发布误判为最新。
	hash, err := src.inspect(name)
	if err != nil {
		return err
	}
	if managed {
		if cmp == 0 && hash != old.SHA256 {
			row.skip("version_conflict", "同版本内容与本地记录不一致，请核对仓库版本")
			return nil
		}
		if modified && !req.Force {
			row.skip("modified", "本地有修改")
			return nil
		}
		if current == old.SHA256 {
			if cmp == 0 {
				row.state("up_to_date", "已是最新")
				return nil
			}
			row.state("update_available", "可更新")
		}
	}
	if req.Operation == "install" || req.Operation == "update" {
		after := record{Version: entry.Version, Release: src.Tag, Commit: src.Commit, SHA256: hash}
		p.schedule(row, req.Operation, current, after, src)
	}
	return nil
}

func (p *Plan) schedule(row *Row, op, before string, after record, src *Release) {
	row.Action, row.Result = op, "planned"
	p.changes = append(p.changes, change{name: row.Name, before: before, after: after, source: src, row: len(p.Rows)})
}

// ExplicitConflict 在写入前阻止指定的更新只完成一部分。检查和全量更新可逐项展示原因。
func (p *Plan) ExplicitConflict() error {
	if skipped := p.Skipped(); len(skipped) > 0 {
		return fmt.Errorf("无法执行更新：%s", strings.Join(skipped, "；"))
	}
	return nil
}
