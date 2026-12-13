package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/config"
	"egaforge/studio/internal/migrate"
	"egaforge/studio/internal/skill"
)

type skillOptions struct {
	upstream, release              string
	all, yes, dryRun, check, force bool
}

// NewSkillCommand 管理当前工程下的 Agent Skills。
func NewSkillCommand(settings *utils.Options) *cobra.Command {
	cmd := &cobra.Command{
		Use: "skill", Short: "浏览 AI Agent Skills，或在 Forge 工程中安装和管理", Args: cobra.NoArgs,
		Example: strings.Join([]string{
			"  ega skill list --all",
			"  ega skill install ega-guide ega-bench",
			"  ega skill update --check",
			"  ega skill remove ega-bench --dry-run",
		}, "\n"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSkill(cmd.OutOrStdout(), settings, "list", nil, skillOptions{})
		},
	}
	for _, spec := range []struct {
		use, short string
		args       cobra.PositionalArgs
	}{
		{"list", "查看工程中的 Skills；工程外默认列出仓库中可用的 Skills", cobra.NoArgs},
		{"info <名称>", "查看 Skill 说明、版本和兼容要求", cobra.ExactArgs(1)},
		{"install <名称>...", "将 Skills 安装到 .agents/skills/", cobra.MinimumNArgs(1)},
		{"update [名称]...", "更新指定或全部已安装的 Skills，默认保留本地修改", cobra.ArbitraryArgs},
		{"remove <名称>...", "卸载通过 EGA 安装的 Skills", cobra.MinimumNArgs(1)},
	} {
		var opts skillOptions
		child := &cobra.Command{Use: spec.use, Short: spec.short, Args: spec.args,
			RunE: func(cmd *cobra.Command, args []string) error {
				return runSkill(cmd.OutOrStdout(), settings, cmd.Name(), args, opts)
			},
		}
		flags := child.Flags()
		if child.Name() != "remove" {
			flags.StringVar(&opts.upstream, "upstream", "", "改用本地 Skills Git 仓库路径")
			flags.StringVar(&opts.release, "release", "", "Skills 仓库发布标签，默认使用最新稳定版")
		}
		switch child.Name() {
		case "list":
			flags.BoolVar(&opts.all, "all", false, "同时查看仓库中可用的 Skills")
		case "install", "update", "remove":
			flags.BoolVar(&opts.dryRun, "dry-run", false, "仅预览，不修改工程文件")
			flags.BoolVar(&opts.yes, "yes", false, "跳过操作确认")
		}
		if child.Name() == "update" || child.Name() == "remove" {
			flags.BoolVar(&opts.force, "force", false, "允许覆盖或删除 Skill 的本地修改")
		}
		if child.Name() == "update" {
			flags.BoolVar(&opts.check, "check", false, "只检查更新，不修改工程文件")
		}
		cmd.AddCommand(child)
	}
	return cmd
}

func skillProject(settings utils.Options) (skill.Project, error) {
	project := skill.Project{CLI: settings.CLIVersion}
	explicit := firstNonEmpty(strings.TrimSpace(settings.Root), strings.TrimSpace(os.Getenv("EGA_ROOT")))
	if explicit != "" {
		root, err := filepath.Abs(explicit)
		if err != nil {
			return project, err
		}
		if migrate.IsLegacyProject(root) {
			project.Root = root
		}
	} else {
		cwd, err := os.Getwd()
		if err != nil {
			return project, err
		}
		project.Root, _ = migrate.FindLegacyRoot(cwd)
		if project.Root == "" {
			// 只在自动查找且没有工程时浏览目录；显式路径和已有清单仍按原规则校验。
			settings.Root, err = config.FindProjectRoot(cwd)
			if err != nil {
				return project, nil
			}
		}
	}
	if project.Root != "" {
		project.Legacy = true
		project.Forge = migrate.ReadLegacyVersion(project.Root)
		return project, nil
	}
	manifest, err := utils.ProjectManifest(&settings)
	if err != nil {
		return project, err
	}
	project.Root, project.Forge = manifest.Root, manifest.Forge.Version
	return project, nil
}

