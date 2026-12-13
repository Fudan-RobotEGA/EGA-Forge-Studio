package skill

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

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

type Row struct {
	Name             string `json:"name"`
	Installed        string `json:"installed,omitempty"`
	InstalledRelease string `json:"installed_release,omitempty"`
	Available        *Entry `json:"available,omitempty"`
	Status           string `json:"status,omitempty"`
	Action           string `json:"action,omitempty"`
}

type change struct {
	name, before string
	after        record // 卸载时为空
}

type Plan struct {
	Rows        []Row  `json:"skills"`
	Release     string `json:"release,omitempty"`
	CatalogOnly bool   `json:"catalog_only,omitempty"`
	project     Project
	source      *Release
	lock        lockFile
	changes     []change
}

func (p *Plan) HasChanges() bool { return len(p.changes) != 0 }

func (p Project) incompatible(e Entry) string {
	if p.Legacy && !e.SupportsLegacy {
		return "不支持旧版工程"
	}
	if cmp, ok := update.CompareSemver(p.CLI, e.MinCLI); e.MinCLI != "" && (!ok || cmp < 0) {
		return "需要 CLI >= " + e.MinCLI
	}
	if cmp, ok := update.CompareSemver(p.Forge, e.MinForge); e.MinForge != "" && (!ok || cmp < 0) {
		return "需要 Forge >= " + e.MinForge
	}
	return ""
}

// Browse 只读发布目录，不访问当前目录的 .agents，也不推断工程的安装状态和 Forge 版本。
func Browse(req Request) (*Plan, error) {
	plan := &Plan{CatalogOnly: true, Rows: []Row{}}
	if req.Operation == "remove" {
		// 工程外没有可卸载的本地记录。
		return plan, nil
	}
	if req.Release == nil {
		return nil, errors.New("请指定 Skills 仓库版本")
	}
	plan.Release = req.Release.Tag
	names := req.Names
	if req.Operation == "list" || (req.Operation == "update" && len(names) == 0) {
		names = slices.Sorted(maps.Keys(req.Release.Entries))
	}
	for _, name := range names {
		e, ok := req.Release.Entries[name]
		if !ok || !validName(name) {
			return nil, fmt.Errorf("%s：所选版本未收录该 Skill", name)
		}
		if req.Operation == "install" {
			if _, err := req.Release.inspect(name); err != nil {
				return nil, fmt.Errorf("%s：%w", name, err)
			}
		}
		plan.Rows = append(plan.Rows, Row{Name: name, Available: &e})
	}
	return plan, nil
}

// BuildPlan 只读检查；逐项更新时跳过冲突，显式安装与卸载则先验证整批请求。
func BuildPlan(project Project, req Request) (*Plan, error) {
	root, err := os.OpenRoot(project.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	lock, err := readLock(root)
	if err != nil {
		return nil, err
	}
	plan := &Plan{project: project, source: req.Release, lock: lock, Rows: []Row{}}
	if req.Release != nil {
		plan.Release = req.Release.Tag
	}
	names := map[string]bool{}
	for _, name := range req.Names {
		if !validName(name) {
			return nil, fmt.Errorf("无效的 Skill 名称 %q，请使用 ega- 开头的小写英文、数字和连字符", name)
		}
		names[name] = true
	}
	switch req.Operation {
	case "list":
		if req.Release != nil {
			for name := range req.Release.Entries {
				names[name] = true
			}
		}
		dirs, err := fs.ReadDir(root.FS(), skillsDir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for _, dir := range dirs {
			if dir.IsDir() {
				names[dir.Name()] = true
			}
		}
	case "info", "install", "update":
		if req.Release == nil {
			return nil, errors.New("请指定 Skills 仓库版本")
		}
	case "remove":
	default:
		return nil, fmt.Errorf("未知操作 %q", req.Operation)
	}
	if req.Operation == "list" || (req.Operation == "update" && len(names) == 0) {
		for name := range lock.Skills {
			names[name] = true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		row, err := plan.inspect(root, name, req)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", name, err)
		}
		plan.Rows = append(plan.Rows, row)
	}
	return plan, nil
}

func (p *Plan) inspect(root *os.Root, name string, req Request) (Row, error) {
	old, managed := p.lock.Skills[name]
	row := Row{Name: name, Installed: old.Version, InstalledRelease: old.Release, Status: "未安装"}
	var current string
	var err error
	if managed {
		current, err = installedHash(root, name)
		if err != nil {
			return row, err
		}
		switch current {
		case "":
			row.Status = "目录缺失"
		case old.SHA256:
			row.Status = "已安装"
		default:
			row.Status = "本地有修改"
		}
	} else {
		_, err := root.Lstat(filepath.Join(skillsDir, name))
		if err == nil {
			row.Status = "非 EGA 安装"
			if req.Operation == "install" {
				return row, errors.New("同名路径已存在，请先自行备份并移走")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return row, err
		}
		if req.Operation == "remove" || req.Operation == "update" {
			return row, errors.New("该 Skill 未通过 EGA 安装")
		}
	}
	modified := managed && current != "" && current != old.SHA256
	if req.Operation == "remove" {
		if modified && !req.Force {
			return row, errors.New("本地有修改，请先备份，确认删除可加 --force")
		}
		row.Action = "remove"
		p.changes = append(p.changes, change{name: name, before: current})
		return row, nil
	}
	if p.source == nil {
		return row, nil
	}
	entry, found := p.source.Entries[name]
	if !found {
		if req.Operation == "info" || req.Operation == "install" {
			return row, errors.New("所选版本未收录该 Skill")
		}
		if managed {
			row.Status = "所选版本未收录"
		}
		return row, nil
	}
	row.Available = &entry
	if req.Operation == "install" && managed {
		return row, errors.New("已安装，请使用 ega skill update 更新或修复")
	}
	if reason := p.project.incompatible(entry); reason != "" {
		if req.Operation == "install" {
			return row, errors.New(reason)
		}
		row.Status = reason
		return row, nil
	}
	if managed && old.Local != p.source.Local {
		row.Status = "来源不同，跳过更新"
		return row, nil
	}
	if managed {
		cmp, _ := update.CompareSemver(old.Version, entry.Version)
		if cmp > 0 {
			row.Status = "已安装版本较新"
			return row, nil
		}
		if modified && !req.Force {
			return row, nil
		}
		if current == old.SHA256 && cmp == 0 {
			row.Status = "已是最新"
			return row, nil
		}
		if current == old.SHA256 {
			row.Status = "可更新"
		}
	}
	if req.Operation != "install" && req.Operation != "update" {
		return row, nil
	}
	hash, err := p.source.inspect(name)
	if err != nil {
		return row, err
	}
	if managed && old.Version == entry.Version && hash != old.SHA256 {
		return row, errors.New("同版本内容与锁文件不符，请核对发布版本")
	}
	row.Action = req.Operation
	p.changes = append(p.changes, change{name, current, record{entry.Version, p.source.Tag, p.source.Commit, hash, p.source.Local}})
	return row, nil
}
