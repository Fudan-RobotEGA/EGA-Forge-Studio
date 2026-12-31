package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// CLIError 携带用户可读原因与可选的下一步行动提示。
type CLIError struct {
	Message string
	Hint    string
	Cause   error
}

func (e *CLIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "命令执行失败"
}

func (e *CLIError) Unwrap() error { return e.Cause }

// NewError 构造一条带可选提示的 CLIError。
func NewError(message, hint string) *CLIError {
	return &CLIError{Message: message, Hint: hint}
}

// WithHint 给已有错误补充行动提示；若本身已是 CLIError 则补充其空提示。
func WithHint(err error, hint string) error {
	if err == nil {
		return nil
	}
	var ce *CLIError
	if errors.As(err, &ce) {
		if ce.Hint == "" && hint != "" {
			return &CLIError{Message: ce.Message, Hint: hint, Cause: ce.Cause}
		}
		return err
	}
	return &CLIError{Message: err.Error(), Hint: hint, Cause: err}
}

type jsonErrorEnvelope struct {
	Error jsonErrorDetail `json:"error"`
}

type jsonErrorDetail struct {
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}

// RenderError 统一把命令错误渲染到 stderr；json/jsonl 模式输出结构化错误对象。
func RenderError(errOut io.Writer, format string, err error) {
	if err == nil || errOut == nil {
		return
	}
	msg, hint := extractErrorParts(err)
	normFormat := strings.ToLower(strings.TrimSpace(format))
	if normFormat == string(FormatJSON) || normFormat == string(FormatJSONL) {
		payload := jsonErrorEnvelope{
			Error: jsonErrorDetail{Message: msg, Hint: hint},
		}
		enc := json.NewEncoder(errOut)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(payload)
		return
	}

	style := Style{Color: ColorEnabled(errOut), TrueColor: SupportsTrueColor()}
	lines := strings.Split(msg, "\n")
	badge := "[ERROR]"
	if style.Color {
		badge = style.BrightRed("✗ ERR")
	}
	_, _ = fmt.Fprintf(errOut, "%s %s\n", badge, lines[0])
	for _, extra := range lines[1:] {
		if strings.TrimSpace(extra) == "" {
			continue
		}
		_, _ = fmt.Fprintf(errOut, "  %s\n", extra)
	}
	if hint != "" {
		if style.Color {
			_, _ = fmt.Fprintf(errOut, "  %s %s\n", style.Dim("└─ 提示："), style.BrightCyan(hint))
		} else {
			_, _ = fmt.Fprintf(errOut, "  提示：%s\n", hint)
		}
	}
}

func extractErrorParts(err error) (message, hint string) {
	var ce *CLIError
	if errors.As(err, &ce) {
		return strings.TrimSpace(ce.Error()), strings.TrimSpace(ce.Hint)
	}
	raw := strings.TrimSpace(err.Error())
	// 自动识别历史错误中以 "请运行..." / "请先..." 结尾的第二行作为提示行展示。
	if first, rest, ok := strings.Cut(raw, "\n"); ok {
		trimmedRest := strings.TrimSpace(rest)
		if !strings.Contains(trimmedRest, "\n") &&
			(strings.HasPrefix(trimmedRest, "请运行") || strings.HasPrefix(trimmedRest, "请先") || strings.HasPrefix(trimmedRest, "建议")) {
			return strings.TrimSpace(first), trimmedRest
		}
	}
	return raw, ""
}
