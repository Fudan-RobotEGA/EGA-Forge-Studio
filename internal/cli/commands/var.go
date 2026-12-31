package commands

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/cli/utils"
	"egaforge/studio/internal/config"
	"egaforge/studio/internal/protocol"
)

// NewVarCommand 创建变量表查询、读写与检查命令组。
func NewVarCommand(settings *utils.Options) *cobra.Command {
	variable := &cobra.Command{
		Use:   "var",
		Short: "查看和读写固件 VarTable 变量；变量由目标配置声明",
	}
	variable.AddCommand(
		newVarListCommand(settings),
		newVarReadCommand(settings),
		newVarWriteCommand(settings),
		newVarCheckCommand(settings),
	)
	return variable
}

func newVarListCommand(settings *utils.Options) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "列出配置的变量及其名称、ID、类型和权限",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := ui.ParseFormat(settings.Format, "ega var list", ui.FormatHuman, ui.FormatJSON, ui.FormatJSONL)
			if err != nil {
				return err
			}
			cfg, err := resolveConfig(settings, settings.Target)
			if err != nil {
				return err
			}
			entries := cfg.VariableEntries()
			switch format {
			case ui.FormatJSON:
				return ui.WriteJSON(cmd.OutOrStdout(), entries)
			case ui.FormatJSONL:
				return ui.WriteJSONL(cmd.OutOrStdout(), entries)
			default:
				p := ui.New(cmd)
				if len(entries) == 0 {
					p.Status(ui.StatusInfo, fmt.Sprintf("目标 %s 当前没有配置变量", cfg.Target))
					return nil
				}
				rows := make([][]string, 0, len(entries))
				for _, entry := range entries {
					units := p.Style.Dim("—")
					if entry.HasUnits {
						units = entry.Units
					}
					access := entry.Access
					if access == "read_only" {
						access = p.Style.Dim(access)
					} else if access != "" {
						access = p.Style.Green(access)
					}
					rows = append(rows, []string{
						p.Style.Bold(entry.Name),
						p.Style.Cyan(fmt.Sprintf("0x%02X", entry.ID)),
						entry.Type,
						access,
						units,
					})
				}
				p.Table([]string{"名称", "ID", "类型", "权限", "单位"}, rows, ui.TableOptions{})
				var notes []string
				for _, entry := range entries {
					if entry.HasDescription {
						notes = append(notes, p.Style.Bold(entry.Name)+p.Style.Dim("：")+entry.Description)
					}
				}
				if len(notes) > 0 {
					p.Blank()
					p.TreeItems(notes)
				}
				return nil
			}
		},
	}
}

func newVarReadCommand(settings *utils.Options) *cobra.Command {
	var flags *utils.ConnectionFlags
	command := &cobra.Command{
		Use:   "read <id>",
		Short: "读取变量；参数可为 ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVarRead(settings, cmd, flags, args[0])
		},
	}
	flags = utils.AddConnectionFlags(command)
	return command
}

