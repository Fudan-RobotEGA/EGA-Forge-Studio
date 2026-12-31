package commands

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/config"
	"egaforge/studio/internal/transport"
)

// NewDebugCommand 创建 Debug 消息监视、发送和录制命令组。
func NewDebugCommand(settings *utils.Options) *cobra.Command {
	debug := &cobra.Command{
		Use:   "debug",
		Short: "监视、发送和记录 Debug 协议消息",
	}

	debug.AddCommand(newDebugMonitorCommand(settings), newDebugSendCommand(settings),
		newDebugRecordCommand(settings))
	return debug
}

// monitorOptions 是 monitor 的显示选项。
type monitorOptions struct {
	duration  float64
	raw       bool
	telemetry bool
	filter    string
}

func newDebugMonitorCommand(settings *utils.Options) *cobra.Command {
	var flags *utils.ConnectionFlags
	var options monitorOptions
	command := &cobra.Command{
		Use:   "monitor",
		Short: "显示 Debug 协议帧；默认持续运行，Ctrl+C 退出",
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := ui.ParseFormat(settings.Format, "ega debug monitor", ui.FormatHuman, ui.FormatJSONL)
			if err != nil {
				return err
			}
			cfg, err := resolveConfig(settings, settings.Target)
			if err != nil {
				return err
			}
			return runMonitor(cmd, format, flags, cfg, options)
		},
	}
	flags = utils.AddConnectionFlags(command)
	command.Flags().Float64Var(&options.duration, "duration", 0, "监听秒数；0 表示持续监听")
	command.Flags().BoolVar(&options.raw, "raw", false, "读取未封装协议的纯文本，不做帧解析")
	command.Flags().BoolVar(&options.telemetry, "telemetry", false,
		"逐帧打印遥测；默认每秒汇总一行，避免 1 kHz 数据刷屏")
	command.Flags().StringVar(&options.filter, "filter", "",
		"只看指定消息：配置里的消息名（如 log_info）或十六进制 ID（如 0x21）")
	return command
}

// logLevels 依据 debug.messages 的 log_* 配置建立 ID 到等级名的映射。
func logLevels(cfg *config.Config) map[uint8]string {
	levels := map[uint8]string{}
	for _, name := range config.LogLevelNames {
		id, err := cfg.DebugMessageID(name)
		if err != nil {
			continue
		}
		levels[id] = strings.ToUpper(strings.TrimPrefix(name, "log_"))
	}
	return levels
}

