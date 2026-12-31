package commands

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
)

// NewPreviewCommand 提供隐藏的视觉效果与更新动画预览命令，便于本地直接验收交互效果。
func NewPreviewCommand(settings *utils.Options) *cobra.Command {
	preview := &cobra.Command{
		Use:    "__preview",
		Short:  "预览 CLI 视觉组件与更新提醒动画",
		Hidden: true,
	}

	var mode, intro string
	var notices int
	var speed float64
	var noColor bool
	floodCmd := &cobra.Command{
		Use:   "flood",
		Short: "预览更新提醒刷屏动画（full / fast / static 或指定开场动画）",
		RunE: func(cmd *cobra.Command, _ []string) error {
			m := ui.FloodMode(mode)
			if m == "" {
				m = ui.FloodModeAuto
			}
			ansi := !noColor && !ui.ColorDisabled()
			ui.PlayUpdateFlood(ui.FloodOptions{
				Out: cmd.OutOrStdout(),
				Primary: ui.UpdateNoticeItem{
					Name:       "EGA-CLI",
					Current:    firstNonEmpty(settings.CLIVersion, "0.8.2"),
					Latest:     "v0.9.0",
					Command:    "ega update",
					AltCommand: "仅更新 CLI：ega update --cli-only",
					Notes: []string{
						"## v0.9.0",
						"- 全量 CLI 输出升级：无框仪表盘、渐变徽标、实时编译与下载进度条、状态机流转图。",
						"- 更新提醒：首次与每 5 次完整刷屏动画，其余极速播报，附带真实变更日志。",
						"- 调试：串口监视新增遥测实时波形火花条与退出会话统计。",
					},
				},
				Extra: []ui.UpdateNoticeItem{
					{Name: "EGA-Forge", Current: "0.5.0", Latest: "v0.6.0", Command: "ega sync"},
				},
				Notices: notices,
				Mode:    m,
				Intro:   intro,
				Speed:   speed,
				ANSI:    ansi,
			})
			return nil
		},
	}
	floodCmd.Flags().StringVar(&mode, "mode", "auto", "播放模式：auto / full / fast / static")
	floodCmd.Flags().StringVar(&intro, "intro", "random", "开场动画：random/rain/train/type/glitch/scan/bounce/countdown/tape/progress/radar")
	floodCmd.Flags().IntVar(&notices, "notices", 1, "模拟提醒次数（1/6/11 触发完整版，2-5 触发极速版）")
	floodCmd.Flags().Float64Var(&speed, "speed", 1.0, "播放倍率（>1 更快，<1 更慢）")
	floodCmd.Flags().BoolVar(&noColor, "no-color", false, "无色纯文本降级效果")

	showcaseCmd := &cobra.Command{
		Use:   "showcase",
		Short: "一次性展示各核心命令的无框仪表盘视觉效果",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := ui.New(cmd)
			// 1. 顶部 Logo 与版本铭牌
			p.Line(p.Style.EGALogo())
			p.Blank()

			// 2. Firmware 构建与烧录结案
			p.TitleBar("构建与烧录", "hero", "arm-release", "cmsis-dap 10000 kHz")
			if p.IsTTY && p.Style.Color {
				pl := p.NewProgressLine()
				files := []string{"app/chassis.cpp", "app/gimbal.cpp", "_egadapter/can.cpp", "app/fsm/drive.cpp", "bin/EGAForge.elf"}
				for i := 1; i <= 25; i++ {
					pl.Update(int64(i), 25, fmt.Sprintf("%2d/25  %s", i, files[i%len(files)]))
					time.Sleep(25 * time.Millisecond)
				}
				pl.Clear()
			}
			p.Status(ui.StatusOK, "目标 hero 构建已完成 "+p.Style.Dim("(11.8s)"))
			p.KV([][2]string{
				{"Flash", p.Style.ProgressBar(0.524, 20, "96") + "  " + p.Style.Bold("52.4%") + "  " + p.Style.Dim("(536 / 1024 KB)")},
				{"RAM", p.Style.ProgressBar(0.218, 20, "92") + "  " + p.Style.Bold("21.8%") + "  " + p.Style.Dim("(112 /  512 KB)")},
				{"产物", p.Style.Dim("build/arm-release/bin/EGAForge.elf")},
			})
			p.Status(ui.StatusFlash, "目标 hero 烧录已完成 "+p.Style.Dim("(2.4s)"))

			// 3. Config FSM + 树形差分
			p.Blank()
			p.TitleBar("配置目标 hero", "config/targets/hero.yaml")
			p.KV([][2]string{
				{"校验状态", p.StatusBadge(ui.StatusOK) + " 通过 " + p.Style.Dim("(0 个问题)")},
				{"状态机", "chassis " + p.Style.Dim("(4 个状态 / 5 条边)")},
			})
			p.Section("状态机流转")
			p.TreeItems([]string{
				p.Style.BrightCyan("IDLE") + " " + p.Style.Dim("──[enable]──▶") + " " + p.Style.BrightGreen("READY"),
				p.Style.BrightGreen("READY") + " " + p.Style.Dim("──[drive]──▶") + " " + p.Style.BrightYellow("ACTIVE"),
				p.Style.BrightYellow("ACTIVE") + " " + p.Style.Dim("──[estop]──▶") + " " + p.Style.BrightRed("SAFE_STOP"),
			})
			p.Section("生成文件变更")
			p.TreeItems([]string{
				p.DiffTag('+', "app/generated/can_config.hpp"),
				p.DiffTag('~', "app/generated/var_table_generated.hpp"),
				p.DiffTag('-', "app/generated/legacy_unused.hpp"),
			})

			// 4. 遥测波形与表格
			p.Blank()
			p.TitleBar("Debug 监视摘要", "/dev/ttyACM0", "921600 bps")
			spark := ui.Sparkline([]float64{980, 995, 1002, 1000, 998, 1005, 1000, 992})
			p.KV([][2]string{
				{"遥测频率", p.Style.BrightGreen("1000 Hz") + "  " + p.Style.BrightCyan(spark)},
				{"日志分布", p.Style.BrightGreen("INFO 42") + " · " + p.Style.BrightYellow("WARN 3") + " · " + p.Style.ErrorBadge(" ERR 1 ")},
			})
			p.Blank()
			p.Table(
				[]string{"名称", "ID", "类型", "权限", "单位"},
				[][]string{
					{"chassis_vx", p.Style.Cyan("0x01"), "float32", p.Style.Green("rw"), "m/s"},
					{"chassis_wz", p.Style.Cyan("0x02"), "float32", p.Style.Green("rw"), "rad/s"},
					{"battery_mv", p.Style.Cyan("0x10"), "uint16", p.Style.Dim("ro"), "mV"},
				},
				ui.TableOptions{},
			)

			// 5. 错误 + 提示展示
			p.Blank()
			ui.RenderError(p.Out, "human", ui.NewError(
				"检测到旧版 EGA-Forge 工程（0.4.2，缺少 egaproject.toml）",
				"请先运行 ega migrate --dry-run 预览迁移方案，确认后执行 ega migrate",
			))
			return nil
		},
	}

	preview.AddCommand(floodCmd, showcaseCmd)
	return preview
}
