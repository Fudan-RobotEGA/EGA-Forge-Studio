package commands

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/config"
	"egaforge/studio/internal/doctor"
)

var firmwareDescriptions = map[string]string{
	"build":  "编译指定目标，不连接调试器",
	"flash":  "使用已有构建产物烧录，不重新编译",
	"deploy": "先构建，再通过指定调试器烧录",
}

var ninjaProgressPattern = regexp.MustCompile(`^\[\s*(\d+)\s*/\s*(\d+)\s*\]\s*(.*)$`)

// NewFirmwareCommand 创建固件构建、烧录与部署命令组。
func NewFirmwareCommand(settings *utils.Options) *cobra.Command {
	firmware := &cobra.Command{
		Use:   "firmware",
		Short: "构建、烧录或构建后烧录指定固件目标",
	}
	for _, action := range []string{"build", "flash", "deploy"} {
		firmware.AddCommand(newFirmwareActionCommand(settings, action))
	}
	return firmware
}

// firmwarePreset 根据 egaproject.toml 中的目标声明与构建配置返回对应的 CMake 预设。
func firmwarePreset(target config.TargetManifest, profile string) (string, error) {
	switch profile {
	case "release":
		return target.Preset, nil
	case "debug":
		if target.DebugPreset == "" {
			return "", fmt.Errorf("目标 %q 未在 %s 中配置 debug_preset，不支持 --profile debug", target.Name, config.ManifestFileName)
		}
		return target.DebugPreset, nil
	default:
		return "", fmt.Errorf("未知构建配置 %q：可选 release 或 debug", profile)
	}
}

func newFirmwareActionCommand(settings *utils.Options, action string) *cobra.Command {
	var probe string
	var adapterSpeed int
	var profile string
	var firmwareFile string
	var verbose bool
	command := &cobra.Command{
		Use:   action + " [target]",
		Short: firmwareDescriptions[action],
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := ui.ParseFormat(settings.Format, "ega firmware "+action, ui.FormatHuman); err != nil {
				return err
			}
			selected := targetFrom(settings, args)
			explicitFile := strings.TrimSpace(firmwareFile)
			standaloneFlash := action == "flash" && explicitFile != ""

			var preset, root, binaryDir, mcu string
			var targetCfg config.TargetManifest
			var err error
			if standaloneFlash {
				root, err = utils.ProjectRoot(settings)
				if err != nil {
					if (settings != nil && strings.TrimSpace(settings.Root) != "") || strings.TrimSpace(os.Getenv("EGA_ROOT")) != "" {
						return err
					}
					root = os.TempDir()
				}
			} else {
				manifest, manifestErr := utils.ProjectManifest(settings)
				if manifestErr != nil {
					return manifestErr
				}
				mcu = manifest.Project.MCU
				if selected == "" {
					selected = manifest.Targets.Default
				}
				targetCfg, err = manifest.Target(selected)
				if err != nil {
					return err
				}
				preset, err = firmwarePreset(targetCfg, profile)
				if err != nil {
					return err
				}
				root = manifest.Root
				binaryDir, err = resolveCMakePresetBinaryDir(root, preset)
				if err != nil {
					return err
				}
			}

			requiredCategories := make([]doctor.ToolCategory, 0, 2)
			if action != "flash" {
				requiredCategories = append(requiredCategories, doctor.ToolCategoryBuild)
			}
			if action != "build" {
				requiredCategories = append(requiredCategories, doctor.ToolCategoryFlash)
			}
			if err := doctor.RequireTools(requiredCategories...); err != nil {
				return ui.WithHint(err, "运行 ega doctor --env-only 查看缺失工具与安装建议")
			}

			p := ui.New(cmd)
			titleMap := map[string]string{"build": "固件构建", "flash": "固件烧录", "deploy": "固件构建与烧录"}
			var meta []string
			if selected != "" {
				meta = append(meta, selected)
			}
			if preset != "" {
				meta = append(meta, preset)
			}
			if action != "build" {
				meta = append(meta, fmt.Sprintf("%s %d kHz", probe, adapterSpeed))
			}
			p.TitleBar(titleMap[action], meta...)

			if action != "flash" {
				buildStart := time.Now()
				configureArgs := []string{
					"--preset", preset,
					"-DEGA_CONFIG_TARGET=" + targetCfg.Name,
					root,
				}
				if err := runFirmwareConfigure(p, configureArgs, root, verbose); err != nil {
					return err
				}
				if err := runFirmwareBuild(p, []string{"--build", "--preset", preset}, root, verbose); err != nil {
					return err
				}
				buildElapsed := ui.FormatDuration(time.Since(buildStart))
				p.Status(ui.StatusOK, fmt.Sprintf("目标 %s 构建已完成 %s", p.Style.Bold(selected), p.Style.Dim("("+buildElapsed+")")))

				// 尝试读取产物体积与 Flash/RAM 占用条
				if artifact, aErr := resolveFirmwareArtifact(binaryDir, ""); aErr == nil {
					printFirmwareFootprint(p, artifact, root, mcu)
				}
			}

			if action != "build" {
				artifact, err := resolveFirmwareArtifact(binaryDir, explicitFile)
				if err != nil {
					return err
				}
				arguments := []string{"-f", "interface/cmsis-dap.cfg", "-c", "transport select swd"}
				if probe == "stlink" {
					arguments = []string{"-f", "interface/stlink.cfg", "-c", "transport select hla_swd"}
				}
				arguments = append(arguments,
					"-f", "target/stm32h7x.cfg",
					"-c", fmt.Sprintf("adapter speed %d", adapterSpeed),
					"-c", utils.FormatOpenOCDProgramCommand(artifact),
				)
				flashStart := time.Now()
				if err := runFirmwareFlash(p, arguments, root, artifact, probe, verbose); err != nil {
					return err
				}
				flashElapsed := ui.FormatDuration(time.Since(flashStart))
				label := "目标 " + p.Style.Bold(selected)
				if standaloneFlash {
					label = artifact
				}
				p.Status(ui.StatusFlash, fmt.Sprintf("%s 烧录已完成 %s", label, p.Style.Dim("("+flashElapsed+")")))
				if p.IsTTY && p.Style.Color {
					_, _ = fmt.Fprint(p.Out, "\a")
				}
			}
			return nil
		},
	}
	command.Flags().StringVar(&probe, "probe", "cmsis-dap", "调试器类型：stlink 或 cmsis-dap")
	command.Flags().IntVar(&adapterSpeed, "adapter-speed", 10000, "SWD 时钟频率，单位 kHz")
	command.Flags().StringVar(&profile, "profile", "release",
		"构建配置：release（-O2 -g3，比赛与采集默认）或 debug（-O0 -g3，可单步）")
	command.Flags().BoolVarP(&verbose, "verbose", "v", false, "实时展开完整 cmake / ninja / openocd 原始输出")
	if action != "build" {
		command.Flags().StringVar(&firmwareFile, "file", "", "指定要烧录的固件文件路径；未指定时默认使用构建目录中的 bin/EGAForge")
	}
	return command
}

