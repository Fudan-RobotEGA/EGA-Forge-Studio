package commands

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/config"
)

// NewConfigCommand 创建配置检查、生成与维护命令组。
func NewConfigCommand(settings *utils.Options) *cobra.Command {
	configCommand := &cobra.Command{
		Use:   "config",
		Short: "检查、生成和维护项目 YAML 配置",
	}
	configCommand.AddCommand(
		&cobra.Command{
			Use:   "check [target]",
			Short: "校验目标配置并报告字段错误",
			RunE: func(cmd *cobra.Command, args []string) error {
				return runConfigCheck(cmd, settings, targetFrom(settings, args))
			},
		},
		&cobra.Command{
			Use:   "show [target]",
			Short: "显示目标配置、状态机流转和校验状态",
			RunE: func(cmd *cobra.Command, args []string) error {
				return runConfigShow(cmd, settings, targetFrom(settings, args))
			},
		},
		newConfigGenerateCommand(settings),
		newConfigOverrideCommand(settings, false),
		newConfigOverrideCommand(settings, true),
	)
	return configCommand
}

func targetFrom(settings *utils.Options, args []string) string {
	if len(args) > 0 && args[0] != "" {
		return args[0]
	}
	if settings != nil && settings.Target != "" {
		return settings.Target
	}
	return ""
}

func resolveConfig(settings *utils.Options, target string) (*config.Config, error) {
	manifest, err := utils.ProjectManifest(settings)
	if err != nil {
		return nil, err
	}
	return config.LoadFromManifest(manifest, target)
}

func runConfigCheck(cmd *cobra.Command, settings *utils.Options, target string) error {
	format, err := ui.ParseFormat(settings.Format, "ega config check", ui.FormatHuman, ui.FormatJSON)
	if err != nil {
		return err
	}
	loaded, err := resolveConfig(settings, target)
	if err != nil {
		return err
	}
	problems := config.Validate(loaded)
	if err := config.CheckGenerationPaths(loaded); err != nil {
		problems = append(problems, config.Error{Path: "generated_dir", Message: err.Error()})
	} else if err := config.CheckTargetIncludes(loaded); err != nil {
		problems = append(problems, config.Error{Path: "generated_dir", Message: err.Error()})
	}
	problems = append(problems, config.CheckFsmWiring(loaded)...)

	if format == ui.FormatJSON {
		type problemJSON struct {
			Path    string `json:"path"`
			Message string `json:"message"`
		}
		items := make([]problemJSON, 0, len(problems))
		for _, prob := range problems {
			items = append(items, problemJSON{Path: prob.Path, Message: prob.Message})
		}
		if err := ui.WriteJSON(cmd.OutOrStdout(), struct {
			Target   string        `json:"target"`
			Path     string        `json:"path"`
			Valid    bool          `json:"valid"`
			Problems []problemJSON `json:"problems"`
		}{loaded.Target, loaded.Path, len(problems) == 0, items}); err != nil {
			return err
		}
		if len(problems) > 0 {
			return ui.NewError("配置校验失败", "")
		}
		return nil
	}

	p := ui.New(cmd)
	if len(problems) == 0 {
		p.Status(ui.StatusOK, fmt.Sprintf("目标 %s 配置有效", p.Style.Bold(loaded.Target)))
		return nil
	}
	p.Status(ui.StatusError, fmt.Sprintf("目标 %s 发现 %d 个配置问题", p.Style.Bold(loaded.Target), len(problems)))
	items := make([]string, 0, len(problems))
	for _, problem := range problems {
		items = append(items, p.Style.BrightYellow(problem.Path)+p.Style.Dim("：")+problem.Message)
	}
	p.TreeItems(items)
	return ui.NewError("配置校验失败", fmt.Sprintf("修复 %s 后可重新运行 ega config check %s", loaded.Path, loaded.Target))
}

