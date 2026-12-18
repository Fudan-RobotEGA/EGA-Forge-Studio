package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSelfUpdateAssetMapping(t *testing.T) {
	cases := []struct {
		goos, goarch string
		want         string
		ok           bool
	}{
		{"windows", "amd64", "ega-windows-amd64.exe", true},
		{"linux", "amd64", "ega-linux-amd64", true},
		{"darwin", "arm64", "ega-darwin-arm64", true},
		{"darwin", "amd64", "", false},
	}
	for _, tc := range cases {
		got, ok := SelfUpdateCLIAsset(tc.goos, tc.goarch)
		if got != tc.want || ok != tc.ok {
			t.Errorf("SelfUpdateCLIAsset(%s, %s) = (%q, %v)，期望 (%q, %v)", tc.goos, tc.goarch, got, ok, tc.want, tc.ok)
		}
	}
	studioCases := []struct {
		goos, goarch string
		want         string
		ok           bool
	}{
		{"windows", "amd64", "ega-studio-windows-amd64.exe", true},
		{"linux", "amd64", "ega-studio-linux-amd64", true},
		{"darwin", "arm64", "ega-studio-darwin-arm64.zip", true},
		{"darwin", "amd64", "", false},
		{"linux", "arm64", "", false},
	}
	for _, tc := range studioCases {
		got, ok := SelfUpdateStudioAsset(tc.goos, tc.goarch)
		if got != tc.want || ok != tc.ok {
			t.Errorf("SelfUpdateStudioAsset(%s, %s) = (%q, %v)，期望 (%q, %v)", tc.goos, tc.goarch, got, ok, tc.want, tc.ok)
		}
	}
	if got := StudioInstallTarget("/home/user/.ega", "windows"); got != filepath.Join("/home/user/.ega", "studio", "ega-studio.exe") {
		t.Fatalf("StudioInstallTarget(windows) = %q", got)
	}
	if got := StudioInstallTarget("/home/user/.ega", "linux"); got != filepath.Join("/home/user/.ega", "studio", "ega-studio") {
		t.Fatalf("StudioInstallTarget(linux) = %q", got)
	}
	if got := StudioInstallTarget("/home/user/.ega", "darwin"); got != filepath.Join("/home/user/.ega", "studio", "ega-studio.app") {
		t.Fatalf("StudioInstallTarget(darwin) = %q", got)
	}
}

func TestDownloadAndInstallMacOSAppZip(t *testing.T) {
	macho := append([]byte{0xcf, 0xfa, 0xed, 0xfe}, make([]byte, 128)...)
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	header := &zip.FileHeader{Name: "ega-studio.app/Contents/MacOS/ega-studio", Method: zip.Deflate}
	header.SetMode(0o755)
	w, err := zw.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(macho); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipBytes := zipBuf.Bytes()
	sumBytes := sha256.Sum256(zipBytes)
	validHash := hex.EncodeToString(sumBytes[:])

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/download/v0.6.12/ega-studio-darwin-arm64.zip" {
			_, _ = w.Write(zipBytes)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	origDL := selfUpdateDownloadBase
	origMin := selfUpdateMinAssetSize
	t.Cleanup(func() {
		selfUpdateDownloadBase = origDL
		selfUpdateMinAssetSize = origMin
	})
	selfUpdateDownloadBase = server.URL + "/download"
	selfUpdateMinAssetSize = 32

	home := t.TempDir()
	target := StudioInstallTarget(home, "darwin")
	if err := os.MkdirAll(filepath.Join(target, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "Contents", "MacOS", "ega-studio"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := DownloadAndInstallSelfUpdate(SelfUpdateAssetOptions{
		Tag:          "v0.6.12",
		AssetName:    "ega-studio-darwin-arm64.zip",
		ExpectedHash: validHash,
		TargetPath:   target,
		CacheDir:     filepath.Join(home, "studio", "cache"),
		GOOS:         "darwin",
	}); err != nil {
		t.Fatalf("安装 macOS .app zip 失败：%v", err)
	}
	got, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "ega-studio"))
	if err != nil {
		t.Fatalf("读取安装后的二进制失败：%v", err)
	}
	if !bytes.Equal(got, macho) {
		t.Fatalf("安装后的二进制内容不匹配")
	}
}

func TestNormalizeAndCompareSemver(t *testing.T) {
	if tag, err := NormalizeReleaseTag("0.4.3"); err != nil || tag != "v0.4.3" {
		t.Fatalf("NormalizeReleaseTag(0.4.3) = (%q, %v)", tag, err)
	}
	if _, err := NormalizeReleaseTag("0.4.3-rc1"); err == nil {
		t.Fatal("带预发布后缀的标签应被拒绝")
	}
	cases := []struct {
		a, b string
		want int
	}{
		{"0.4.2", "0.4.3", -1},
		{"0.4.3-dev", "0.4.3", -1},
		{"0.4.3", "0.4.3", 0},
		{"v0.4.3", "0.4.3", 0},
		{"0.5.0", "0.4.3", 1},
	}
	for _, tc := range cases {
		got, ok := CompareSemver(tc.a, tc.b)
		if !ok || got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = (%d, %v)，期望 (%d, true)", tc.a, tc.b, got, ok, tc.want)
		}
	}
}