func runMonitor(command *cobra.Command, format ui.Format, flags *utils.ConnectionFlags, cfg *config.Config, options monitorOptions) error {
	resolved := flags.Resolve(command, cfg)
	var link *transport.Serial
	var err error
	if options.raw {
		if resolved.Port == "" {
			return ui.NewError("纯文本监视不会发送协议握手，请通过 --port 指定串口", "可先运行 ega device ports 查看可用串口")
		}
		link, err = transport.Open(transport.Options{Port: resolved.Port, Baudrate: resolved.Baudrate, Raw: true})
	} else {
		link, err = utils.OpenDebugSerial(command, cfg, flags)
	}
	if err != nil {
		return err
	}
	defer func() { _ = link.Close() }()

	telemetryID, filterID, err := monitorTargets(cfg, options.filter)
	if err != nil {
		return err
	}

	p := ui.New(command)
	if format == ui.FormatHuman && !options.raw {
		var meta []string
		if resolved.Port != "" {
			meta = append(meta, resolved.Port)
		}
		if resolved.Baudrate > 0 {
			meta = append(meta, fmt.Sprintf("%d bps", resolved.Baudrate))
		}
		if options.filter != "" {
			meta = append(meta, "过滤 "+options.filter)
		}
		meta = append(meta, "Ctrl+C 退出")
		p.TitleBar("Debug 协议监视", meta...)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var deadline <-chan time.Time
	if options.duration > 0 {
		timer := time.NewTimer(time.Duration(options.duration * float64(time.Second)))
		defer timer.Stop()
		deadline = timer.C
	}
	summary := time.NewTicker(time.Second)
	defer summary.Stop()

	started := time.Now()
	levels := logLevels(cfg)
	telemetryFrames := 0
	var rateHistory []float64
	totalFrames := 0
	totalTelemetry := 0
	levelCounts := map[string]int{}

	jsonEnc := json.NewEncoder(command.OutOrStdout())
	jsonEnc.SetEscapeHTML(false)

	printExitSummary := func() {
		if format != ui.FormatHuman || options.raw || !p.Style.Color {
			return
		}
		elapsed := time.Since(started)
		p.Blank()
		p.Divider()
		var dist []string
		if n := levelCounts["INFO"]; n > 0 {
			dist = append(dist, p.Style.BrightGreen(fmt.Sprintf("INFO %d", n)))
		}
		if n := levelCounts["WARN"]; n > 0 {
			dist = append(dist, p.Style.BrightYellow(fmt.Sprintf("WARN %d", n)))
		}
		if n := levelCounts["ERROR"]; n > 0 {
			dist = append(dist, p.Style.ErrorBadge(fmt.Sprintf(" ERR %d ", n)))
		}
		if n := levelCounts["DEBUG"]; n > 0 {
			dist = append(dist, p.Style.Cyan(fmt.Sprintf("DEBUG %d", n)))
		}
		if totalTelemetry > 0 {
			dist = append(dist, p.Style.BrightCyan(fmt.Sprintf("遥测 %d", totalTelemetry)))
		}
		msg := fmt.Sprintf("监视结束（时长 %s，共 %d 帧）", ui.FormatDuration(elapsed), totalFrames)
		if len(dist) > 0 {
			msg += "  " + strings.Join(dist, " · ")
		}
		p.Status(ui.StatusInfo, msg)
	}

	for {
		select {
		case frame := <-link.Frames():
			if filterID >= 0 && int(frame.MessageID) != filterID {
				continue
			}
			totalFrames++
			if lvl := levels[frame.MessageID]; lvl != "" {
				levelCounts[lvl]++
			}
			if telemetryID >= 0 && int(frame.MessageID) == telemetryID && !options.telemetry {
				telemetryFrames++
				totalTelemetry++
				continue
			}
			if format == ui.FormatJSONL {
				lvl := levels[frame.MessageID]
				text := ""
				if lvl != "" {
					text = strings.TrimRight(string(frame.Payload), "\x00\r\n")
				}
				_ = jsonEnc.Encode(struct {
					TimeUS    uint64 `json:"timeUs"`
					MessageID string `json:"messageId"`
					Sequence  uint8  `json:"sequence"`
					Level     string `json:"level,omitempty"`
					Text      string `json:"text,omitempty"`
					Hex       string `json:"hex,omitempty"`
				}{
					TimeUS:    frame.TimeUS,
					MessageID: utils.FormatID(frame.MessageID),
					Sequence:  frame.Sequence,
					Level:     lvl,
					Text:      text,
					Hex:       hex.EncodeToString(frame.Payload),
				})
				continue
			}
			p.Line(utils.FormatMonitorMessageStyled(p.Style, frame, levels))
		case chunk := <-link.Raw():
			if _, err := command.OutOrStdout().Write(chunk); err != nil {
				return err
			}
		case err := <-link.Errors():
			return err
		case <-summary.C:
			if telemetryFrames > 0 {
				rateHistory = append(rateHistory, float64(telemetryFrames))
				if len(rateHistory) > 10 {
					rateHistory = rateHistory[len(rateHistory)-10:]
				}
				if format == ui.FormatJSONL {
					_ = jsonEnc.Encode(struct {
						Event  string  `json:"event"`
						Sec    float64 `json:"elapsedSec"`
						Frames int     `json:"telemetryFrames"`
					}{"telemetry_summary", time.Since(started).Seconds(), telemetryFrames})
				} else if p.Style.Color {
					spark := ui.Sparkline(rateHistory)
					p.Line(fmt.Sprintf("%s %s  %s  %s",
						p.Style.Dim(fmt.Sprintf("[%7.3f s]", time.Since(started).Seconds())),
						p.Style.BrightCyan(fmt.Sprintf("遥测 %4d Hz", telemetryFrames)),
						p.Style.BrightGreen(spark),
						p.Style.Dim("（--telemetry 逐帧显示）"),
					))
				} else {
					p.Line(fmt.Sprintf("[%7.3f s] 遥测 %d 帧（--telemetry 逐帧显示）",
						time.Since(started).Seconds(), telemetryFrames))
				}
				telemetryFrames = 0
			}
		case <-deadline:
			printExitSummary()
			return nil
		case <-ctx.Done():
			printExitSummary()
			return nil
		}
	}
}

// monitorTargets 解析遥测消息 ID 与 --filter 指定的消息 ID；-1 表示不过滤。
func monitorTargets(cfg *config.Config, filter string) (int, int, error) {
	telemetryID := -1
	if id, err := cfg.DebugMessageID("telemetry"); err == nil {
		telemetryID = int(id)
	}
	if filter == "" {
		return telemetryID, -1, nil
	}
	if id, err := cfg.DebugMessageID(filter); err == nil {
		return telemetryID, int(id), nil
	}
	digits := strings.TrimPrefix(strings.ToLower(filter), "0x")
	value, err := strconv.ParseUint(digits, 16, 8)
	if err != nil {
		return 0, 0, fmt.Errorf("无法识别的消息 %q：请用配置里的消息名或 8 位以内十六进制 ID", filter)
	}
	return telemetryID, int(value), nil
}