func runConfigShow(cmd *cobra.Command, settings *utils.Options, target string) error {
	format, err := ui.ParseFormat(settings.Format, "ega config show", ui.FormatHuman, ui.FormatJSON)
	if err != nil {
		return err
	}
	loaded, err := resolveConfig(settings, target)
	if err != nil {
		return err
	}
	problems := config.Validate(loaded)
	machines := loaded.FsmMachines()

	if format == ui.FormatJSON {
		type edgeJSON struct {
			From      string `json:"from"`
			To        string `json:"to"`
			When      string `json:"when,omitempty"`
			TimeoutMs int64  `json:"timeoutMs,omitempty"`
			Via       string `json:"via,omitempty"`
		}
		type fsmJSON struct {
			Name     string     `json:"name"`
			Initial  string     `json:"initial"`
			States   []string   `json:"states"`
			Edges    []edgeJSON `json:"edges"`
			Warnings []string   `json:"warnings,omitempty"`
		}
		fsmList := make([]fsmJSON, 0, len(machines))
		for _, m := range machines {
			edges := make([]edgeJSON, 0, len(m.Edges))
			for _, e := range m.Edges {
				edges = append(edges, edgeJSON{From: e.From, To: e.To, When: e.When, TimeoutMs: e.TimeoutMs, Via: e.Via})
			}
			fsmList = append(fsmList, fsmJSON{
				Name: m.Name, Initial: m.Initial, States: m.Order, Edges: edges, Warnings: m.Warnings,
			})
		}
		return ui.WriteJSON(cmd.OutOrStdout(), struct {
			Target       string    `json:"target"`
			Path         string    `json:"path"`
			ProblemCount int       `json:"problemCount"`
			Machines     []fsmJSON `json:"machines"`
		}{loaded.Target, loaded.Path, len(problems), fsmList})
	}

	p := ui.New(cmd)
	p.TitleBar("配置目标 "+loaded.Target, loaded.Path)
	statusText := p.StatusBadge(ui.StatusOK) + " 有效（0 个问题）"
	if len(problems) > 0 {
		statusText = p.StatusBadge(ui.StatusWarn) + fmt.Sprintf(" 发现 %d 个问题", len(problems))
	}
	pairs := [][2]string{
		{"配置文件", loaded.Path},
		{"校验状态", statusText},
	}
	if len(machines) > 0 {
		names := make([]string, 0, len(machines))
		for _, m := range machines {
			names = append(names, fmt.Sprintf("%s（%d 状态 / %d 边）", m.Name, len(visibleFSMStates(m)), len(collapseFSMEdges(m))))
		}
		pairs = append(pairs, [2]string{"状态机", strings.Join(names, "、")})
	}
	p.KV(pairs)

	for _, machine := range machines {
		p.Section("状态机 · " + machine.Name)
		realStates := visibleFSMStates(machine)
		if len(realStates) > 0 {
			stateTags := make([]string, 0, len(realStates))
			for _, st := range realStates {
				if st == machine.Initial {
					stateTags = append(stateTags, p.Style.BrightCyan("★ "+st))
				} else {
					stateTags = append(stateTags, st)
				}
			}
			p.KV([][2]string{{"状态列表", strings.Join(stateTags, p.Style.Dim(" · "))}})
		}
		collapsed := collapseFSMEdges(machine)
		if len(collapsed) > 0 {
			flows := make([]string, 0, len(collapsed))
			for _, e := range collapsed {
				flows = append(flows, formatDisplayFSMEdge(p.Style, machine.Initial, e))
			}
			p.TreeItems(flows)
		}
		for _, warning := range machine.Warnings {
			p.Status(ui.StatusWarn, warning)
		}
	}
	if len(problems) > 0 {
		p.Blank()
		p.Hint("运行 ega config check " + loaded.Target + " 查看完整校验问题")
	}
	return nil
}

type displayFSMEdge struct {
	From      string
	To        string
	When      string
	TimeoutMs int64
	Vias      []string
}

