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
		Use: "skill", Short: "管理 Forge 工程中的 AI Agent Skills", Args: cobra.NoArgs,
		Example: strings.Join([]string{
			"  ega skill --all",
			"  ega skill install ega-guide ega-bench",
			"  ega skill update --check",
			"  ega skill remove ega-bench --dry-run",
		}, "\n"),
	}
	bindSkillCommand(cmd, "list", settings)
	for _, spec := range []struct {
		use, short string
		args       cobra.PositionalArgs
	}{
		{"list", "列出已安装或仓库中可用的 Skills", cobra.NoArgs},
		{"info <名称>", "查看 Skill 说明、版本和兼容要求", requireExactSkillArg("请指定 1 个 Skill 名称，例如：ega skill info ega-guide")},
		{"install <名称>...", "安装指定的 Skills（已安装的保持不变）", requireMinSkillArgs("请指定要安装的 Skill 名称，例如：ega skill install ega-guide")},
		{"update [名称]...", "更新指定或全部已安装的 Skills", cobra.ArbitraryArgs},
		{"remove <名称>...", "卸载已安装的 Skills", requireMinSkillArgs("请指定要卸载的 Skill 名称，例如：ega skill remove ega-guide")},
	} {
		child := &cobra.Command{Use: spec.use, Short: spec.short, Args: spec.args}
		bindSkillCommand(child, child.Name(), settings)
		cmd.AddCommand(child)
	}
	return cmd
}

func requireExactSkillArg(msg string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New(msg)
		}
		return nil
	}
}

func requireMinSkillArgs(msg string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) < 1 {
			return errors.New(msg)
		}
		return nil
	}
}

func bindSkillCommand(cmd *cobra.Command, op string, settings *utils.Options) {
	var opts skillOptions
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return runSkill(cmd.OutOrStdout(), settings, op, args, opts)
	}
	flags := cmd.Flags()
	if op != "remove" {
		flags.StringVar(&opts.upstream, "upstream", "", "指定本地 Skills Git 仓库路径")
		flags.StringVar(&opts.release, "release", "", "指定 Skills 仓库版本标签（默认最新稳定版）")
	}
	if op == "list" {
		flags.BoolVar(&opts.all, "all", false, "同时查看仓库中可用的 Skills")
	}
	if op == "update" {
		flags.BoolVar(&opts.check, "check", false, "仅检查可更新项，不写入文件")
		flags.BoolVar(&opts.force, "force", false, "强制覆盖 Skill 的本地修改")
	}
	if op == "remove" {
		flags.BoolVar(&opts.force, "force", false, "强制卸载含本地修改的 Skill")
	}
	if op != "list" && op != "info" {
		flags.BoolVar(&opts.dryRun, "dry-run", false, "仅预览变更，不修改文件")
		flags.BoolVar(&opts.yes, "yes", false, "跳过确认提示")
	}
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
	if project.Root == "" && op != "list" && op != "info" {
		return errors.New("请在 Forge 工程中执行，或使用 --root 指定工程根目录")
	}
	req := skill.Request{Operation: op, Names: args, Force: opts.force}
	if err := req.Validate(); err != nil {
		return err
	}
	query := op == "list" && (project.Root == "" || opts.all || opts.upstream != "" || opts.release != "")
	showedProgress := false
	if query || op == "info" || op == "install" || op == "update" {
		var progress io.Writer
		if !machine && opts.upstream == "" {
			progress = out
			showedProgress = true
		}
		release, cleanup, err := loadSkillRelease(opts.upstream, opts.release, progress)
		if err != nil {
			return err
		}
		defer cleanup()
		req.Release = release
	}
	plan, err := skill.BuildPlan(project, req)
	if err != nil {
		return err
	}
	if !machine {
		printSkills(out, plan, op, showedProgress)
	}
	// 显式点名的更新要么全部可执行，要么在写入之前中止。
	if op == "update" && len(args) > 0 && !preview {
		if err := plan.ExplicitConflict(); err != nil {
			if machine {
				if encodeErr := encodeSkills(out, settings.Format, plan, false, false); encodeErr != nil {
					return encodeErr
				}
			}
			return err
		}
	}
	applied := false
	if plan.HasChanges() && !preview {
		if !opts.yes {
			const hint = "非交互模式请加 --yes 确认，或使用 --dry-run 预览。"
			if machine {
				return errors.New(hint)
			}
			fmt.Fprintln(out)
			ok, err := confirmAction("确认执行以上操作？[y/N] ", hint)
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintf(out, "\n%s\n", utils.FormatStatus("INFO", "已取消操作。"))
				return nil
			}
		}
		if err := plan.Apply(); err != nil {
			return err
		}
		applied = true
	}
	if machine {
		return encodeSkills(out, settings.Format, plan, preview, applied)
	}
	if applied {
		fmt.Fprintf(out, "\n%s\n", utils.FormatStatus("OK", "操作完成，已更新 .agents/ega-skills.lock。"))
		if project.Legacy {
			fmt.Fprintln(out, utils.FormatStatus("INFO", "正式迁移前请先检查并提交 .agents/ 的改动，保持 Git 工作区干净。"))
		}
	} else if preview {
		fmt.Fprintf(out, "\n%s\n", utils.FormatStatus("INFO", "以上为预览结果，未修改任何文件。"))
	}
	return nil
}

