package utils

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"

	"egaforge/studio/internal/cli/ui"
	"egaforge/studio/internal/protocol"
)

// varTypeNames 与固件 VarEntry 的类型编码顺序一致。
var varTypeNames = [...]string{"bool", "int8", "uint8", "int16", "uint16", "int32", "uint32", "float32"}

// StdinIsTTY 判断标准输入是否连接到终端。
func StdinIsTTY() bool { return ui.StdinIsTTY() }

// StdoutIsTTY 判断标准输出是否连接到终端。
func StdoutIsTTY() bool { return ui.StdoutIsTTY() }

// StderrIsTTY 判断标准错误是否连接到终端。
func StderrIsTTY() bool { return ui.StderrIsTTY() }

func colorWithStyle(s ui.Style, code int, value string) string {
	if !s.Color || value == "" {
		return value
	}
	return fmt.Sprintf("\x1b[%dm%s\x1b[0m", code, value)
}

func defaultStyle() ui.Style {
	return ui.Style{
		Color:     ui.ColorEnabled(nil) || ui.StdoutIsTTY() && !ui.ColorDisabled(),
		TrueColor: ui.SupportsTrueColor(),
	}
}

// FormatDeviceTime 把设备微秒时间格式化为 [秒.微秒 s]。
func FormatDeviceTime(timeUS uint64) string {
	return fmt.Sprintf("[%d.%06d s]", timeUS/1_000_000, timeUS%1_000_000)
}

// FormatID 将消息或变量 ID 格式化为两位十六进制。
func FormatID(id uint8) string {
	return fmt.Sprintf("0x%02X", id)
}

func formatSequence(sequence uint8) string {
	return fmt.Sprintf("%03d", sequence)
}

// FormatMonitorMessageStyled 使用指定 Style 输出一行监视结果；levels 为空时按未知帧打印 HEX。
func FormatMonitorMessageStyled(s ui.Style, frame protocol.Frame, levels map[uint8]string) string {
	level := levels[frame.MessageID]
	messageType := level
	if messageType == "" {
		messageType = "FRAME"
	}
	var levelTag string
	paddedLevel := "[" + ui.PadRight(messageType, 5) + "]"
	switch messageType {
	case "ERROR":
		levelTag = s.ErrorBadge(" " + ui.PadRight(messageType, 5) + " ")
		if !s.Color {
			levelTag = paddedLevel
		}
	case "WARN":
		levelTag = s.BrightYellow(paddedLevel)
	case "INFO":
		levelTag = s.BrightGreen(paddedLevel)
	case "DEBUG":
		levelTag = s.Cyan(paddedLevel)
	default:
		levelTag = s.Magenta(paddedLevel)
	}
	prefix := strings.Join([]string{
		s.Dim(FormatDeviceTime(frame.TimeUS)),
		levelTag,
		s.Cyan("[ID " + FormatID(frame.MessageID) + "]"),
		s.Dim("[SEQ " + formatSequence(frame.Sequence) + "]"),
	}, " ") + " " + s.Dim("│")

	if level != "" {
		text := strings.TrimRight(string(frame.Payload), "\x00\r\n")
		if messageType == "ERROR" {
			text = s.BrightRed(text)
		} else if messageType == "WARN" {
			text = s.Yellow(text)
		}
		return prefix + " " + text
	}
	lengthTag := s.Dim(fmt.Sprintf("[LEN %d]", len(frame.Payload)))
	return prefix + " " + lengthTag + " " + s.Dim("HEX:") + " " + hex.EncodeToString(frame.Payload)
}

// FormatMonitorMessage 输出一行监视结果；levels 为空时按未知帧打印 HEX。
func FormatMonitorMessage(frame protocol.Frame, levels map[uint8]string) string {
	return FormatMonitorMessageStyled(defaultStyle(), frame, levels)
}

// FormatStatus 输出一条带状态标签的提示。
func FormatStatus(status, message string) string {
	s := defaultStyle()
	code := 36
	switch status {
	case "OK":
		code = 32
	case "WARN":
		code = 33
	case "ERROR":
		code = 31
	case "SKIP":
		code = 90
	}
	return colorWithStyle(s, code, "["+status+"]") + " " + message
}

// FormatCheck 对齐诊断列表的状态、名称和结果，颜色控制符不计入显示宽度。
func FormatCheck(status, name, result string) string {
	padding := strings.Repeat(" ", max(0, 6-ui.VisibleWidth(status)))
	return FormatStatus(status, padding+ui.PadRight(name, 18)+"  "+result)
}

// FormatVariableType 把类型编码转成可读名称。
func FormatVariableType(variableType protocol.VarType) string {
	if int(variableType) < len(varTypeNames) {
		return varTypeNames[variableType]
	}
	return "unknown"
}

// FormatTable 按显示宽度对齐的简单表格；row 为空时返回空串。
func FormatTable(headers []string, rows [][]string) string {
	if len(rows) == 0 {
		return ""
	}
	var buf bytes.Buffer
	p := ui.NewPlain(&buf, &buf)
	p.Width = 10000 // 保持历史调用不截断
	p.Table(headers, rows, ui.TableOptions{})
	return strings.TrimSuffix(buf.String(), "\n")
}