func isSyntheticFSMState(name string) bool {
	return strings.HasPrefix(name, "__via_")
}

func visibleFSMStates(m *config.FsmMachine) []string {
	out := make([]string, 0, len(m.Order))
	for _, st := range m.Order {
		if !isSyntheticFSMState(st) {
			out = append(out, st)
		}
	}
	return out
}

// collapseFSMEdges 将 via(...) 展开出的内部 __via_* 中间链折叠回直观的单条状态流转。
func collapseFSMEdges(m *config.FsmMachine) []displayFSMEdge {
	nextByFrom := make(map[string]config.FsmEdge, len(m.Edges))
	for _, e := range m.Edges {
		if isSyntheticFSMState(e.From) {
			nextByFrom[e.From] = e
		}
	}
	var out []displayFSMEdge
	for _, e := range m.Edges {
		if isSyntheticFSMState(e.From) {
			continue
		}
		item := displayFSMEdge{
			From:      e.From,
			To:        e.To,
			When:      e.When,
			TimeoutMs: e.TimeoutMs,
		}
		if e.Via != "" {
			item.Vias = append(item.Vias, e.Via)
		}
		cur := e.To
		for steps := 0; isSyntheticFSMState(cur) && steps < 16; steps++ {
			next, ok := nextByFrom[cur]
			if !ok {
				break
			}
			if next.Via != "" {
				item.Vias = append(item.Vias, next.Via)
			}
			cur = next.To
		}
		item.To = cur
		out = append(out, item)
	}
	return out
}

func formatDisplayFSMEdge(s ui.Style, initial string, e displayFSMEdge) string {
	from := e.From
	if from == initial {
		from = s.BrightCyan(from)
	} else {
		from = s.Bold(from)
	}
	to := s.BrightGreen(e.To)
	var labels []string
	if e.When != "" {
		labels = append(labels, strings.TrimPrefix(e.When, "when_"))
	}
	if e.TimeoutMs > 0 {
		labels = append(labels, fmt.Sprintf("%dms", e.TimeoutMs))
	}
	if len(e.Vias) > 0 {
		labels = append(labels, "via "+strings.Join(e.Vias, " → "))
	}
	if len(labels) == 0 {
		return fmt.Sprintf("%s %s %s", from, s.Dim("────▶"), to)
	}
	cond := strings.Join(labels, " / ")
	return fmt.Sprintf("%s %s %s", from, s.Dim("──[")+s.Yellow(cond)+s.Dim("]──▶"), to)
}

