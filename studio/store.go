package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"egaforge/studio/internal/update"
)

const (
	storeSchemaVersion = 1
	maxRecentProjects  = 5
)

var validThemes = map[string]bool{
	"catppuccin": true,
	"tokyo":      true,
	"one-dark":   true,
	"dracula":    true,
	"miku":       true,
	"eva":        true,
	"latte":      true,
}

// ChartSettings 保存曲线页的默认显示偏好。
type ChartSettings struct {
	RawBytes      bool   `json:"rawBytes"`
	LineStyle     string `json:"lineStyle"`
	WindowSeconds int    `json:"windowSeconds"`
}

// StudioSettings 保存用户显式偏好，持久化在 ~/.ega/studio/settings.json。
type StudioSettings struct {
	Version int           `json:"version"`
	Theme   string        `json:"theme"`
	Chart   ChartSettings `json:"chart"`
}

// SettingsSnapshot 返回给前端的偏好快照；Exists 为 false 表示磁盘尚无配置，可供前端迁移旧偏好。
type SettingsSnapshot struct {
	Settings StudioSettings `json:"settings"`
	Exists   bool           `json:"exists"`
}

// RecentProject 记录最近打开过的工程。
type RecentProject struct {
	Name string `json:"name"`
	Root string `json:"root"`
}

// StudioState 保存隐式运行态，持久化在 ~/.ega/studio/state.json。
type StudioState struct {
	Version        int             `json:"version"`
	Window         *windowGeometry `json:"window,omitempty"`
	RecentProjects []RecentProject `json:"recentProjects,omitempty"`
}

func defaultStudioSettings() StudioSettings {
	return StudioSettings{
		Version: storeSchemaVersion,
		Theme:   "catppuccin",
		Chart: ChartSettings{
			RawBytes:      false,
			LineStyle:     "step",
			WindowSeconds: 20,
		},
	}
}

func normalizeSettings(s StudioSettings) StudioSettings {
	out := defaultStudioSettings()
	if validThemes[s.Theme] {
		out.Theme = s.Theme
	}
	out.Chart.RawBytes = s.Chart.RawBytes
	if s.Chart.LineStyle == "step" || s.Chart.LineStyle == "linear" {
		out.Chart.LineStyle = s.Chart.LineStyle
	}
	switch s.Chart.WindowSeconds {
	case 5, 10, 20, 60:
		out.Chart.WindowSeconds = s.Chart.WindowSeconds
	}
	return out
}

// studioDir 返回 Studio 专属配置与缓存根目录（默认 ~/.ega/studio，支持 EGA_HOME 覆盖）。
func studioDir() string {
	home, err := update.EGAHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(os.TempDir(), "ega-forge-studio")
	}
	return filepath.Join(home, "studio")
}

func settingsFilePath() string {
	return filepath.Join(studioDir(), "settings.json")
}

func stateFilePath() string {
	return filepath.Join(studioDir(), "state.json")
}

func webviewDataDir() string {
	return filepath.Join(studioDir(), "webview")
}

func legacyWindowStatePath() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "ega-forge-studio", "window.json")
}

func writeJSONAtomic(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	content = append(content, '\n')
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func loadStudioSettings(path string) SettingsSnapshot {
	content, err := os.ReadFile(path)
	if err != nil {
		return SettingsSnapshot{Settings: defaultStudioSettings(), Exists: false}
	}
	var raw StudioSettings
	if err := json.Unmarshal(content, &raw); err != nil {
		return SettingsSnapshot{Settings: defaultStudioSettings(), Exists: true}
	}
	return SettingsSnapshot{Settings: normalizeSettings(raw), Exists: true}
}

func saveStudioSettings(path string, settings StudioSettings) (StudioSettings, error) {
	normalized := normalizeSettings(settings)
	if err := writeJSONAtomic(path, normalized); err != nil {
		return normalized, err
	}
	return normalized, nil
}

func loadStudioState(path string, legacyWindowPath string) StudioState {
	state := StudioState{Version: storeSchemaVersion}
	content, err := os.ReadFile(path)
	if err == nil {
		var raw StudioState
		if json.Unmarshal(content, &raw) == nil {
			if raw.Window != nil && raw.Window.valid() {
				g := *raw.Window
				state.Window = &g
			}
			state.RecentProjects = sanitizeRecentProjects(raw.RecentProjects)
			return state
		}
		return state
	}
	if legacyWindowPath != "" {
		if g, ok := loadWindowGeometry(legacyWindowPath); ok {
			state.Window = &g
		}
	}
	return state
}

func saveStudioState(path string, state StudioState) error {
	state.Version = storeSchemaVersion
	if state.Window != nil && !state.Window.valid() {
		state.Window = nil
	}
	state.RecentProjects = sanitizeRecentProjects(state.RecentProjects)
	return writeJSONAtomic(path, state)
}

func pathCompareKey(p string) string {
	cleaned := filepath.Clean(strings.TrimSpace(p))
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func sanitizeRecentProjects(items []RecentProject) []RecentProject {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(items))
	out := make([]RecentProject, 0, min(len(items), maxRecentProjects))
	for _, item := range items {
		root := strings.TrimSpace(item.Root)
		if root == "" {
			continue
		}
		root = filepath.Clean(root)
		key := pathCompareKey(root)
		if seen[key] {
			continue
		}
		seen[key] = true
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = filepath.Base(root)
		}
		out = append(out, RecentProject{Name: name, Root: root})
		if len(out) >= maxRecentProjects {
			break
		}
	}
	return out
}

func prependRecentProject(items []RecentProject, root, name string) []RecentProject {
	root = strings.TrimSpace(root)
	if root == "" {
		return sanitizeRecentProjects(items)
	}
	entry := RecentProject{Name: strings.TrimSpace(name), Root: filepath.Clean(root)}
	next := make([]RecentProject, 0, len(items)+1)
	next = append(next, entry)
	next = append(next, items...)
	return sanitizeRecentProjects(next)
}

// GetSettings 返回用户偏好及配置文件是否已存在。
func (a *App) GetSettings() SettingsSnapshot {
	a.storeMu.Lock()
	defer a.storeMu.Unlock()
	return loadStudioSettings(settingsFilePath())
}

// SaveSettings 校验并保存用户偏好到 ~/.ega/studio/settings.json。
func (a *App) SaveSettings(settings StudioSettings) (StudioSettings, error) {
	a.storeMu.Lock()
	defer a.storeMu.Unlock()
	return saveStudioSettings(settingsFilePath(), settings)
}

// RecentProjects 返回最近打开过的有效工程列表（最新在前，自动过滤已不存在的目录）。
func (a *App) RecentProjects() []RecentProject {
	a.storeMu.Lock()
	defer a.storeMu.Unlock()
	items := loadStudioState(stateFilePath(), legacyWindowStatePath()).RecentProjects
	out := make([]RecentProject, 0, len(items))
	for _, item := range items {
		if stat, err := os.Stat(item.Root); err == nil && stat.IsDir() {
			out = append(out, item)
		}
	}
	return out
}

// OpenRecentProject 打开指定路径的最近工程。
func (a *App) OpenRecentProject(root string) (ProjectInfo, error) {
	return a.openProject(root)
}

func (a *App) recordRecentProject(root, name string) {
	if strings.TrimSpace(root) == "" {
		return
	}
	a.storeMu.Lock()
	defer a.storeMu.Unlock()
	path := stateFilePath()
	state := loadStudioState(path, legacyWindowStatePath())
	state.RecentProjects = prependRecentProject(state.RecentProjects, root, name)
	_ = saveStudioState(path, state)
}
