package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/update"
)

// NewUpdateCommand 创建自我更新命令，用于更新 ega CLI 与 EGA Studio 桌面端。
func NewUpdateCommand(settings *utils.Options, currentVersion string) *cobra.Command {
	var checkOnly bool
	var cliOnly bool
	var withStudio bool
	var force bool

	command := &cobra.Command{
		Use:   "update [version]",
		Short: "更新 EGA-CLI 与 EGA-Studio 到最新或指定版本",
		Args:  cobra.MaximumNArgs(1),
		Example: strings.Join([]string{
			"  ega update",
			"  ega update --check",
			"  ega update v0.5.0",
			"  ega update --cli-only",
			"  ega update --studio",
		}, "\n"),
		RunE: func(cmd *cobra.Command, args []string) error {
			allowed := []ui.Format{ui.FormatHuman}
			if checkOnly {
				allowed = append(allowed, ui.FormatJSON)
			}
			rawFmt := "human"
			if settings != nil {
				rawFmt = settings.Format
			}
			format, err := ui.ParseFormat(rawFmt, "ega update", allowed...)
			if err != nil {
				return err
			}
			if cliOnly && withStudio {
				return fmt.Errorf("--cli-only 和 --studio 不能同时使用")
			}
			requested := ""
			if len(args) > 0 {
				requested = args[0]
			}
			return runSelfUpdate(cmd, selfUpdateRequest{
				CurrentVersion: currentVersion,
				Requested:      requested,
				CheckOnly:      checkOnly,
				CLIOnly:        cliOnly,
				WithStudio:     withStudio,
				Force:          force,
				Format:         format,
			})
		},
	}

	command.Flags().BoolVar(&checkOnly, "check", false, "仅检查是否有新版本，不下载安装")
	command.Flags().BoolVar(&cliOnly, "cli-only", false, "仅更新 EGA-CLI，跳过 EGA-Studio 桌面端")
	command.Flags().BoolVar(&withStudio, "studio", false, "同时安装或更新 EGA-Studio 桌面端")
	command.Flags().BoolVar(&force, "force", false, "即使已是目标版本也强制重新安装")
	return command
}

type selfUpdateRequest struct {
	CurrentVersion string
	Requested      string
	CheckOnly      bool
	CLIOnly        bool
	WithStudio     bool
	Force          bool
	Format         ui.Format
}

type selfUpdateDependencies struct {
	goos, goarch   string
	resolveTag     func(string) (string, error)
	homeDir        func() (string, error)
	cliTarget      func() (string, error)
	fetchChecksums func(string) (map[string]string, error)
	install        func(update.SelfUpdateAssetOptions) error
}

func runSelfUpdate(cmd *cobra.Command, req selfUpdateRequest) error {
	return runSelfUpdateWithDependencies(cmd, req, selfUpdateDependencies{
		goos: runtime.GOOS, goarch: runtime.GOARCH,
		resolveTag: update.ResolveSelfUpdateTag, homeDir: update.EGAHomeDir,
		cliTarget: update.ResolveCLITargetPath, fetchChecksums: update.FetchReleaseChecksums,
		install: update.DownloadAndInstallSelfUpdate,
	})
}

