package commands

import (
	"fmt"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/transport"
)

// NewDeviceCommand 创建设备发现命令组。
func NewDeviceCommand(settings *utils.Options) *cobra.Command {
	device := &cobra.Command{
		Use:   "device",
		Short: "发现串口并检查 Debug 通信",
	}
	device.AddCommand(&cobra.Command{
		Use:   "ports",
		Short: "列出系统发现的串口及设备信息",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := ui.ParseFormat(settings.Format, "ega device ports", ui.FormatHuman, ui.FormatJSON, ui.FormatJSONL)
			if err != nil {
				return err
			}
			ports, err := transport.ListPorts()
			if err != nil {
				return err
			}
			switch format {
			case ui.FormatJSON:
				return ui.WriteJSON(cmd.OutOrStdout(), ports)
			case ui.FormatJSONL:
				return ui.WriteJSONL(cmd.OutOrStdout(), ports)
			default:
				p := ui.New(cmd)
				if len(ports) == 0 {
					p.Status(ui.StatusInfo, "当前没有发现可用串口设备")
					p.Hint("请检查 USB 线缆连接或串口驱动后重试")
					return nil
				}
				rows := make([][]string, 0, len(ports))
				for i, port := range ports {
					rows = append(rows, []string{fmt.Sprintf("%d", i+1), p.Style.BrightCyan(port.Path)})
				}
				p.Table([]string{"#", "端口"}, rows, ui.TableOptions{
					RightAlign: map[int]bool{0: true},
				})
				return nil
			}
		},
	})
	return device
}