func runFirmwareConfigure(p *ui.Printer, args []string, root string, verbose bool) error {
	if verbose || !p.IsTTY || !p.Style.Color {
		p.Status(ui.StatusInfo, "正在配置 CMake 预设...")
		p.Blank()
		return utils.RunProcessWithIO("cmake", args, root, os.Stdin, p.Out, p.ErrOut)
	}
	sp := p.StartSpinner("正在配置 CMake 预设...")
	var buf bytes.Buffer
	err := utils.RunProcessWithIO("cmake", args, root, nil, &buf, &buf)
	if err != nil {
		sp.Stop(ui.StatusError, "CMake 配置失败")
		if buf.Len() > 0 {
			p.Blank()
			_, _ = p.ErrOut.Write(buf.Bytes())
		}
		return err
	}
	sp.Stop(ui.StatusOK, "CMake 配置就绪")
	return nil
}

func runFirmwareBuild(p *ui.Printer, args []string, root string, verbose bool) error {
	if verbose || !p.IsTTY || !p.Style.Color {
		p.Status(ui.StatusInfo, "正在编译固件...")
		p.Blank()
		return utils.RunProcessWithIO("cmake", args, root, os.Stdin, p.Out, p.ErrOut)
	}

	pl := p.NewProgressLine()
	var logBuf bytes.Buffer
	var mu sync.Mutex
	pr, pw := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
		for scanner.Scan() {
			line := scanner.Text()
			mu.Lock()
			logBuf.WriteString(line)
			logBuf.WriteByte('\n')
			mu.Unlock()
			if m := ninjaProgressPattern.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
				cur, _ := strconv.ParseInt(m[1], 10, 64)
				tot, _ := strconv.ParseInt(m[2], 10, 64)
				detail := compactNinjaStep(m[3])
				pl.Update(cur, tot, fmt.Sprintf("%d/%d  %s", cur, tot, detail))
			}
		}
	}()

	err := utils.RunProcessWithIO("cmake", args, root, nil, pw, pw)
	_ = pw.Close()
	<-done
	pl.Clear()

	if err != nil {
		p.Status(ui.StatusError, "固件编译失败")
		if logBuf.Len() > 0 {
			p.Blank()
			_, _ = p.ErrOut.Write(logBuf.Bytes())
		}
		return err
	}
	return nil
}