func runSelfUpdateWithDependencies(cmd *cobra.Command, req selfUpdateRequest, deps selfUpdateDependencies) error {
	p := ui.New(cmd)
	cliAsset, supported := update.SelfUpdateCLIAsset(deps.goos, deps.goarch)
	if !supported {
		return fmt.Errorf("当前平台 %s/%s 暂不提供预编译 Release 资产，请从源码构建", deps.goos, deps.goarch)
	}

	var sp *ui.Spinner
	if strings.TrimSpace(req.Requested) == "" && req.Format != ui.FormatJSON {
		sp = p.StartSpinner("正在查询最新版本...")
	}
	tag, err := deps.resolveTag(req.Requested)
	if sp != nil {
		if err != nil {
			sp.Stop(ui.StatusError, "查询最新版本失败")
		} else {
			sp.Stop("", "")
		}
	}
	if err != nil {
		return err
	}
	targetVersion := strings.TrimPrefix(tag, "v")
	cmp, comparable := update.CompareSemver(req.CurrentVersion, targetVersion)

	updateCLI := req.Force || req.Requested != "" || !comparable || cmp < 0
	egaHome, err := deps.homeDir()
	if err != nil {
		return err
	}
	if strings.TrimSpace(req.Requested) == "" {
		update.Record(egaHome, "", tag)
	}
	studioAsset, studioSupported := update.SelfUpdateStudioAsset(deps.goos, deps.goarch)
	studioTarget := update.StudioInstallTarget(egaHome, deps.goos)
	studioVersionPath := filepath.Join(egaHome, "studio", "VERSION")
	updateStudio := false
	if !req.CLIOnly && studioSupported {
		_, statErr := os.Stat(studioTarget)
		if statErr != nil && !os.IsNotExist(statErr) {
			return fmt.Errorf("检查 EGA-Studio 安装失败：%w", statErr)
		}
		if req.WithStudio || statErr == nil {
			installedTag, readErr := os.ReadFile(studioVersionPath)
			if readErr != nil && !os.IsNotExist(readErr) {
				return fmt.Errorf("读取 EGA-Studio 安装版本失败：%w", readErr)
			}
			studioCmp, studioComparable := update.CompareSemver(string(installedTag), targetVersion)
			updateStudio = req.WithStudio || req.Force || req.Requested != "" || !studioComparable || studioCmp < 0
		}
	} else if req.WithStudio && !studioSupported && req.Format != ui.FormatJSON {
		p.Status(ui.StatusSkip, fmt.Sprintf("当前平台 %s/%s 暂不提供 EGA-Studio 桌面端预编译资产，已跳过桌面端更新。", deps.goos, deps.goarch))
	}

	if req.CheckOnly {
		if req.Format == ui.FormatJSON {
			return ui.WriteJSON(cmd.OutOrStdout(), struct {
				CurrentVersion string `json:"currentVersion"`
				TargetVersion  string `json:"targetVersion"`
				Platform       string `json:"platform"`
				UpdateCLI      bool   `json:"updateCli"`
				UpdateStudio   bool   `json:"updateStudio"`
				UpToDate       bool   `json:"upToDate"`
			}{
				CurrentVersion: req.CurrentVersion,
				TargetVersion:  tag,
				Platform:       deps.goos + "/" + deps.goarch,
				UpdateCLI:      updateCLI,
				UpdateStudio:   updateStudio,
				UpToDate:       !updateCLI && !updateStudio,
			})
		}
		if p.Style.Color {
			p.TitleBar("版本检查", deps.goos+"/"+deps.goarch)
			p.KV([][2]string{
				{"当前版本", req.CurrentVersion},
				{"目标版本", p.Style.BrightCyan(tag)},
			})
			p.Blank()
		} else {
			_, _ = fmt.Fprintf(p.Out, "当前版本：%s (%s/%s)\n", req.CurrentVersion, deps.goos, deps.goarch)
			_, _ = fmt.Fprintf(p.Out, "目标版本：%s\n", tag)
		}
		if updateCLI || updateStudio {
			p.Status(ui.StatusInfo, fmt.Sprintf("有组件需要安装或更新到 %s。", tag))
			p.Hint("运行 ega update 开始更新")
		} else {
			p.Status(ui.StatusOK, "当前已是最新版本。")
		}
		return nil
	}
	if !updateCLI && !updateStudio {
		p.Status(ui.StatusOK, fmt.Sprintf("当前版本 %s 已是最新（最新 Release：%s）；如需强制重装请加 --force。", req.CurrentVersion, tag))
		return nil
	}

	if p.Style.Color {
		p.TitleBar("EGA 更新", fmt.Sprintf("%s → %s", req.CurrentVersion, tag), deps.goos+"/"+deps.goarch)
	}
	csSpinner := p.StartSpinner(fmt.Sprintf("正在获取 %s 的校验清单...", tag))
	checksums, err := deps.fetchChecksums(tag)
	if err != nil {
		csSpinner.Stop(ui.StatusError, "获取校验清单失败")
		return err
	}
	csSpinner.Stop(ui.StatusOK, fmt.Sprintf("已获取 %s 校验清单", tag))

	if updateCLI {
		cliTarget, err := deps.cliTarget()
		if err != nil {
			return err
		}
		if err := installWithProgress(p, "EGA-CLI", cliAsset, func(cb func(int64, int64)) error {
			return deps.install(update.SelfUpdateAssetOptions{
				Tag: tag, AssetName: cliAsset, ExpectedHash: checksums[cliAsset],
				TargetPath: cliTarget, CacheDir: filepath.Join(egaHome, "cli", "cache"),
				GOOS: deps.goos, SmokeVersion: true, OnProgress: cb,
			})
		}); err != nil {
			return err
		}
		p.Status(ui.StatusOK, fmt.Sprintf("已更新 EGA-CLI 到 %s %s", p.Style.BrightGreen(tag), p.Style.Dim("("+cliTarget+")")))
	}

	if updateStudio {
		expectedStudioHash := checksums[studioAsset]
		if expectedStudioHash == "" {
			p.Status(ui.StatusWarn, fmt.Sprintf("当前版本 %s 暂未包含 %s（若刚发布，桌面端可能仍在构建中），已跳过 EGA-Studio 更新；请稍后重试 ega update --studio。", tag, studioAsset))
			return nil
		}
		if err := installWithProgress(p, "EGA-Studio", studioAsset, func(cb func(int64, int64)) error {
			return deps.install(update.SelfUpdateAssetOptions{
				Tag: tag, AssetName: studioAsset, ExpectedHash: expectedStudioHash,
				TargetPath: studioTarget, CacheDir: filepath.Join(egaHome, "studio", "cache"),
				GOOS: deps.goos, OnProgress: cb,
			})
		}); err != nil {
			return fmt.Errorf("更新 EGA-Studio 失败（请先关闭正在运行的 EGA-Studio 后重试）：%w", err)
		}
		if err := os.WriteFile(studioVersionPath, []byte(tag+"\n"), 0o644); err != nil {
			return fmt.Errorf("记录 EGA-Studio 安装版本失败，请重新运行 ega update：%w", err)
		}
		p.Status(ui.StatusOK, fmt.Sprintf("已更新 EGA-Studio 到 %s %s", p.Style.BrightGreen(tag), p.Style.Dim("("+studioTarget+")")))
	}

	return nil
}

func installWithProgress(p *ui.Printer, name, asset string, run func(cb func(int64, int64)) error) error {
	if !p.IsTTY || !p.Style.Color {
		p.Status(ui.StatusInfo, fmt.Sprintf("正在下载并更新 %s（%s）...", name, asset))
		return run(nil)
	}
	pl := p.NewProgressLine()
	started := time.Now()
	err := run(func(downloaded, total int64) {
		sec := time.Since(started).Seconds()
		speedMB := 0.0
		if sec > 0.05 {
			speedMB = float64(downloaded) / (1024 * 1024) / sec
		}
		var detail string
		if total > 0 {
			detail = fmt.Sprintf("%s  %.1f / %.1f MB  %.1f MB/s", name, float64(downloaded)/(1024*1024), float64(total)/(1024*1024), speedMB)
		} else {
			detail = fmt.Sprintf("%s  %.1f MB  %.1f MB/s", name, float64(downloaded)/(1024*1024), speedMB)
		}
		pl.Update(downloaded, total, detail)
	})
	pl.Clear()
	return err
}
