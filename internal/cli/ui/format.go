package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Format 表示 --format 全局参数的合法枚举值。
type Format string

const (
	FormatHuman Format = "human"
	FormatJSON  Format = "json"
	FormatJSONL Format = "jsonl"
)

// ParseFormat 校验全局 --format 参数是否合法且被当前命令支持。
func ParseFormat(raw, commandName string, supported ...Format) (Format, error) {
	if len(supported) == 0 {
		supported = []Format{FormatHuman}
	}
	normalized := Format(strings.ToLower(strings.TrimSpace(raw)))
	if normalized == "" {
		normalized = FormatHuman
	}
	switch normalized {
	case FormatHuman, FormatJSON, FormatJSONL:
	default:
		return "", NewError(
			fmt.Sprintf("未知的输出格式 %q", raw),
			"可选格式：human、json 或 jsonl",
		)
	}
	if !slices.Contains(supported, normalized) {
		names := make([]string, len(supported))
		for i, f := range supported {
			names[i] = string(f)
		}
		if commandName == "" {
			commandName = "当前命令"
		}
		return "", NewError(
			fmt.Sprintf("%s 不支持 --format %s", commandName, normalized),
			"该命令支持的输出格式："+strings.Join(names, "、"),
		)
	}
	return normalized, nil
}

// WriteJSON 向 writer 写出缩进对齐的单个 JSON 文档。
func WriteJSON(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

// WriteJSONL 向 writer 逐行写出 JSON Lines 对象。
func WriteJSONL[T any](w io.Writer, items []T) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, item := range items {
		if err := enc.Encode(item); err != nil {
			return err
		}
	}
	return nil
}