func runFirmwareFlash(p *ui.Printer, args []string, root, artifact, probe string, verbose bool) error {
	if verbose || !p.IsTTY || !p.Style.Color {
		p.Status(ui.StatusInfo, fmt.Sprintf("正在烧录 %s（%s）...", artifact, probe))
		p.Blank()
		return utils.RunProcessWithIO("openocd", args, root, os.Stdin, p.Out, p.ErrOut)
	}
	sp := p.StartSpinner(fmt.Sprintf("正在通过 %s 烧录 %s...", probe, filepath.Base(artifact)))
	var buf bytes.Buffer
	err := utils.RunProcessWithIO("openocd", args, root, nil, &buf, &buf)
	if err != nil {
		sp.Stop(ui.StatusError, "固件烧录失败")
		if buf.Len() > 0 {
			p.Blank()
			_, _ = p.ErrOut.Write(buf.Bytes())
		}
		return err
	}
	sp.Stop("", "")
	return nil
}

func compactNinjaStep(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return raw
	}
	last := fields[len(fields)-1]
	if strings.Contains(last, "/") || strings.Contains(last, "\\") {
		return filepath.Base(last)
	}
	return raw
}

func printFirmwareFootprint(p *ui.Printer, artifact, root, mcu string) {
	rel := artifact
	if r, err := filepath.Rel(root, artifact); err == nil && !strings.HasPrefix(r, "..") {
		rel = filepath.ToSlash(r)
	}
	pairs := make([][2]string, 0, 3)
	if textBytes, dataBytes, bssBytes, ok := readELFSize(artifact); ok {
		flashUsed := textBytes + dataBytes
		ramUsed := dataBytes + bssBytes
		flashCap, ramCap := guessMCUCapacity(mcu)
		if flashCap > 0 && p.Style.Color {
			ratio := float64(flashUsed) / float64(flashCap)
			color := "96"
			if ratio > 0.85 {
				color = "91"
			} else if ratio > 0.70 {
				color = "93"
			}
			pairs = append(pairs, [2]string{
				"Flash",
				fmt.Sprintf("%s  %s  %s",
					p.Style.ProgressBar(ratio, 20, color),
					p.Style.Bold(fmt.Sprintf("%4.1f%%", ratio*100)),
					p.Style.Dim(fmt.Sprintf("(%s / %s)", formatKB(flashUsed), formatKB(flashCap))),
				),
			})
		} else {
			pairs = append(pairs, [2]string{"Flash", formatKB(flashUsed)})
		}
		if ramCap > 0 && p.Style.Color {
			ratio := float64(ramUsed) / float64(ramCap)
			color := "92"
			if ratio > 0.85 {
				color = "91"
			} else if ratio > 0.70 {
				color = "93"
			}
			pairs = append(pairs, [2]string{
				"RAM",
				fmt.Sprintf("%s  %s  %s",
					p.Style.ProgressBar(ratio, 20, color),
					p.Style.Bold(fmt.Sprintf("%4.1f%%", ratio*100)),
					p.Style.Dim(fmt.Sprintf("(%s / %s)", formatKB(ramUsed), formatKB(ramCap))),
				),
			})
		} else {
			pairs = append(pairs, [2]string{"RAM", formatKB(ramUsed)})
		}
	}
	pairs = append(pairs, [2]string{"产物", p.Style.Dim(rel)})
	p.KV(pairs)
}

func readELFSize(artifact string) (text, data, bss int64, ok bool) {
	if _, err := exec.LookPath("arm-none-eabi-size"); err != nil {
		return 0, 0, 0, false
	}
	out, err := exec.Command("arm-none-eabi-size", artifact).Output()
	if err != nil {
		return 0, 0, 0, false
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return 0, 0, 0, false
	}
	fields := strings.Fields(lines[1])
	if len(fields) < 3 {
		return 0, 0, 0, false
	}
	t, err1 := strconv.ParseInt(fields[0], 10, 64)
	d, err2 := strconv.ParseInt(fields[1], 10, 64)
	b, err3 := strconv.ParseInt(fields[2], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return t, d, b, true
}

func guessMCUCapacity(mcu string) (flashBytes, ramBytes int64) {
	upper := strings.ToUpper(strings.TrimSpace(mcu))
	switch {
	case strings.Contains(upper, "H723") || strings.Contains(upper, "H725"):
		return 1024 * 1024, 564 * 1024
	case strings.Contains(upper, "H743") || strings.Contains(upper, "H750"):
		return 2048 * 1024, 1024 * 1024
	case strings.Contains(upper, "H7"):
		return 1024 * 1024, 512 * 1024
	case strings.Contains(upper, "F407"):
		return 1024 * 1024, 192 * 1024
	default:
		return 0, 0
	}
}

func formatKB(b int64) string {
	return fmt.Sprintf("%.1f KB", float64(b)/1024.0)
}