func encodeSkills(out io.Writer, format string, plan *skill.Plan, preview, applied bool) error {
	enc := json.NewEncoder(out)
	if format == "jsonl" {
		for _, row := range plan.Rows {
			if err := enc.Encode(struct {
				skill.Row
				Release     string `json:"release,omitempty"`
				CatalogOnly bool   `json:"catalog_only,omitempty"`
				Preview     bool   `json:"preview"`
			}{row, plan.Release, plan.CatalogOnly, preview}); err != nil {
				return err
			}
		}
		return nil
	}
	return enc.Encode(struct {
		*skill.Plan
		Preview bool `json:"preview"`
		Applied bool `json:"applied"`
	}{plan, preview, applied})
}

func printSkills(out io.Writer, plan *skill.Plan, op string, showedProgress bool) {
	if showedProgress {
		fmt.Fprintln(out)
	}
	if op == "info" {
		r := plan.Rows[0]
		e := r.Available
		legacy := "否"
		if e.SupportsLegacy {
			legacy = "是"
		}
		fmt.Fprintf(out, "%s  %s · %s\n%s\n\n", r.Name, e.Version, e.Title, e.Description)
		printSkillField(out, "仓库版本", plan.Release)
		printSkillField(out, "最低 CLI", firstNonEmpty(e.MinCLI, "-"))
		printSkillField(out, "最低 Forge", firstNonEmpty(e.MinForge, "-"))
		printSkillField(out, "支持旧版工程", legacy)
		if !plan.CatalogOnly {
			state := r.Message
			if r.Installed != "" {
				state += "（" + r.Installed + "）"
			}
			printSkillField(out, "本地状态", state)
		} else if r.Message != "" {
			printSkillField(out, "兼容要求", r.Message)
		}
		return
	}
	hasHeader := false
	if plan.CatalogOnly {
		fmt.Fprintln(out, utils.FormatStatus("INFO", "当前不在 Forge 工程内，仅浏览仓库目录（指定 --root 可查看安装状态）"))
		hasHeader = true
	}
	if plan.Release != "" && !showedProgress {
		fmt.Fprintln(out, "仓库版本："+plan.Release)
		hasHeader = true
	}
	if len(plan.Rows) == 0 {
		if hasHeader {
			fmt.Fprintln(out)
		}
		fmt.Fprintln(out, utils.FormatStatus("INFO", "当前工程尚未安装 Skill，运行 ega skill list --all 查看可用列表。"))
		return
	}
	if hasHeader {
		fmt.Fprintln(out)
	}
	skipped := plan.Skipped()
	showStatus := !plan.CatalogOnly || len(skipped) > 0
	showDesc := op == "list" && plan.Release != ""
	showAction := plan.HasChanges() || op == "install" || op == "update"
	headers := []string{"名称"}
	if !plan.CatalogOnly {
		headers = append(headers, "已安装")
	}
	if plan.Release != "" {
		headers = append(headers, "可用版本")
	}
	if showStatus {
		headers = append(headers, "状态")
	}
	if showDesc {
		headers = append(headers, "说明")
	}
	if showAction {
		headers = append(headers, "操作")
	}
	actions := map[string]string{"install": "安装", "update": "更新", "remove": "卸载"}
	var rows [][]string
	for _, r := range plan.Rows {
		row := []string{r.Name}
		if !plan.CatalogOnly {
			row = append(row, firstNonEmpty(r.Installed, "-"))
		}
		if plan.Release != "" {
			version := "-"
			if r.Available != nil {
				version = r.Available.Version
			}
			row = append(row, version)
		}
		if showStatus {
			row = append(row, r.Message)
		}
		if showDesc {
			title := ""
			if r.Available != nil {
				title = r.Available.Title
			}
			row = append(row, title)
		}
		if showAction {
			action := firstNonEmpty(actions[r.Action], "无变化")
			if r.Result == "skipped" {
				action = "跳过"
			}
			row = append(row, action)
		}
		rows = append(rows, row)
	}
	fmt.Fprintln(out, utils.FormatTable(headers, rows))
	if showAction && len(skipped) > 0 {
		fmt.Fprintln(out)
		fmt.Fprintln(out, utils.FormatStatus("WARN", fmt.Sprintf("已跳过 %d 项：%s", len(skipped), strings.Join(skipped, "；"))))
	}
}

func printSkillField(out io.Writer, label, value string) {
	width := 0
	for _, r := range label {
		if r > 127 {
			width += 2
		} else {
			width++
		}
	}
	pad := max(2, 14-width)
	fmt.Fprintf(out, "  %s%s%s\n", label, strings.Repeat(" ", pad), value)
}
