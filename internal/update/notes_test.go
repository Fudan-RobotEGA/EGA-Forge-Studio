package update

import (
	"strings"
	"testing"
	"time"
)

func TestCompactReleaseNotes(t *testing.T) {
	body := "\n- 优化 CLI 输出体验\n- 新增更新提醒动画\n\nFull Changelog: https://example.com/compare\n"
	lines := compactReleaseNotes("v0.9.0", body)
	if len(lines) != 3 {
		t.Fatalf("期望 3 行精简日志，实际 %d：%v", len(lines), lines)
	}
	if lines[0] != "## v0.9.0" || !strings.Contains(lines[1], "优化 CLI 输出体验") {
		t.Fatalf("日志解析异常：%v", lines)
	}
}

func TestEntryResetsNoticeCountWhenLatestAdvances(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	e := Entry{
		Latest:          "v0.8.2",
		Notices:         7,
		FirstNotifiedAt: now.Add(-48 * time.Hour).UnixMilli(),
		Notes:           []string{"## v0.8.2", "- old"},
		NotesFor:        "v0.8.2",
	}
	// 同版本刷新不重置计数
	same := e.result("v0.8.2", nil, now)
	if same.Notices != 7 || same.NotesFor != "v0.8.2" {
		t.Fatalf("同版本刷新不应重置提醒计数：%+v", same)
	}
	// 新版本到来重置计数与旧日志
	next := e.result("v0.9.0", nil, now)
	if next.Notices != 0 || next.FirstNotifiedAt != 0 || len(next.Notes) != 0 || next.NotesFor != "" {
		t.Fatalf("发现新版本时应重置提醒计数与旧变更日志：%+v", next)
	}
}
