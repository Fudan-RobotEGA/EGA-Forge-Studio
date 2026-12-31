package commands

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
)

type versionJSON struct {
	Version      string `json:"version"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	Project      string `json:"project,omitempty"`
	ForgeVersion string `json:"forgeVersion,omitempty"`
}

// NewVersionCommand 创建显示构建版本与运行平台的命令。
func NewVersionCommand(settings *utils.Options, version string) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "显示工具版本",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := ui.ParseFormat(settings.Format, "ega version", ui.FormatHuman, ui.FormatJSON)
			if err != nil {
				return err
			}
			info := versionJSON{
				Version: version,
				OS:      runtime.GOOS,
				Arch:    runtime.GOARCH,
			}
			if m, mErr := utils.ProjectManifest(settings); mErr == nil {
				info.Project = m.Project.Name
				info.ForgeVersion = m.Forge.Version
			}
			if format == ui.FormatJSON {
				return ui.WriteJSON(cmd.OutOrStdout(), info)
			}
			p := ui.New(cmd)
			if !p.Style.Color {
				_, err := fmt.Fprintf(p.Out, "EGA Forge Host CLI %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
				return err
			}
			p.Line(p.Style.EGALogo())
			p.Blank()
			p.TitleBar("EGA-Forge CLI", version, runtime.GOOS+"/"+runtime.GOARCH)
			pairs := [][2]string{
				{"CLI 版本", p.Style.BrightCyan(version)},
				{"运行平台", runtime.GOOS + "/" + runtime.GOARCH},
			}
			if info.Project != "" {
				pairs = append(pairs, [2]string{"当前工程", info.Project + " " + p.Style.Dim("(Forge "+info.ForgeVersion+")")})
			}
			p.KV(pairs)
			return nil
		},
	}
}
