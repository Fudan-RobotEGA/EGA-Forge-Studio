package ui

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestVisibleWidthAndPadWithANSIAndCJK(t *testing.T) {
	colored := "\x1b[1;92m✓ OK\x1b[0m"
	if got := StripANSI(colored); got != "✓ OK" {
		t.Fatalf("StripANSI = %q", got)
	}
	if got := VisibleWidth(colored); got != 4 {
		t.Fatalf("VisibleWidth(%q) = %d, want 4", colored, got)
	}
	if got := VisibleWidth("中文AB"); got != 6 {
		t.Fatalf("VisibleWidth CJK = %d, want 6", got)
	}
	padded := PadRight(colored, 8)
	if VisibleWidth(padded) != 8 {
		t.Fatalf("PadRight visible width = %d, want 8", VisibleWidth(padded))
	}
	trunc := Truncate("这是一个很长的测试字符串", 7)
	if VisibleWidth(trunc) > 7 || !strings.HasSuffix(trunc, "…") {
		t.Fatalf("Truncate = %q (width=%d)", trunc, VisibleWidth(trunc))
	}
}

func TestColorEnvControls(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("FORCE_COLOR", "1")
	var buf bytes.Buffer
	if ColorEnabled(&buf) {
		t.Fatal("NO_COLOR 应优先禁用颜色")
	}

	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if ColorEnabled(&buf) {
		t.Fatal("TERM=dumb 应禁用颜色")
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("FORCE_COLOR", "1")
	if !ColorEnabled(&buf) {
		t.Fatal("FORCE_COLOR=1 应强制开启颜色")
	}
}

func TestTableAlignmentAndEmptyState(t *testing.T) {
	var buf bytes.Buffer
	p := NewPlain(&buf, &buf)
	p.Table([]string{"名称", "值"}, nil, TableOptions{EmptyMessage: "当前没有数据"})
	if !strings.Contains(buf.String(), "[INFO] 当前没有数据") {
		t.Fatalf("空表输出异常：%q", buf.String())
	}

	buf.Reset()
	p.Style = Style{Color: true}
	p.Width = 50
	p.Table(
		[]string{"名称", "ID", "说明"},
		[][]string{
			{"底盘速度", p.Style.Cyan("0x01"), "用于控制底盘纵向线速度的长描述字段内容"},
		},
		TableOptions{},
	)
	out := buf.String()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("期望 3 行表格，实际 %d：\n%s", len(lines), out)
	}
	if VisibleWidth(lines[2]) > 50 {
		t.Fatalf("超宽行未被截断：width=%d line=%q", VisibleWidth(lines[2]), lines[2])
	}
	if strings.Contains(out, "╭") || strings.Contains(out, "╯") {
		t.Fatalf("不应包含圆角边框：\n%s", out)
	}
}

func TestRenderErrorHumanAndJSON(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	err := NewError("配置目标 hero 无效", "运行 ega config check hero 查看详情")

	var humanBuf bytes.Buffer
	RenderError(&humanBuf, "human", err)
	if !strings.Contains(humanBuf.String(), "[ERROR] 配置目标 hero 无效") ||
		!strings.Contains(humanBuf.String(), "提示：运行 ega config check hero 查看详情") {
		t.Fatalf("human 错误渲染异常：%q", humanBuf.String())
	}

	var jsonBuf bytes.Buffer
	RenderError(&jsonBuf, "json", err)
	var decoded struct {
		Error struct {
			Message string `json:"message"`
			Hint    string `json:"hint"`
		} `json:"error"`
	}
	if uErr := json.Unmarshal(jsonBuf.Bytes(), &decoded); uErr != nil {
		t.Fatalf("JSON 错误无法解析：%v\n%s", uErr, jsonBuf.String())
	}
	if decoded.Error.Message != "配置目标 hero 无效" || decoded.Error.Hint == "" {
		t.Fatalf("JSON 错误字段异常：%+v", decoded)
	}
}

func TestParseFormat(t *testing.T) {
	if f, err := ParseFormat("", "ega test", FormatHuman); err != nil || f != FormatHuman {
		t.Fatalf("空格式应默认 human：%v %v", f, err)
	}
	if _, err := ParseFormat("yaml", "ega test", FormatHuman, FormatJSON); err == nil {
		t.Fatal("非法格式应报错")
	}
	if _, err := ParseFormat("jsonl", "ega test", FormatHuman, FormatJSON); err == nil {
		t.Fatal("不支持的格式应明确报错")
	}
}

func TestFloodCadenceAndStaticBanner(t *testing.T) {
	for _, tc := range []struct {
		notices int
		full    bool
	}{
		{1, true}, {2, false}, {3, false}, {4, false}, {5, false},
		{6, true}, {7, false}, {10, false}, {11, true}, {16, true},
	} {
		if got := ShouldPlayFullFlood(tc.notices); got != tc.full {
			t.Errorf("ShouldPlayFullFlood(%d) = %v, want %v", tc.notices, got, tc.full)
		}
	}

	var buf bytes.Buffer
	PlayUpdateFlood(FloodOptions{
		Out: &buf,
		Primary: UpdateNoticeItem{
			Name:    "EGA-CLI",
			Current: "0.8.2",
			Latest:  "v0.9.0",
			Command: "ega update",
			Notes:   []string{"- 新增无框仪表盘"},
		},
		Notices: 1,
		Mode:    FloodModeStatic,
		ANSI:    false,
	})
	out := buf.String()
	for _, want := range []string{"EGA-CLI", "v0.8.2 → v0.9.0", "新增无框仪表盘", "ega update"} {
		if !strings.Contains(out, want) {
			t.Fatalf("静态更新横幅缺少 %q：\n%s", want, out)
		}
	}
	if strings.ContainsAny(out, "╭╮╰╯") {
		t.Fatalf("横幅不应包含圆角边框：\n%s", out)
	}
}