func TestDownloadAndInstallSelfUpdate(t *testing.T) {
	payload := append([]byte{'M', 'Z', 0x90, 0x00}, make([]byte, 128)...)
	sumBytes := sha256.Sum256(payload)
	validHash := hex.EncodeToString(sumBytes[:])
	checksumsBody := fmt.Sprintf("%s  ega-windows-amd64.exe\n", validHash)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/releases/latest":
			_, _ = fmt.Fprint(w, `{"tag_name":"v0.4.3"}`)
		case "/download/v0.4.3/checksums.txt":
			_, _ = fmt.Fprint(w, checksumsBody)
		case "/download/v0.4.3/ega-windows-amd64.exe":
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	origAPI := selfUpdateAPIBase
	origDL := selfUpdateDownloadBase
	origMin := selfUpdateMinAssetSize
	origSmoke := selfUpdateSmokeTest
	t.Cleanup(func() {
		selfUpdateAPIBase = origAPI
		selfUpdateDownloadBase = origDL
		selfUpdateMinAssetSize = origMin
		selfUpdateSmokeTest = origSmoke
	})
	selfUpdateAPIBase = server.URL + "/api"
	selfUpdateDownloadBase = server.URL + "/download"
	selfUpdateMinAssetSize = 64
	selfUpdateSmokeTest = func(stagedPath, expectedVersion string) error {
		if expectedVersion != "0.4.3" {
			return fmt.Errorf("unexpected version %q", expectedVersion)
		}
		return nil
	}

	tag, err := ResolveSelfUpdateTag("")
	if err != nil || tag != "v0.4.3" {
		t.Fatalf("ResolveSelfUpdateTag = (%q, %v)", tag, err)
	}
	checksums, err := FetchReleaseChecksums(tag)
	if err != nil || checksums["ega-windows-amd64.exe"] != validHash {
		t.Fatalf("FetchReleaseChecksums = (%v, %v)", checksums, err)
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "cli", "ega.exe")
	cache := filepath.Join(dir, "cli", "cache")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := DownloadAndInstallSelfUpdate(SelfUpdateAssetOptions{
		Tag:          tag,
		AssetName:    "ega-windows-amd64.exe",
		ExpectedHash: validHash,
		TargetPath:   target,
		CacheDir:     cache,
		GOOS:         "windows",
		SmokeVersion: true,
	}); err != nil {
		t.Fatalf("DownloadAndInstallSelfUpdate 失败：%v", err)
	}

	installed, err := os.ReadFile(target)
	if err != nil || string(installed) != string(payload) {
		t.Fatalf("目标二进制未正确替换（err=%v, len=%d）", err, len(installed))
	}

	// 校验 SHA-256 不匹配时不会覆盖现有文件。
	if err := DownloadAndInstallSelfUpdate(SelfUpdateAssetOptions{
		Tag:          tag,
		AssetName:    "ega-windows-amd64.exe",
		ExpectedHash: strings.Repeat("0", 64),
		TargetPath:   target,
		CacheDir:     cache,
		GOOS:         "windows",
		SmokeVersion: true,
	}); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("期望 SHA-256 校验失败，实际：%v", err)
	}

	// 校验冒烟测试失败时不会覆盖现有文件。
	selfUpdateSmokeTest = func(_, _ string) error { return errors.New("boom") }
	if err := DownloadAndInstallSelfUpdate(SelfUpdateAssetOptions{
		Tag:          tag,
		AssetName:    "ega-windows-amd64.exe",
		ExpectedHash: validHash,
		TargetPath:   target,
		CacheDir:     cache,
		GOOS:         "windows",
		SmokeVersion: true,
	}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("期望冒烟校验失败，实际：%v", err)
	}
	installed, err = os.ReadFile(target)
	if err != nil || string(installed) != string(payload) {
		t.Fatalf("校验失败后原二进制发生变化：%v", err)
	}
	if _, err := os.Stat(filepath.Join(cache, "ega-windows-amd64.tmp.exe")); !os.IsNotExist(err) {
		t.Fatalf("校验失败后暂存文件未清理：%v", err)
	}
}

func TestVerifyCLIVersionOutput(t *testing.T) {
	platform := runtime.GOOS + "/" + runtime.GOARCH
	cases := []struct {
		name, output string
		valid        bool
	}{
		{"精确版本", "EGA Forge Host CLI 0.4.3 (" + platform + ")", true},
		{"末尾换行", "EGA Forge Host CLI 0.4.3 (" + platform + ")\r\n", true},
		{"未来扩展多行输出", "EGA Studio CLI 0.4.3 (" + platform + ")\ncommit 1234567", true},
		{"旧版本", "EGA Forge Host CLI 0.4.2 (" + platform + ")", false},
		{"版本子串", "EGA Forge Host CLI 0.4.30 (" + platform + ")", false},
		{"预发布版本", "EGA Forge Host CLI 0.4.3-dev (" + platform + ")", false},
		{"额外输出", "error 0.4.3\nEGA Forge Host CLI 0.4.2 (" + platform + ")", false},
		{"无效格式", "0.4.3", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := verifyCLIVersionOutput(tc.output, "0.4.3")
			if (err == nil) != tc.valid {
				t.Fatalf("verifyCLIVersionOutput(%q) = %v", tc.output, err)
			}
		})
	}
}