func runVarRead(settings *utils.Options, command *cobra.Command, flags *utils.ConnectionFlags, rawID string) error {
	format, err := ui.ParseFormat(settings.Format, "ega var read", ui.FormatHuman, ui.FormatJSON)
	if err != nil {
		return err
	}
	cfg, err := resolveConfig(settings, settings.Target)
	if err != nil {
		return err
	}
	requestID, err := cfg.DebugMessageID("vartable_request")
	if err != nil {
		return err
	}
	replyID, err := cfg.DebugMessageID("vartable_reply")
	if err != nil {
		return err
	}
	variableID, err := utils.ParseVariableID(rawID)
	if err != nil {
		return err
	}
	link, err := utils.OpenDebugSerial(command, cfg, flags)
	if err != nil {
		return err
	}
	defer func() { _ = link.Close() }()

	before := link.Stats()
	isReply := func(frame protocol.Frame) bool {
		return frame.MessageID == replyID && len(frame.Payload) >= 3 && frame.Payload[2] == variableID
	}
	messages, err := utils.SendAndReceive(link, protocol.BuildVarRead(variableID, requestID), utils.VarReplyTimeout, isReply)
	if err != nil {
		return err
	}

	var matched *protocol.Frame
	for index := range messages {
		if isReply(messages[index]) {
			matched = &messages[index]
			break
		}
	}
	if matched == nil {
		ids := make([]string, 0, 4)
		seen := map[uint8]struct{}{}
		for _, message := range messages {
			if _, exists := seen[message.MessageID]; exists {
				continue
			}
			seen[message.MessageID] = struct{}{}
			ids = append(ids, fmt.Sprintf("0x%02x", message.MessageID))
		}
		detail := "；期间没有收到协议帧"
		if len(ids) > 0 {
			detail = "；期间收到消息 ID: " + strings.Join(ids, ", ")
		}
		after := link.Stats()
		return ui.NewError(
			fmt.Sprintf("未收到变量回复%s；串口原始字节 +%d，解析错误 +%d，发送耗时 %d ms",
				detail, after.ReceivedBytes-before.ReceivedBytes, after.ParserErrors-before.ParserErrors,
				after.LastSend.Milliseconds()),
			"请确认设备已上电且固件启用了 VarTable 调试服务",
		)
	}

	decoded, err := protocol.DecodeVarReply(*matched, replyID)
	if err != nil {
		return err
	}
	entry, configured := cfg.VariableByID(int64(variableID))
	name := fmt.Sprintf("var#%d", variableID)
	typeName := utils.FormatVariableType(decoded.Type)
	if configured {
		name = entry.Name
		if entry.Type != "" {
			typeName = entry.Type
		}
	}
	valText := formatVarValue(decoded.Value)
	if format == ui.FormatJSON {
		return ui.WriteJSON(command.OutOrStdout(), struct {
			Name   string `json:"name"`
			ID     string `json:"id"`
			Type   string `json:"type"`
			Value  any    `json:"value"`
			Status uint8  `json:"status"`
			TimeUS uint64 `json:"timeUs"`
		}{name, utils.FormatID(variableID), typeName, decoded.Value, decoded.Status, matched.TimeUS})
	}

	p := ui.New(command)
	st := ui.StatusOK
	if decoded.Status != 0 {
		st = ui.StatusError
	}
	p.Status(st, fmt.Sprintf("变量 %s（%s）= %s  %s  状态 %d  %s",
		p.Style.Bold(name),
		p.Style.Cyan(utils.FormatID(variableID)),
		p.Style.BrightGreen(valText),
		p.Style.Dim(typeName),
		decoded.Status,
		p.Style.Dim(utils.FormatDeviceTime(matched.TimeUS)),
	))
	return nil
}

func formatVarValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return "<无效值>"
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case int8:
		return strconv.FormatInt(int64(typed), 10)
	case int16:
		return strconv.FormatInt(int64(typed), 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case uint8:
		return strconv.FormatUint(uint64(typed), 10)
	case uint16:
		return strconv.FormatUint(uint64(typed), 10)
	case uint32:
		return strconv.FormatUint(uint64(typed), 10)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	default:
		return fmt.Sprint(value)
	}
}

func newVarWriteCommand(settings *utils.Options) *cobra.Command {
	var flags *utils.ConnectionFlags
	command := &cobra.Command{
		Use:   "write <id> <type> <value>",
		Short: "发送变量写入请求；写入不持久化且没有固件确认",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVarWrite(settings, cmd, flags, args[0], args[1], args[2])
		},
	}
	flags = utils.AddConnectionFlags(command)
	return command
}

