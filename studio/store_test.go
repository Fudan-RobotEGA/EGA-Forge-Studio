package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "ega-studio-test-home-*")
	if err == nil {
		_ = os.Setenv("EGA_HOME", home)
	}
	code := m.Run()
	if home != "" {
		_ = os.RemoveAll(home)
	}
	os.Exit(code)
}

func TestStudioSettingsRoundTripAndDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "studio", "settings.json")

	snap := loadStudioSettings(path)
	if snap.Exists {
		t.Fatal("不存在的 settings.json 不应标记为 Exists")
	}
	if snap.Settings.Theme != "catppuccin" || snap.Settings.Chart.LineStyle != "step" || snap.Settings.Chart.WindowSeconds != 20 {
		t.Fatalf("默认值不符：%+v", snap.Settings)
	}

	saved, err := saveStudioSettings(path, StudioSettings{
		Theme: "miku",
		Chart: ChartSettings{RawBytes: true, LineStyle: "linear", WindowSeconds: 60},
	})
	if err != nil {
		t.Fatalf("saveStudioSettings: %v", err)
	}
	if saved.Version != storeSchemaVersion {
		t.Fatalf("Version = %d, 期望 %d", saved.Version, storeSchemaVersion)
	}

	loaded := loadStudioSettings(path)
	if !loaded.Exists {
		t.Fatal("写入后 Exists 应为 true")
	}
	if loaded.Settings != saved {
		t.Fatalf("读回 %+v，期望 %+v", loaded.Settings, saved)
	}
}

func TestStudioSettingsNormalizesInvalidFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"theme":"unknown","chart":{"rawBytes":true,"lineStyle":"cubic","windowSeconds":999}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := loadStudioSettings(path)
	if !got.Exists {
		t.Fatal("存在的文件 Exists 应为 true")
	}
	if got.Settings.Theme != "catppuccin" {
		t.Fatalf("非法主题未回退默认：%q", got.Settings.Theme)
	}
	if !got.Settings.Chart.RawBytes || got.Settings.Chart.LineStyle != "step" || got.Settings.Chart.WindowSeconds != 20 {
		t.Fatalf("非法曲线偏好未规范化：%+v", got.Settings.Chart)
	}
}

func TestStudioStateMigrationAndRecentProjects(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, "legacy", "window.json")
	statePath := filepath.Join(dir, "studio", "state.json")

	wantWin := windowGeometry{Width: 1280, Height: 800, X: 40, Y: 50, Maximised: true}
	if err := saveWindowGeometry(legacyPath, wantWin); err != nil {
		t.Fatalf("saveWindowGeometry: %v", err)
	}

	migrated := loadStudioState(statePath, legacyPath)
	if migrated.Window == nil || *migrated.Window != wantWin {
		t.Fatalf("未从旧 window.json 迁移窗口几何：%+v", migrated.Window)
	}

	p1 := filepath.Join(dir, "proj-a")
	p2 := filepath.Join(dir, "proj-b")
	migrated.RecentProjects = prependRecentProject(migrated.RecentProjects, p1, "Alpha")
	migrated.RecentProjects = prependRecentProject(migrated.RecentProjects, p2, "Beta")
	migrated.RecentProjects = prependRecentProject(migrated.RecentProjects, p1, "Alpha")

	if err := saveStudioState(statePath, migrated); err != nil {
		t.Fatalf("saveStudioState: %v", err)
	}

	reloaded := loadStudioState(statePath, "")
	if reloaded.Window == nil || *reloaded.Window != wantWin {
		t.Fatalf("窗口几何未持久化：%+v", reloaded.Window)
	}
	if len(reloaded.RecentProjects) != 2 {
		t.Fatalf("去重后应有 2 项最近工程，实际 %d：%+v", len(reloaded.RecentProjects), reloaded.RecentProjects)
	}
	if reloaded.RecentProjects[0].Root != filepath.Clean(p1) || reloaded.RecentProjects[1].Root != filepath.Clean(p2) {
		t.Fatalf("最近工程顺序不正确：%+v", reloaded.RecentProjects)
	}
}

func TestStudioDirRespectsEGAHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("EGA_HOME", home)
	if got, want := studioDir(), filepath.Join(home, "studio"); got != want {
		t.Fatalf("studioDir() = %q, 期望 %q", got, want)
	}
}
