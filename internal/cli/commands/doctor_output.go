package commands

import (
	"fmt"
	"io"
	"strings"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/doctor"
)

const doctorSeparator = "──────────────────────────────────────────────────"

type doctorPrinter struct {
	p               *ui.Printer
	verbose         bool
	multipleTargets bool
	hints           map[string]bool
}

func doctorToUIStatus(st doctor.Status) ui.Status {
	switch st {
	case doctor.OK:
		return ui.StatusOK
	case doctor.Warn:
		return ui.StatusWarn
	case doctor.Error:
		return ui.StatusError
	case doctor.Skip:
		return ui.StatusSkip
	default:
		return ui.StatusInfo
	}
}

func (dp doctorPrinter) row(status doctor.Status, name, result string) {
	first, rest, more := strings.Cut(result, "\n")
	st := doctorToUIStatus(status)
	if dp.p.Style.Color {
		if status == doctor.Error {
			first = dp.p.Style.Red(first)
		} else if status == doctor.Warn {
			first = dp.p.Style.Yellow(first)
		} else if status == doctor.Skip {
			first = dp.p.Style.Dim(first)
		}
	}
	dp.p.CheckRow(st, name, first)
	if more {
		dp.detail(rest)
	}
}

func (dp doctorPrinter) codeRow(status doctor.Status, target, name, result string) {
	if dp.multipleTargets && target != "" {
		result = target + "：" + result
	}
	dp.row(status, name, result)
}

func (dp doctorPrinter) detail(text string) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		dp.p.CheckDetail(line, i == len(lines)-1)
	}
}

func (dp doctorPrinter) hint(text string) {
	if text == "" || dp.hints[text] {
		return
	}
	dp.p.CheckHint(text)
	dp.hints[text] = true
}

func printDoctorHumanReport(w io.Writer, report doctorJSONReport, envOnly, verbose bool) {
	p := ui.NewWithWriters(w, w)
	dp := doctorPrinter{p: p, verbose: verbose, hints: make(map[string]bool)}

	if p.Style.Color {
		p.Line(p.Style.DoctorLogo())
		p.Blank()
	} else {
		p.Line("EGA Doctor")
		p.Line(doctorSeparator)
	}

	project := report.Project
	var summaryPairs [][2]string
	if project != nil {
		if p.Style.Color && project.Name != "" {
			p.TitleBar("工程诊断", project.Name+" ("+project.Type+")", "Forge "+project.Version)
		} else if project.Name != "" {
			_, _ = fmt.Fprintf(w, "项目：%s (%s)\nForge 版本：%s\n", project.Name, project.Type, project.Version)
		}
		if project.Root != "" {
			if p.Style.Color {
				summaryPairs = append(summaryPairs, [2]string{"路径", p.Style.Dim(project.Root)})
			} else {
				p.Line("路径：" + project.Root)
			}
		}
		var selected []string
		for _, t := range project.InspectedTargets {
			selected = append(selected, t.Name)
		}
		dp.multipleTargets = len(selected) > 1
		if len(selected) > 0 {
			if p.Style.Color {
				summaryPairs = append(summaryPairs, [2]string{"检查目标", strings.Join(selected, "、")})
			} else {
				p.Line("配置与代码检查目标：" + strings.Join(selected, "、"))
			}
		}
	} else if !envOnly {
		if p.Style.Color {
			p.TitleBar("开发环境诊断", "未检测到 EGA-Forge 工程")
		} else {
			p.Line("未检测到 EGA-Forge 工程，仅检查开发环境。")
		}
	} else if p.Style.Color {
		p.TitleBar("开发环境诊断", "仅检查本机工具链")
	}

	// 彩色 TTY 下显示健康度总览进度条
	s := report.Summary
	if p.Style.Color {
		total := s.OK + s.Errors + s.Warnings
		ratio := 1.0
		if total > 0 {
			ratio = float64(s.OK) / float64(total)
		}
		barColor := "92"
		if s.Errors > 0 {
			barColor = "91"
		} else if s.Warnings > 0 {
			barColor = "93"
		}
		bar := p.Style.ProgressBar(ratio, 16, barColor)
		stat := fmt.Sprintf("%s · %s · %s",
			p.Style.BrightGreen(fmt.Sprintf("%d 通过", s.OK)),
			p.Style.BrightYellow(fmt.Sprintf("%d 警告", s.Warnings)),
			p.Style.BrightRed(fmt.Sprintf("%d 错误", s.Errors)),
		)
		if s.Skipped > 0 {
			stat += " · " + p.Style.Dim(fmt.Sprintf("%d 跳过", s.Skipped))
		}
		summaryPairs = append(summaryPairs, [2]string{"健康度", bar + "  " + stat})
		p.KV(summaryPairs)
	}

	if report.ToolchainReport != nil {
		dp.environment(report)
	}
	if project != nil {
		dp.project(project)
	}

	p.Blank()
	if p.Style.Color {
		p.Divider()
		summaryStatus := ui.StatusOK
		if s.Errors > 0 {
			summaryStatus = ui.StatusError
		} else if s.Warnings > 0 {
			summaryStatus = ui.StatusWarn
		}
		p.Status(summaryStatus, fmt.Sprintf("诊断完成：%d 个错误，%d 个警告，%d 项跳过", s.Errors, s.Warnings, s.Skipped))
	} else {
		p.Line(doctorSeparator)
		_, _ = fmt.Fprintf(w, "诊断完成：%d 个错误，%d 个警告，%d 项跳过\n", s.Errors, s.Warnings, s.Skipped)
	}
}