func newConfigGenerateCommand(settings *utils.Options) *cobra.Command {
	var check bool
	command := &cobra.Command{
		Use:   "generate [target]",
		Short: "根据 YAML 生成头文件；加 --check 仅校验一致性",
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := ui.ParseFormat(settings.Format, "ega config generate", ui.FormatHuman, ui.FormatJSON)
			if err != nil {
				return err
			}
			loaded, err := resolveConfig(settings, targetFrom(settings, args))
			if err != nil {
				return err
			}
			if err := config.CheckTargetIncludes(loaded); err != nil {
				return err
			}
			if check {
				return runConfigGenerateCheck(cmd, format, loaded)
			}
			if problems := config.CheckFsmSourceWiring(loaded); len(problems) > 0 {
				messages := make([]string, 0, len(problems))
				for _, problem := range problems {
					messages = append(messages, problem.Message)
				}
				return ui.NewError(
					"状态机接线与配置不一致：\n  - "+strings.Join(messages, "\n  - "),
					"请先修改应用源文件补齐状态机接线后再重新生成",
				)
			}
			result, err := config.Generate(loaded, true)
			if err != nil {
				return err
			}
			if problems := config.CheckFsmWiring(loaded); len(problems) > 0 {
				return problems[0]
			}
			if format == ui.FormatJSON {
				return ui.WriteJSON(cmd.OutOrStdout(), struct {
					Target     string   `json:"target"`
					Files      []string `json:"files"`
					Scaffolded []string `json:"scaffolded"`
					Removed    []string `json:"removed"`
				}{loaded.Target, result.Files, result.Scaffolded, result.Removed})
			}

			p := ui.New(cmd)
			totalGenerated := len(result.Files) + len(result.Scaffolded)
			if totalGenerated == 0 && len(result.Removed) == 0 {
				p.Status(ui.StatusOK, fmt.Sprintf("目标 %s 生成文件已是最新", p.Style.Bold(loaded.Target)))
				return nil
			}
			var items []string
			for _, path := range result.Scaffolded {
				items = append(items, p.DiffTag('+', path+" "+p.Style.Dim("(脚手架)")))
			}
			for _, path := range result.Files {
				items = append(items, p.DiffTag('~', path))
			}
			for _, path := range result.Removed {
				items = append(items, p.DiffTag('-', path+" "+p.Style.Dim("(清理残留)")))
			}
			summary := fmt.Sprintf("目标 %s 代码生成已完成", p.Style.Bold(loaded.Target))
			var counts []string
			if totalGenerated > 0 {
				counts = append(counts, fmt.Sprintf("更新 %d 个文件", totalGenerated))
			}
			if len(result.Removed) > 0 {
				counts = append(counts, fmt.Sprintf("清理 %d 个残留文件", len(result.Removed)))
			}
			if len(counts) > 0 {
				summary += "（" + strings.Join(counts, "，") + "）"
			}
			p.Status(ui.StatusOK, summary)
			p.TreeItems(items)
			return nil
		},
	}
	command.Flags().BoolVar(&check, "check", false, "仅检查生成文件是否与配置一致，不写入文件")
	return command
}

func runConfigGenerateCheck(cmd *cobra.Command, format ui.Format, loaded *config.Config) error {
	result, err := config.CheckGenerated(loaded)
	if err != nil {
		return err
	}
	type diffJSON struct {
		Status string `json:"status"`
		Path   string `json:"path"`
	}
	diffs := make([]diffJSON, 0, 8)
	for _, file := range result.Files {
		if file.Status == "ok" {
			continue
		}
		diffs = append(diffs, diffJSON{Status: file.Status, Path: file.Path})
	}
	if format == ui.FormatJSON {
		if err := ui.WriteJSON(cmd.OutOrStdout(), struct {
			Target      string     `json:"target"`
			Consistent  bool       `json:"consistent"`
			Differences []diffJSON `json:"differences"`
		}{loaded.Target, len(diffs) == 0, diffs}); err != nil {
			return err
		}
		if len(diffs) > 0 {
			return ui.NewError("生成文件与配置不一致", "")
		}
		return nil
	}

	p := ui.New(cmd)
	if len(diffs) == 0 {
		p.Status(ui.StatusOK, fmt.Sprintf("目标 %s 生成文件与配置一致", p.Style.Bold(loaded.Target)))
		return nil
	}
	p.Status(ui.StatusError, fmt.Sprintf("目标 %s 发现 %s 个生成文件差异", p.Style.Bold(loaded.Target), strconv.Itoa(len(diffs))))
	items := make([]string, 0, len(diffs))
	for _, d := range diffs {
		kind := '~'
		if d.Status == "missing" {
			kind = '+'
		} else if d.Status == "stale" {
			kind = '-'
		}
		items = append(items, p.DiffTag(kind, d.Path+" "+p.Style.Dim("("+d.Status+")")))
	}
	p.TreeItems(items)
	return ui.NewError("生成文件与配置不一致", "运行 ega config generate "+loaded.Target+" 同步生成文件")
}