func runVarWrite(settings *utils.Options, command *cobra.Command, flags *utils.ConnectionFlags, rawID, rawType, rawValue string) error {
	format, err := ui.ParseFormat(settings.Format, "ega var write", ui.FormatHuman, ui.FormatJSON)
	if err != nil {
		return err
	}
	cfg, err := resolveConfig(settings, settings.Target)
	if err != nil {
		return err
	}
	requestID, err := cfg.DebugMessageID("vartable_request")
	if err != nil {
		return err
	}
	variableID, err := utils.ParseVariableID(rawID)
	if err != nil {
		return err
	}
	entry, configured := cfg.VariableByID(int64(variableID))
	if configured && entry.Access == "read_only" {
		return errors.New("变量 " + entry.Name + " 是只读的")
	}
	variableType, err := protocol.ParseVarType(rawType)
	if err != nil {
		return err
	}
	if configured {
		configuredType, typeErr := protocol.ParseVarType(entry.Type)
		if typeErr != nil {
			return typeErr
		}
		if configuredType != variableType {
			return errors.New("变量 " + entry.Name + " 的类型是 " + entry.Type)
		}
	}
	value, err := utils.ParseVariableValue(variableType, rawValue)
	if err != nil {
		return fmt.Errorf("变量值无法解析为 %s：%s", rawType, rawValue)
	}
	frame, err := protocol.BuildVarWrite(variableID, variableType, value, requestID)
	if err != nil {
		return err
	}
	link, err := utils.OpenDebugSerial(command, cfg, flags)
	if err != nil {
		return err
	}
	defer func() { _ = link.Close() }()
	if err := link.Send(frame); err != nil {
		return err
	}
	name := fmt.Sprintf("var#%d", variableID)
	if configured {
		name = entry.Name
	}
	if format == ui.FormatJSON {
		return ui.WriteJSON(command.OutOrStdout(), struct {
			Name  string `json:"name"`
			ID    string `json:"id"`
			Type  string `json:"type"`
			Value any    `json:"value"`
		}{name, utils.FormatID(variableID), rawType, value})
	}
	p := ui.New(command)
	p.Status(ui.StatusOK, fmt.Sprintf("已写入变量 %s（%s）= %s（%s）",
		p.Style.Bold(name), p.Style.Cyan(utils.FormatID(variableID)), p.Style.BrightGreen(rawValue), rawType))
	p.Note(fmt.Sprintf("说明：写入仅对当前运行有效；固件不返回写入确认，可运行 ega var read %s 回读。", utils.FormatID(variableID)))
	return nil
}

func newVarCheckCommand(settings *utils.Options) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "检查变量 ID、类型和配置约束",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := ui.ParseFormat(settings.Format, "ega var check", ui.FormatHuman, ui.FormatJSON)
			if err != nil {
				return err
			}
			cfg, err := resolveConfig(settings, settings.Target)
			if err != nil {
				return err
			}
			entries := cfg.VariableEntries()
			problems := make([]string, 0, 4)
			for _, problem := range config.Validate(cfg) {
				if problem.Path == "variables" || strings.HasPrefix(problem.Path, "variables.") {
					problems = append(problems, problem.Path+"："+problem.Message)
				}
			}
			if format == ui.FormatJSON {
				if err := ui.WriteJSON(cmd.OutOrStdout(), struct {
					Target   string   `json:"target"`
					Count    int      `json:"count"`
					Valid    bool     `json:"valid"`
					Problems []string `json:"problems"`
				}{cfg.Target, len(entries), len(problems) == 0, problems}); err != nil {
					return err
				}
				if len(problems) > 0 {
					return ui.NewError("变量表检查失败", "")
				}
				return nil
			}

			p := ui.New(cmd)
			if len(problems) == 0 {
				p.Status(ui.StatusOK, fmt.Sprintf("变量配置有效，共 %d 项", len(entries)))
				return nil
			}
			p.Status(ui.StatusError, fmt.Sprintf("变量配置发现 %d 个问题", len(problems)))
			p.TreeItems(problems)
			return ui.NewError("变量表检查失败", "")
		},
	}
}