func (dp doctorPrinter) environment(report doctorJSONReport) {
	dp.p.Section("开发环境")
	for _, tool := range report.Tools {
		status, result := doctor.OK, tool.Version
		if result == "" {
			result = "版本未知"
		}
		if tool.State != doctor.ToolStateOK {
			status = doctor.Warn
			if tool.Required {
				status = doctor.Error
			}
			if tool.State == doctor.ToolStateOutdated {
				result += "（需 >= " + tool.MinVersion + "）"
			} else if tool.Required {
				result = "未安装"
			} else {
				result = "未安装（可选）"
			}
		}
		name := tool.Label
		if name == "" {
			name = tool.Name
		}
		dp.row(status, name, result)
		if dp.verbose && tool.Path != "" {
			dp.detail("路径：" + tool.Path)
		}
	}
	cli := report.CLI
	cliMsg := strings.TrimPrefix(cli.Message, "ega ")
	cliMsg = strings.TrimPrefix(cliMsg, "EGA-CLI ")
	dp.row(cli.Status, "EGA-CLI", cliMsg)
	if dp.verbose && cli.Path != "" {
		dp.detail("路径：" + cli.Path)
	}
	dp.hint(cli.Hint)
	for _, hint := range report.InstallHints {
		dp.detail("安装建议（" + hint.Scope + "）：")
		for _, cmd := range hint.Commands {
			if dp.p.Style.Color {
				dp.p.CheckHint(cmd)
			} else {
				dp.detail("  " + cmd)
			}
		}
	}
}

func (dp doctorPrinter) project(r *doctor.Report) {
	groups := make(map[string][]doctor.Check)
	for _, item := range r.Checks {
		groups[item.Group] = append(groups[item.Group], item)
	}
	for _, group := range []struct{ key, title string }{
		{"manifest", "项目清单"}, {"layout", "工程结构"}, {"targets", "构建目标"},
		{"config", "YAML 配置"}, {"code", "代码一致性"}, {"sync", "战队文件同步"},
	} {
		items := groups[group.key]
		if len(items) == 0 {
			continue
		}
		dp.p.Section(group.title)
		if group.key == "sync" && items[0].ID != "sync.skipped" {
			dp.syncRules(r, items[0].ID == "sync.valid")
		}
		for len(items) > 0 {
			first := items[0]
			kind, _, _ := strings.Cut(first.ID, ".")
			n := 1
			if kind == "generated" || kind == "override" {
				for n < len(items) && items[n].Target == first.Target && strings.HasPrefix(items[n].ID, kind+".") {
					n++
				}
			}
			switch kind {
			case "generated":
				dp.generated(items[:n], r.MatchedFiles[first.Target])
			case "override":
				dp.overrides(items[:n])
			default:
				dp.check(r, first)
			}
			items = items[n:]
		}
	}
}

func (dp doctorPrinter) check(r *doctor.Report, c doctor.Check) {
	label, result, location := c.Target, c.Message, c.Path
	switch c.ID {
	case "manifest.valid":
		dp.row(c.Status, c.Path, "清单有效")
		dp.row(c.Status, "默认目标", r.Default)
		return
	case "manifest.cli", "manifest.cli_too_old":
		label, location = "min_cli", ""
	case "layout.framework":
		label, result = "框架目录与文件", "完整"
	case "layout.scaffold_missing", "layout.scaffold_invalid":
		label = "应用脚手架"
	case "layout.file_missing":
		label = "框架文件"
	case "layout.directory_missing":
		label = "框架目录"
	case "project.not_found":
		label, location = "工程定位", ""
	case "project.legacy":
		label, location = "旧版工程", ""
	case "target.valid":
		if !dp.verbose {
			location = ""
		}
	case "config.valid":
		result, location = c.Path, ""
	case "fsm.valid", "fsm.skipped", "fsm.wiring_missing":
		label = "状态机"
	case "fsm.actions_missing":
		label = "状态机动作类"
	case "robot.safety_missing":
		label = "Robot 安全接口"
	case "sync.valid":
		return
	}
	if label == "" {
		label, location = location, ""
	}
	if label == "" {
		label = "检查结果"
	}
	if c.Group == "code" {
		dp.codeRow(c.Status, c.Target, label, result)
	} else {
		dp.row(c.Status, label, result)
	}
	if location != "" {
		dp.detail("位置：" + location)
	}
	dp.hint(c.Hint)
}