func newConfigOverrideCommand(settings *utils.Options, apply bool) *cobra.Command {
	use := "override-check [target]"
	short := "检查 CubeMX 覆盖项并报出每个覆盖项的状态"
	cmdName := "ega config override-check"
	if apply {
		use = "override-apply [target]"
		short = "应用配置声明的 CubeMX 覆盖项"
		cmdName = "ega config override-apply"
	}
	return &cobra.Command{
		Use:   use,
		Short: short,
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := ui.ParseFormat(settings.Format, cmdName, ui.FormatHuman, ui.FormatJSON)
			if err != nil {
				return err
			}
			loaded, err := resolveConfig(settings, targetFrom(settings, args))
			if err != nil {
				return err
			}
			p := ui.New(cmd)
			if apply {
				changed, applyErr := config.ApplyOverrides(loaded)
				if applyErr != nil {
					return applyErr
				}
				if format == ui.FormatJSON {
					return ui.WriteJSON(cmd.OutOrStdout(), struct {
						Target  string   `json:"target"`
						Changed []string `json:"changed"`
					}{loaded.Target, changed})
				}
				if len(changed) == 0 {
					p.Status(ui.StatusOK, "没有需要修改的覆盖项")
					return nil
				}
				p.Status(ui.StatusOK, fmt.Sprintf("已应用 %d 个文件的 CubeMX 覆盖项", len(changed)))
				items := make([]string, 0, len(changed))
				for _, path := range changed {
					items = append(items, p.DiffTag('~', path))
				}
				p.TreeItems(items)
				return nil
			}

			problems := config.CheckOverrides(loaded)
			statuses := config.OverrideStatuses(loaded)
			if format == ui.FormatJSON {
				if err := ui.WriteJSON(cmd.OutOrStdout(), struct {
					Target   string                  `json:"target"`
					Problems []string                `json:"problems"`
					Statuses []config.OverrideStatus `json:"statuses"`
				}{loaded.Target, problems, statuses}); err != nil {
					return err
				}
				if len(problems) > 0 {
					return ui.NewError("覆盖项检查失败", "")
				}
				return nil
			}

			if len(problems) > 0 {
				p.Status(ui.StatusError, fmt.Sprintf("目标 %s 覆盖项检查发现 %d 个问题", p.Style.Bold(loaded.Target), len(problems)))
				p.TreeItems(problems)
				return ui.NewError("覆盖项检查失败", "")
			}

			if len(statuses) == 0 {
				p.Status(ui.StatusInfo, fmt.Sprintf("目标 %s 当前没有声明 CubeMX 覆盖项", loaded.Target))
				return nil
			}

			p.TitleBar("CubeMX 覆盖项", loaded.Target)
			rows := make([][]string, 0, len(statuses))
			pending := 0
			for _, st := range statuses {
				switch {
				case st.Applied:
					rows = append(rows, []string{
						st.Name,
						p.StatusBadge(ui.StatusOK) + " 已应用",
						p.Style.Green(st.Declared),
					})
				case st.AtBase:
					pending++
					rows = append(rows, []string{
						st.Name,
						p.StatusBadge(ui.StatusWarn) + " 待应用",
						p.Style.Dim(st.Base) + " " + p.Style.Dim("→") + " " + p.Style.BrightYellow(st.Declared),
					})
				default:
					pending++
					rows = append(rows, []string{
						st.Name,
						p.StatusBadge(ui.StatusWarn) + " 当前值不同",
						p.Style.Yellow(st.Current) + " " + p.Style.Dim("→") + " " + p.Style.BrightCyan(st.Declared),
					})
				}
			}
			p.Table([]string{"覆盖项", "状态", "值"}, rows, ui.TableOptions{Indent: "  "})
			p.Blank()
			if pending > 0 {
				p.Status(ui.StatusWarn, fmt.Sprintf("检查完成，共有 %d 项待应用或与目标值不同", pending))
				p.Hint("运行 ega config override-apply " + loaded.Target + " 应用覆盖项")
			} else {
				p.Status(ui.StatusOK, "覆盖项检查通过，全部已与配置一致")
			}
			return nil
		},
	}
}