func runSkill(out io.Writer, settings *utils.Options, op string, args []string, opts skillOptions) error {
	project, err := skillProject(*settings)
	if err != nil {
		return err
	}
	machine := settings.Format == "json" || settings.Format == "jsonl"
	if !machine && settings.Format != "" && settings.Format != "human" {
		return fmt.Errorf("未知输出格式 %q", settings.Format)
	}
	preview := opts.dryRun || opts.check
	if project.Root == "" {
		if op != "list" && op != "info" && !preview {
			return errors.New("请在 Forge 工程中执行，或使用 --root 指定工程根目录")
		}
		opts.all = op == "list"
	}
	req := skill.Request{Operation: op, Names: args, Force: opts.force}
	if op == "list" && !opts.all && (opts.upstream != "" || opts.release != "") {
		return errors.New("查看上游仓库请加 --all")
	}
	if opts.all || op == "info" || op == "install" || op == "update" {
		release, cleanup, err := fetchSkills(opts)
		if err != nil {
			return err
		}
		defer cleanup()
		req.Release = release
	}
	var plan *skill.Plan
	if project.Root == "" {
		plan, err = skill.Browse(req)
	} else {
		plan, err = skill.BuildPlan(project, req)
	}
	if err != nil {
		return err
	}
	if !machine {
		printSkills(out, plan, op)
	}
	applied := false
	if plan.HasChanges() && !preview {
		if !opts.yes {
			const hint = "非交互模式请加 --yes 确认，或使用 --dry-run 预览。"
			if machine {
				return errors.New(hint)
			}
			ok, err := confirmAction("确认执行以上操作？[y/N] ", hint)
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(out, "已取消。")
				return nil
			}
		}
		if err := plan.Apply(); err != nil {
			return err
		}
		applied = true
	}
	if machine {
		enc := json.NewEncoder(out)
		if settings.Format == "jsonl" {
			for _, row := range plan.Rows {
				if err := enc.Encode(row); err != nil {
					return err
				}
			}
			return nil
		}
		return enc.Encode(struct {
			*skill.Plan
			Applied bool `json:"applied"`
		}{plan, applied})
	}
	if applied {
		fmt.Fprintln(out, "操作完成，已更新 .agents/ega-skills.lock。")
		if project.Legacy {
			fmt.Fprintln(out, "提示：正式迁移前请先检查并提交 .agents/ 的改动，保持 Git 工作区干净。")
		}
	} else if preview {
		fmt.Fprintln(out, "以上为预览，未修改工程。")
	}
	return nil
}

func printSkills(out io.Writer, plan *skill.Plan, op string) {
	if plan.Release != "" {
		fmt.Fprintln(out, "Skills 仓库版本："+plan.Release)
	}
	if plan.CatalogOnly {
		switch op {
		case "remove":
			fmt.Fprintln(out, "当前目录不在 Forge 工程中。请使用 --root 指定工程，查看卸载计划。")
			return
		case "update":
			fmt.Fprintln(out, "当前仅列出仓库中的版本。使用 --root 指定工程可与已安装版本比较。")
		default:
			fmt.Fprintln(out, "当前仅浏览 Skills 仓库。使用 --root 指定工程可查看安装状态和兼容性。")
		}
	}
	if len(plan.Rows) == 0 {
		fmt.Fprintln(out, "尚未安装 Skill。运行 ega skill list --all 查看可用的 Skills。")
		return
	}
	if op == "info" {
		r := plan.Rows[0]
		e := r.Available
		legacy := "否"
		if e.SupportsLegacy {
			legacy = "是"
		}
		fmt.Fprintf(out, "%s %s · %s\n%s\n", r.Name, e.Version, e.Title, e.Description)
		fmt.Fprintf(out, "最低 CLI：%s  最低 Forge：%s  支持旧版工程：%s\n", firstNonEmpty(e.MinCLI, "-"), firstNonEmpty(e.MinForge, "-"), legacy)
		if !plan.CatalogOnly {
			fmt.Fprintf(out, "已安装：%s  当前状态：%s\n", firstNonEmpty(r.Installed, "-"), r.Status)
		}
		return
	}
	headers := []string{"名称"}
	if !plan.CatalogOnly {
		headers = append(headers, "已安装", "当前状态")
	}
	if plan.Release != "" {
		headers = append(headers, "可用版本", "说明")
	}
	if plan.HasChanges() {
		headers = append(headers, "计划")
	}
	actions := map[string]string{"install": "安装", "update": "更新", "remove": "卸载"}
	var rows [][]string
	for _, r := range plan.Rows {
		row := []string{r.Name}
		if !plan.CatalogOnly {
			row = append(row, firstNonEmpty(r.Installed, "-"), r.Status)
		}
		if plan.Release != "" {
			version, title := "-", ""
			if e := r.Available; e != nil {
				version, title = e.Version, e.Title
			}
			row = append(row, version, title)
		}
		if plan.HasChanges() {
			row = append(row, actions[r.Action])
		}
		rows = append(rows, row)
	}
	fmt.Fprintln(out, utils.FormatTable(headers, rows))
}
