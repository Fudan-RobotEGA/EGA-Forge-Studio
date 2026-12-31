package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// FetchCLIReleaseNotes 拉取指定 Release 标签的精简变更日志行（失败静默返回 nil）。
func FetchCLIReleaseNotes(tag string, timeout time.Duration) []string {
	normalized, err := NormalizeReleaseTag(tag)
	if err != nil {
		return nil
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	url := fmt.Sprintf("%s/releases/tags/%s", selfUpdateAPIBase, normalized)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", selfUpdateUserAgent)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var payload struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}
	return compactReleaseNotes(normalized, payload.Body)
}

func compactReleaseNotes(tag, body string) []string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	rawLines := strings.Split(body, "\n")
	var out []string
	for _, raw := range rawLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		// 跳过 markdown 校验和/下载提示杂项
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "full changelog") || strings.HasPrefix(line, "```") {
			continue
		}
		out = append(out, line)
		if len(out) >= 12 {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	if !strings.HasPrefix(out[0], "## ") && !strings.HasPrefix(out[0], "# ") {
		out = append([]string{"## " + tag}, out...)
	}
	return out
}
