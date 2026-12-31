package commands

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/config"
	"egaforge/studio/internal/update"
)

const backgroundUpdateCheckCmdName = "__check-update"

var bannerEGAUpdate = strings.Join([]string{
	"  ___ ___   _      _   _ ___ ___   _ _____ ___",
	" | __/ __| /_\\    | | | | _ \\   \\ /_\\_   _| __|",
	" | _| (_ |/ _ \\   | |_| |  _/ |) / _ \\| | | _|",
	" |___\\___/_/ \\_\\   \\___/|_| |___/_/ \\_\\_| |___|",
}, "\n")

var bannerEGASync = strings.Join([]string{
	"  ___ ___   _      ___ __ __ _  _  ___",
	" | __/ __| /_\\    / __|\\ V /| \\| |/ __|",
	" | _| (_ |/ _ \\   \\__ \\ | | | .` | (__",
	" |___\\___/_/ \\_\\  |___/ |_| |_|\\_|\\___|",
}, "\n")

type UpdateCheckOptions struct {
	CLIVersion  string
	ProjectRoot string
	HomeDir     string
	Stderr      io.Writer
	Now         func() time.Time
	Spawn       func(args []string) error
	// Animate 允许测试显式控制是否播放交互刷屏动画；为 nil 时根据 stderr 是否为彩色 TTY 自动判断。
	Animate *bool
}

// NotifyAndRefreshUpdates 只读取已有缓存，过期后由后台进程刷新。
func NotifyAndRefreshUpdates(opts UpdateCheckOptions) {
	file, err := update.CacheFile(opts.HomeDir)
	if err != nil {
		return
	}
	now := time.Now()
	if opts.Now != nil {
		now = opts.Now()
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	s := update.Read(file)
	var plainNotices []string
	var items []ui.UpdateNoticeItem
	hasCLIUpdate := false
	noticeCount := 0
	cacheDirty := false

	checkCLI := strings.TrimSpace(opts.CLIVersion) != "" && !strings.Contains(opts.CLIVersion, "-dev")
	if cmp, ok := update.CompareSemver(opts.CLIVersion, s.CLI.Latest); checkCLI && ok && cmp < 0 {
		hasCLIUpdate = true
		s.CLI.Notices++
		if s.CLI.FirstNotifiedAt == 0 {
			s.CLI.FirstNotifiedAt = now.UnixMilli()
		}
		noticeCount = s.CLI.Notices
		cacheDirty = true

		var notes []string
		if s.CLI.NotesFor == s.CLI.Latest {
			notes = s.CLI.Notes
		}
		items = append(items, ui.UpdateNoticeItem{
			Name:       "EGA-CLI",
			Current:    opts.CLIVersion,
			Latest:     s.CLI.Latest,
			Command:    "ega update",
			AltCommand: "仅更新 CLI：ega update --cli-only",
			Notes:      notes,
		})
		plainNotices = append(plainNotices, utils.FormatStatus("INFO", fmt.Sprintf("EGA-CLI 有新版本 %s（当前 %s），可运行 ega update 更新。", s.CLI.Latest, opts.CLIVersion)))
	}

	var url string
	if strings.TrimSpace(opts.ProjectRoot) != "" {
		if m, err := config.LoadManifest(opts.ProjectRoot); err == nil && m.Project.Type != config.ProjectTypeForge {
			url = m.UpstreamURL()
			entry := s.Forge[url]
			if cmp, ok := update.CompareSemver(m.Forge.Version, entry.Latest); ok && cmp < 0 {
				entry.Notices++
				if entry.FirstNotifiedAt == 0 {
					entry.FirstNotifiedAt = now.UnixMilli()
				}
				if s.Forge == nil {
					s.Forge = make(map[string]update.Entry)
				}
				s.Forge[url] = entry
				if noticeCount == 0 {
					noticeCount = entry.Notices
				}
				cacheDirty = true

				items = append(items, ui.UpdateNoticeItem{
					Name:       "EGA-Forge",
					Current:    m.Forge.Version,
					Latest:     entry.Latest,
					Command:    "ega sync",
					AltCommand: "建议先提交或备份本地代码",
				})
				plainNotices = append(plainNotices, utils.FormatStatus("INFO", fmt.Sprintf("EGA-Forge 有新版本 %s（当前 %s），可运行 ega sync 更新（建议先提交或备份本地代码）。", entry.Latest, m.Forge.Version)))
			}
		}
	}

	if len(items) > 0 {
		animate := ui.WriterIsTTY(stderr) && ui.ColorEnabled(stderr)
		if opts.Animate != nil {
			animate = *opts.Animate
		}
		if animate {
			ui.PlayUpdateFlood(ui.FloodOptions{
				Out:     stderr,
				Primary: items[0],
				Extra:   items[1:],
				Notices: noticeCount,
				Mode:    ui.FloodModeAuto,
				ANSI:    true,
			})
		} else {
			banner := bannerEGASync
			if hasCLIUpdate {
				banner = bannerEGAUpdate
			}
			_, _ = fmt.Fprintln(stderr)
			_, _ = fmt.Fprintln(stderr, banner)
			_, _ = fmt.Fprintln(stderr)
			for _, line := range plainNotices {
				_, _ = fmt.Fprintln(stderr, line)
			}
		}
	}

	needCLI := checkCLI && s.CLI.NeedsRefresh(now)
	needForge := url != "" && s.Forge[url].NeedsRefresh(now)
	if !needCLI && !needForge {
		if cacheDirty {
			update.Write(file, s)
		}
		return
	}
	if s.SpawnedAt > 0 && now.Sub(time.UnixMilli(s.SpawnedAt)) < time.Minute {
		if cacheDirty {
			update.Write(file, s)
		}
		return
	}
	s.SpawnedAt = now.UnixMilli()
	update.Write(file, s)
	args := []string{backgroundUpdateCheckCmdName}
	if needCLI {
		args = append(args, "--cli")
	}
	if needForge {
		args = append(args, "--forge-upstream", url, "--forge-root", opts.ProjectRoot)
	}
	spawn := opts.Spawn
	if spawn == nil {
		spawn = spawnDetachedUpdateCheck
	}
	_ = spawn(args)
}

func spawnDetachedUpdateCheck(args []string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, args...)
	cmd.Env = append(os.Environ(), "EGA_NO_UPDATE_CHECK=1")
	configureDetachedProcess(cmd)
	return cmd.Start()
}

// NewBackgroundUpdateCheckCommand 创建隐藏子命令，用于在脱离进程中静默刷新版本缓存。
func NewBackgroundUpdateCheckCommand() *cobra.Command {
	var req update.Request
	command := &cobra.Command{Use: backgroundUpdateCheckCmdName, Short: "内部后台版本检查命令", Hidden: true, Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			update.Check(req)
			return nil
		}}
	command.Flags().BoolVar(&req.CheckCLI, "cli", false, "检查 EGA-CLI 最新版本")
	command.Flags().StringVar(&req.ForgeUpstream, "forge-upstream", "", "待检查的 EGA-Forge 上游仓库地址")
	command.Flags().StringVar(&req.ForgeRoot, "forge-root", "", "用于执行检查的工程根目录")
	return command
}