func (dp doctorPrinter) generated(items []doctor.Check, matched []string) {
	first := items[0]
	status := first.Status
	for _, item := range items[1:] {
		if item.Status == doctor.Error {
			status = doctor.Error
			break
		}
		if item.Status == doctor.Warn && status == doctor.OK {
			status = doctor.Warn
		}
	}
	result := first.Message
	if len(items) > 1 {
		result = fmt.Sprintf("%d 处差异", len(items))
	} else if status == doctor.OK && len(matched) > 0 {
		result = fmt.Sprintf("%d 个文件与配置一致", len(matched))
	}
	dp.codeRow(status, first.Target, "生成文件", result)
	if len(items) > 1 {
		for i, item := range items {
			dp.p.CheckDetail(item.Path+"："+item.Message, i == len(items)-1 && (!dp.verbose || len(matched) == 0))
		}
	} else if status != doctor.OK && first.Path != "" {
		dp.detail("位置：" + first.Path)
	}
	if dp.verbose {
		for i, path := range matched {
			dp.p.CheckDetail(path+"：一致", i == len(matched)-1)
		}
	}
	for _, item := range items {
		if item.Hint != "" {
			dp.hint(item.Hint)
			break
		}
	}
}

func (dp doctorPrinter) overrides(items []doctor.Check) {
	status, applied := doctor.OK, 0
	for _, item := range items {
		switch item.Status {
		case doctor.OK:
			applied++
		case doctor.Error:
			status = doctor.Error
		case doctor.Warn:
			if status == doctor.OK {
				status = doctor.Warn
			}
		}
	}
	result := fmt.Sprintf("%d 项与 YAML 配置一致", applied)
	if status == doctor.Error {
		result = fmt.Sprintf("%d 处错误", len(items)-applied)
	} else if status == doctor.Warn {
		if applied == 0 {
			result = fmt.Sprintf("%d 项待确认", len(items))
		} else {
			result += fmt.Sprintf("，%d 项待确认", len(items)-applied)
		}
	}
	dp.codeRow(status, items[0].Target, "CubeMX 生成代码", result)
	var visible []doctor.Check
	for _, item := range items {
		if dp.verbose || item.Status != doctor.OK {
			visible = append(visible, item)
		}
	}
	for i, item := range visible {
		dp.p.CheckDetail(item.Path+"："+item.Message, i == len(visible)-1)
	}
	for _, item := range items {
		if item.Hint != "" {
			dp.hint(item.Hint)
			break
		}
	}
}

func (dp doctorPrinter) syncRules(r *doctor.Report, valid bool) {
	show := func(label string, paths []string) {
		if valid {
			dp.row(doctor.OK, label, syncPathSummary(paths))
			if dp.verbose {
				for i, path := range paths {
					dp.p.CheckDetail(path, i == len(paths)-1)
				}
			}
			return
		}
		if dp.verbose && len(paths) > 0 {
			dp.p.Line("  " + label + "：")
			for _, path := range paths {
				dp.p.Line("    " + path)
			}
		}
	}
	show("战队统一管理", r.Sync.Managed)
	show("同步时排除", r.Sync.Exclude)
}

func syncPathSummary(paths []string) string {
	if len(paths) == 0 {
		return "无"
	}
	var dirs, files, patterns int
	for _, path := range paths {
		switch {
		case strings.ContainsAny(path, "*?["):
			patterns++
		case strings.HasSuffix(path, "/"):
			dirs++
		default:
			files++
		}
	}
	var parts []string
	if dirs > 0 {
		parts = append(parts, fmt.Sprintf("%d 个文件夹", dirs))
	}
	if files > 0 {
		parts = append(parts, fmt.Sprintf("%d 个文件", files))
	}
	if patterns > 0 {
		parts = append(parts, fmt.Sprintf("%d 条通配符规则", patterns))
	}
	return strings.Join(parts, "、")
}
