package ui

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// FloodMode 控制更新提醒动画的播放节奏。
type FloodMode string

const (
	// FloodModeAuto 按提醒次数自动选择：第 1 次与之后每逢第 5 次（6、11、16...）播完整版，其余播极速版。
	FloodModeAuto FloodMode = "auto"
	// FloodModeFull 完整版演出（开场动画 + 递进刷屏 + 横线铺展收尾 + 响铃）。
	FloodModeFull FloodMode = "full"
	// FloodModeFast 极速快播版（约 1.5 秒快闪重击 + 立刻定格最终横幅）。
	FloodModeFast FloodMode = "fast"
	// FloodModeStatic 仅输出静态无框横幅（无动画）。
	FloodModeStatic FloodMode = "static"
)

// UpdateNoticeItem 描述单个待更新组件（EGA-CLI 或 EGA-Forge）。
type UpdateNoticeItem struct {
	Name       string   // 例如 "EGA-CLI" 或 "EGA-Forge"
	Current    string   // 当前版本
	Latest     string   // 最新版本
	Command    string   // 推荐更新命令，如 "ega update" 或 "ega sync"
	AltCommand string   // 可选补充命令，如 "ega update --cli-only"
	Notes      []string // 变更日志行
}

// FloodOptions 配置一次更新提醒动画的播放参数。
type FloodOptions struct {
	Out     io.Writer
	Primary UpdateNoticeItem
	Extra   []UpdateNoticeItem
	Notices int // 本版本累计提醒次数（从 1 开始）
	Mode    FloodMode
	Intro   string // random / rain / train / type / glitch / scan / bounce / countdown / tape / progress / radar
	Seed    int64
	Speed   float64
	ANSI    bool
}

// ShouldPlayFullFlood 决定当前提醒次数是否播放完整版：第 1 次及之后每 5 次（1、6、11、16...）播完整版，其余播极速版。
func ShouldPlayFullFlood(notices int) bool {
	if notices <= 1 {
		return true
	}
	return (notices-1)%5 == 0
}

var floodPalette = []int{31, 32, 33, 34, 35, 36, 37, 91, 92, 93, 94, 95, 96, 97}
var floodBgPalette = []int{41, 43, 44, 45, 46, 101, 103, 104, 105, 106}

var floodAllIntros = []string{
	"rain", "train", "type", "glitch", "scan",
	"bounce", "countdown", "tape", "progress", "radar",
}

type floodRenderer struct {
	rng     *rand.Rand
	w       *bufio.Writer
	ansi    bool
	lines   int
	cols    int
	rows    int
	intro   string
	primary UpdateNoticeItem
	extra   []UpdateNoticeItem
	notices int
}

// PlayUpdateFlood 在指定输出流（通常为 stderr）播放更新提醒动画，并在结尾定格无框横幅。
func PlayUpdateFlood(opts FloodOptions) {
	out := opts.Out
	if out == nil {
		out = os.Stderr
	}
	if opts.Notices < 1 {
		opts.Notices = 1
	}
	speed := opts.Speed
	if speed <= 0 {
		speed = 1.0
	}
	seed := opts.Seed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	mode := opts.Mode
	if mode == "" || mode == FloodModeAuto {
		if ShouldPlayFullFlood(opts.Notices) {
			mode = FloodModeFull
		} else {
			mode = FloodModeFast
		}
	}
	cols, rows := TerminalSize()
	r := &floodRenderer{
		rng:     rand.New(rand.NewSource(seed)),
		w:       bufio.NewWriter(out),
		ansi:    opts.ANSI && !ColorDisabled(),
		cols:    cols,
		rows:    rows,
		intro:   opts.Intro,
		primary: opts.Primary,
		extra:   opts.Extra,
		notices: opts.Notices,
	}

	// 无色/静态模式直接吐出干净无框横幅。
	if mode == FloodModeStatic || !r.ansi {
		r.staticBanner()
		_ = r.w.Flush()
		return
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)

	r.write("\x1b[?25l") // 隐藏光标
	_ = r.w.Flush()
	defer func() {
		r.write("\x1b[0m\x1b[?25h") // 无论如何恢复颜色与光标
		_ = r.w.Flush()
	}()

	interrupted := false
	switch mode {
	case FloodModeFast:
		interrupted = r.playFast(sig, speed)
	default:
		interrupted = r.playFull(sig, speed)
	}

	outroDone := false
	if !interrupted {
		interrupted = r.outro(mode == FloodModeFast, sig, speed)
		outroDone = !interrupted
	}

	if !outroDone {
		r.clearScreen()
		r.staticBanner()
		_ = r.w.Flush()
	}
}

// playFast 极速快播版：约 1.2~1.8 秒快速重击 + 1 轮闪电闪切，随即进入收尾横幅。
func (r *floodRenderer) playFast(interrupt <-chan os.Signal, speed float64) bool {
	fastSpeed := speed * 2.4
	wait := makeWait(interrupt, fastSpeed)
	level := min(3, max(1, (r.notices-1)/2))

	// 1) 快速大字重击（轻微抖动）
	if r.slam(level, wait) {
		return true
	}
	if !wait(280) {
		return true
	}

	// 2) 闪电弹幕连闪 2~3 帧
	flashes := 2 + r.rng.Intn(2)
	for i := 0; i < flashes; i++ {
		r.flashScreen(level)
		_ = r.w.Flush()
		if !wait(130) {
			return true
		}
	}

	// 3) 极短空白清扫过渡
	for i := 0; i < 16; i++ {
		r.write("\n")
		r.lines++
		_ = r.w.Flush()
		if !wait(10) {
			return true
		}
	}
	return false
}

// playFull 完整版演出：随机 10 选 1 开场动画 + 递进刷屏；随着提醒次数增加，时长与暴躁度逐步升级。
func (r *floodRenderer) playFull(interrupt <-chan os.Signal, speed float64) bool {
	// 第 1 次：约 7.5 秒（完整开场 + 2 轮递进）；第 6 次：~12 秒；第 11 次及以上：~17 秒满血暴力档。
	duration := 7500 * time.Millisecond
	startLevel := 0
	if r.notices >= 11 {
		duration = 17 * time.Second
		startLevel = 2
	} else if r.notices >= 6 {
		duration = 12 * time.Second
		startLevel = 1
	}

	deadline := time.Now().Add(time.Duration(float64(duration) / speed))
	wait := makeWait(interrupt, speed)

	if time.Now().Before(deadline) {
		if r.introPlay(deadline, wait) {
			return true
		}
	}

	for cycle := 0; ; cycle++ {
		if cycle > 0 && !time.Now().Before(deadline) {
			break
		}
		level := min(3, startLevel+cycle)
		noticeNo := r.notices + cycle

		// 1) 清屏重击：大字砸屏幕中央并左右抖动
		if r.slam(level, wait) {
			return true
		}
		if !wait(1050 - level*100) {
			return true
		}

		// 2) 慢速信息流
		r.clearScreen()
		_ = r.w.Flush()
		infoLines := 2 + min(level, 2)
		for i := 0; i < infoLines; i++ {
			r.writeLine(r.infoLine(noticeNo, level))
			_ = r.w.Flush()
			if !wait(360 - level*45 + r.rng.Intn(50)) {
				return true
			}
		}
		if !wait(500 - level*80) {
			return true
		}

		// 3) 空白刷页：档位越高空页越多、越快
		blanks := 20 + level*35 + r.rng.Intn(14+level*20)
		pace := []int{16, 11, 7, 4}[level]
		for i := 0; i < blanks; i++ {
			r.write("\n")
			r.lines++
			_ = r.w.Flush()
			if !wait(pace + r.rng.Intn(3)) {
				return true
			}
		}
		if !wait(300 - level*40) {
			return true
		}

		// 4) 打嗝：固定左上角原地覆盖闪 2~3 次
		if r.rng.Intn(100) < 35+level*18 {
			stutter := r.infoLine(noticeNo, level)
			repeats := 2
			if level >= 2 {
				repeats = 3
			}
			r.clearScreen()
			for i := 0; i < repeats; i++ {
				r.moveTo(1, 1)
				r.write("\x1b[2K" + stutter)
				_ = r.w.Flush()
				if !wait(175 - level*20) {
					return true
				}
			}
			r.lines += repeats
		}

		// 5) 最高档：弹幕连击 + 极速空页
		if level >= 3 {
			flashes := 2 + r.rng.Intn(3)
			for i := 0; i < flashes; i++ {
				r.flashScreen(level)
				_ = r.w.Flush()
				if !wait(105 + r.rng.Intn(55)) {
					return true
				}
			}
			extra := 90 + r.rng.Intn(70)
			for i := 0; i < extra; i++ {
				r.write("\n")
				r.lines++
				_ = r.w.Flush()
				if !wait(3 + r.rng.Intn(3)) {
					return true
				}
			}
			if !wait(200) {
				return true
			}
		}
	}
	return false
}

func makeWait(interrupt <-chan os.Signal, speed float64) func(int) bool {
	return func(ms int) bool {
		if ms <= 0 {
			return true
		}
		d := time.Duration(float64(ms) * float64(time.Millisecond) / speed)
		if d < time.Millisecond {
			d = time.Millisecond
		}
		select {
		case <-interrupt:
			return false
		case <-time.After(d):
			return true
		}
	}
}

func (r *floodRenderer) slam(level int, wait func(int) bool) bool {
	var raw []string
	if r.rng.Intn(10) < 7-level {
		phrase := pickFitArt(r.rng, r.cols, r.artPhrases(level))
		art := floodArtLines(phrase)
		raw = art[:]
	} else {
		raw = []string{r.slamSlogan(level)}
	}
	width := 0
	for _, line := range raw {
		if w := VisibleWidth(line); w > width {
			width = w
		}
	}
	height := len(raw)
	row := max(1, r.rows/2-height/2)
	col := max(1, (r.cols-width)/2+1)

	code := floodPalette[r.rng.Intn(len(floodPalette))]
	colored := make([]string, len(raw))
	for i, line := range raw {
		colored[i] = r.boldf(code, line)
	}

	offsets := []int{0, -1, 1, 0}
	switch level {
	case 1:
		offsets = []int{0, -2, 2, -1, 0}
	case 2:
		offsets = []int{0, -3, 3, -2, 2, 0}
	case 3:
		offsets = []int{0, -4, 4, -3, 3, -2, 2, 0}
	}
	frameWait := 80 - level*10
	for i, off := range offsets {
		r.clearScreen()
		for j, line := range colored {
			r.moveTo(row+j, max(1, col+off))
			r.write(line)
		}
		_ = r.w.Flush()
		if i == 0 {
			r.lines += height
		}
		if !wait(frameWait) {
			return true
		}
	}
	return false
}

func (r *floodRenderer) flashScreen(level int) {
	r.clearScreen()
	code := floodPick(r.rng, []int{91, 93, 95, 96, 31, 33})
	if r.rng.Intn(2) == 0 {
		phrase := pickFitArt(r.rng, r.cols, r.artPhrases(level))
		lines := floodArtLines(phrase)
		width := VisibleWidth(lines[0])
		row := max(1, r.rows/2-2+r.rng.Intn(3)-1)
		col := max(1, (r.cols-width)/2+1+r.rng.Intn(5)-2)
		for i, line := range lines {
			r.moveTo(row+i, col)
			r.write(r.boldf(code, line))
		}
		r.lines += 5
		return
	}
	text := r.slamSlogan(level)
	row := max(1, r.rows/2+r.rng.Intn(5)-2)
	col := max(1, (r.cols-VisibleWidth(text))/2+1)
	r.moveTo(row, col)
	r.write(r.boldf(code, text))
	r.lines++
}

func (r *floodRenderer) artPhrases(level int) []string {
	lat := strings.TrimPrefix(r.primary.Latest, "v")
	tiers := [][]string{
		{"NEW VERSION", "UPDATE!"},
		{"UPDATE NOW", "PLEASE UPDATE"},
		{"STOP IGNORING", "UPDATE NOW", "GET V" + lat},
		{"DONT IGNORE", "STOP IGNORING", "GET V" + lat, "PLEASE UPDATE"},
	}
	return tiers[min(level, 3)]
}

func pickFitArt(rng *rand.Rand, cols int, phrases []string) string {
	var fit []string
	for _, phrase := range phrases {
		if len(phrase)*6-1 <= cols-4 {
			fit = append(fit, phrase)
		}
	}
	if len(fit) == 0 {
		return phrases[0]
	}
	return fit[rng.Intn(len(fit))]
}

func (r *floodRenderer) slamSlogan(level int) string {
	cur := strings.TrimPrefix(r.primary.Current, "v")
	lat := strings.TrimPrefix(r.primary.Latest, "v")
	name := r.primary.Name
	cmd := r.primary.Command
	switch min(level, 3) {
	case 0:
		return fmt.Sprintf("%s 有新版本 v%s（当前 v%s）", name, lat, cur)
	case 1:
		return fmt.Sprintf("请运行 %s 更新到 v%s", cmd, lat)
	case 2:
		return fmt.Sprintf("v%s 已发布，你还在 v%s", lat, cur)
	default:
		return fmt.Sprintf("别再无视了：运行 %s 更新到 v%s", cmd, lat)
	}
}

func (r *floodRenderer) infoLine(notices, level int) string {
	switch r.rng.Intn(10) {
	case 0, 1, 2, 3:
		return r.sloganLine(notices, level)
	case 4, 5, 6:
		return r.versionLine(level)
	case 7, 8:
		if len(r.primary.Notes) > 0 {
			return r.changelogLine()
		}
		return r.sloganLine(notices, level)
	default:
		return r.stripeLine()
	}
}

func (r *floodRenderer) sloganLine(notices, level int) string {
	cur := strings.TrimPrefix(r.primary.Current, "v")
	lat := strings.TrimPrefix(r.primary.Latest, "v")
	name := r.primary.Name
	cmd := r.primary.Command
	tiers := [][]string{
		{
			fmt.Sprintf("%s 有新版本 v%s（当前 v%s）", name, lat, cur),
			fmt.Sprintf("当前 v%s → 最新 v%s", cur, lat),
			fmt.Sprintf("运行 %s 即可更新", cmd),
			"更新是免费的",
		},
		{
			fmt.Sprintf("第 %d 次提醒：你还在 v%s", notices, cur),
			fmt.Sprintf("最新 v%s 已发布，当前 v%s", lat, cur),
			"每条命令都会提醒，直到你更新",
			fmt.Sprintf("v%s 在等你", lat),
		},
		{
			fmt.Sprintf("第 %d 次了：v%s 还要用多久？", notices, cur),
			"更新只要几秒钟，比看完这段动画快",
			fmt.Sprintf("v%s 在等你，你在看刷屏", lat),
			"你的队友已经在用新功能了",
		},
		{
			fmt.Sprintf("你已经第 %d 次无视这条提醒了", notices),
			fmt.Sprintf("%s v%s 仍在服役，最新 v%s", name, cur, lat),
			"再不更新，每条命令都来这一出",
			fmt.Sprintf("刷屏不会停，除非你 %s", cmd),
		},
	}
	pool := tiers[min(level, 3)]
	return r.boldf(floodPalette[r.rng.Intn(len(floodPalette))], "  "+floodPick(r.rng, pool))
}

func (r *floodRenderer) versionLine(level int) string {
	cur := strings.TrimPrefix(r.primary.Current, "v")
	lat := strings.TrimPrefix(r.primary.Latest, "v")
	cmd := r.primary.Command
	alt := r.primary.AltCommand
	if alt == "" {
		alt = cmd
	}
	tiers := [][]string{
		{fmt.Sprintf("%s v%s 已发布（当前 v%s）", r.primary.Name, lat, cur), "更新命令：" + cmd},
		{"更新命令：" + cmd, "快捷更新：" + alt},
		{"跳过提醒：--no-update-check", "更新命令：" + cmd},
		{"别滑了，运行 " + cmd, "更新命令：" + alt},
	}
	return r.boldf(33, "  "+floodPick(r.rng, tiers[min(level, 3)]))
}

func (r *floodRenderer) stripeLine() string {
	vers := strings.TrimPrefix(r.primary.Latest, "v")
	text := fmt.Sprintf(" %s 有新版本 v%s ", r.primary.Name, vers)
	fill := floodPick(r.rng, []string{"/", "!", "=", "#", "*"})
	line := strings.Repeat(fill, 4) + text
	target := min(r.cols-2, 56+r.rng.Intn(24))
	for VisibleWidth(line) < target {
		line += fill
	}
	return r.colorf(floodBgPalette[r.rng.Intn(len(floodBgPalette))], line)
}

func (r *floodRenderer) changelogLine() string {
	line := floodPick(r.rng, r.primary.Notes)
	if strings.HasPrefix(line, "-") {
		line = "  " + line
	}
	return r.colorf(floodPalette[r.rng.Intn(len(floodPalette))], line)
}

// ── 无边框硬核定格横幅（无圆角、无左右竖墙）──────────────────────────────────

type floodBannerRow struct {
	text  string
	code  int
	bold  bool
	isCmd bool
}

func (r *floodRenderer) bannerRows() []floodBannerRow {
	cur := strings.TrimPrefix(r.primary.Current, "v")
	lat := strings.TrimPrefix(r.primary.Latest, "v")
	barW := min(68, max(36, r.cols-2))
	heavy := strings.Repeat("═", barW)
	thin := strings.Repeat("─", barW)

	rows := []floodBannerRow{
		{text: heavy, code: 33, bold: true},
		{text: fmt.Sprintf("▎ 发现新版本 · %s  v%s → v%s", r.primary.Name, cur, lat), code: 93, bold: true},
	}
	if r.notices > 1 {
		rows = append(rows, floodBannerRow{
			text: fmt.Sprintf("  第 %d 次提醒（第 1 次及之后每 5 次完整播放，其余极速播报）", r.notices),
			code: 90,
		})
	}
	for _, ex := range r.extra {
		exCur := strings.TrimPrefix(ex.Current, "v")
		exLat := strings.TrimPrefix(ex.Latest, "v")
		rows = append(rows, floodBannerRow{
			text: fmt.Sprintf("  同时可更新：%s  v%s → v%s（%s）", ex.Name, exCur, exLat, ex.Command),
			code: 36,
		})
	}

	if len(r.primary.Notes) > 0 {
		rows = append(rows,
			floodBannerRow{text: thin, code: 90},
			floodBannerRow{text: "更新内容", code: 96, bold: true},
		)
		wrapW := max(28, barW-4)
		for _, raw := range r.primary.Notes {
			isBullet := strings.HasPrefix(raw, "- ")
			wrapped := Wrap(raw, wrapW)
			for idx, line := range wrapped {
				prefix := "  "
				if isBullet && idx > 0 {
					prefix = "    "
				}
				rows = append(rows, floodBannerRow{text: prefix + line, code: 0})
			}
		}
	}

	cmdText := "  运行更新：" + r.primary.Command
	if r.primary.AltCommand != "" {
		cmdText += "      " + r.primary.AltCommand
	}
	rows = append(rows,
		floodBannerRow{text: thin, code: 90},
		floodBannerRow{text: cmdText, code: 32, bold: true, isCmd: true},
		floodBannerRow{text: "  本次跳过：--no-update-check（环境变量 EGA_NO_UPDATE_CHECK=1）", code: 90},
		floodBannerRow{text: heavy, code: 90},
	)
	return rows
}

func (r *floodRenderer) formatBannerRow(row floodBannerRow) string {
	if row.code == 0 {
		return row.text
	}
	if row.bold {
		return r.boldf(row.code, row.text)
	}
	return r.colorf(row.code, row.text)
}

func (r *floodRenderer) staticBanner() {
	r.write("\n")
	for _, row := range r.bannerRows() {
		r.write(r.formatBannerRow(row) + "\n")
	}
}

// outro 收尾仪式：减速清屏 → 顶栏双横线扫出 → 逐行铺开 Changelog → 更新命令绿闪两下 + 响铃一次。
func (r *floodRenderer) outro(fast bool, interrupt <-chan os.Signal, speed float64) bool {
	if fast {
		speed *= 2.0
	}
	wait := makeWait(interrupt, speed)

	if !fast {
		for _, gap := range []int{4, 7, 12, 20} {
			r.write("\n")
			r.lines++
			_ = r.w.Flush()
			if !wait(gap) {
				return true
			}
		}
		if !wait(200) {
			return true
		}
	}

	r.clearScreen()
	rows := r.bannerRows()
	cmdIdx := -1
	for i, row := range rows {
		if row.isCmd {
			cmdIdx = i
			break
		}
	}

	// 顶栏金色横线向右扫出
	topRunes := []rune(rows[0].text)
	step := 4
	if fast {
		step = 10
	}
	for grown := step; grown < len(topRunes); grown += step {
		r.moveTo(1, 1)
		r.write(r.boldf(33, string(topRunes[:grown])) + "\x1b[K")
		_ = r.w.Flush()
		if !wait(18) {
			return true
		}
	}
	r.moveTo(1, 1)
	r.write(r.formatBannerRow(rows[0]) + "\x1b[K\n")
	_ = r.w.Flush()

	// 逐行铺开内容
	for i := 1; i < len(rows); i++ {
		r.write("\x1b[2K" + r.formatBannerRow(rows[i]) + "\n")
		_ = r.w.Flush()
		switch {
		case i <= 2:
			if !wait(90) {
				return true
			}
		case cmdIdx > 0 && i < cmdIdx:
			if !wait(35) {
				return true
			}
		case i == cmdIdx:
			if !wait(90) {
				return true
			}
		}
	}

	// 命令行绿闪两下 + 响铃一次
	if cmdIdx >= 0 && cmdIdx+1 <= r.rows {
		cmdText := rows[cmdIdx].text
		for flash := 0; flash < 2; flash++ {
			r.moveTo(cmdIdx+1, 1)
			r.write("\x1b[2K" + r.boldf(92, cmdText))
			_ = r.w.Flush()
			if !wait(140) {
				return true
			}
			r.moveTo(cmdIdx+1, 1)
			r.write("\x1b[2K" + r.colorf(32, cmdText))
			_ = r.w.Flush()
			if flash == 0 {
				if !wait(130) {
					return true
				}
			} else {
				r.write("\a")
				_ = r.w.Flush()
				if !wait(140) {
					return true
				}
			}
		}
		nextRow := min(len(rows)+1, r.rows)
		r.moveTo(nextRow, 1)
		r.write("\n")
		_ = r.w.Flush()
	}
	return false
}

// ── 10 种随机开场动画 ────────────────────────────────────────────────────────

func (r *floodRenderer) introPlay(deadline time.Time, wait func(int) bool) bool {
	name := strings.ToLower(strings.TrimSpace(r.intro))
	if name == "" || name == "random" {
		name = floodPick(r.rng, floodAllIntros)
	}
	switch name {
	case "rain":
		return r.introCodeRain(deadline, wait)
	case "train":
		return r.introTrain(deadline, wait)
	case "type":
		return r.introTypewriter(deadline, wait)
	case "glitch":
		return r.introGlitch(deadline, wait)
	case "scan":
		return r.introScan(deadline, wait)
	case "countdown":
		return r.introCountdown(deadline, wait)
	case "tape":
		return r.introTape(deadline, wait)
	case "progress":
		return r.introProgress(deadline, wait)
	case "radar":
		return r.introRadar(deadline, wait)
	default:
		return r.introBounce(deadline, wait)
	}
}

type floodCell struct {
	ch   rune
	code int
}

type floodCanvas struct {
	cols  int
	rows  int
	cells [][]floodCell
}

func newFloodCanvas(cols, rows int) *floodCanvas {
	c := &floodCanvas{cols: cols, rows: rows, cells: make([][]floodCell, rows)}
	for i := range c.cells {
		c.cells[i] = make([]floodCell, cols)
	}
	return c
}

func (c *floodCanvas) put(row, col int, ch rune, code int) {
	if row < 0 || row >= c.rows || col < 0 || col >= c.cols {
		return
	}
	c.cells[row][col] = floodCell{ch: ch, code: code}
}

func (c *floodCanvas) putString(row, col int, text string, code int) {
	cur := col
	for _, ch := range text {
		w := RuneWidth(ch)
		c.put(row, cur, ch, code)
		if w == 2 && row >= 0 && row < c.rows && cur+1 >= 0 && cur+1 < c.cols {
			c.cells[row][cur+1] = floodCell{code: -1}
		}
		cur += w
	}
}

func (c *floodCanvas) render(r *floodRenderer) {
	if !r.ansi {
		return
	}
	r.write("\x1b[H")
	for row := 0; row < c.rows; row++ {
		var b strings.Builder
		lastCode := 0
		for col := 0; col < c.cols; col++ {
			cl := c.cells[row][col]
			if cl.code == -1 {
				continue
			}
			ch := cl.ch
			if ch == 0 {
				ch = ' '
			}
			if cl.code != lastCode {
				if cl.code == 0 {
					b.WriteString("\x1b[0m")
				} else {
					fmt.Fprintf(&b, "\x1b[%dm", cl.code)
				}
				lastCode = cl.code
			}
			b.WriteRune(ch)
		}
		if lastCode != 0 {
			b.WriteString("\x1b[0m")
		}
		b.WriteString("\x1b[K")
		if row < c.rows-1 {
			b.WriteRune('\n')
		}
		r.write(b.String())
	}
	_ = r.w.Flush()
}

func (r *floodRenderer) introCodeRain(deadline time.Time, wait func(int) bool) bool {
	type column struct{ head, speed, length int }
	cols := make([]column, r.cols)
	for i := range cols {
		if r.rng.Intn(2) == 0 {
			cols[i] = column{head: -r.rng.Intn(r.rows), speed: 1 + r.rng.Intn(3), length: 6 + r.rng.Intn(10)}
		}
	}
	chars := []rune("01#$%&*+=@-")
	c := newFloodCanvas(r.cols, r.rows)
	end := time.Now().Add(1100 * time.Millisecond)
	for time.Now().Before(end) && time.Now().Before(deadline) {
		for i := range c.cells {
			for j := range c.cells[i] {
				c.cells[i][j] = floodCell{}
			}
		}
		for col, st := range cols {
			if st.length == 0 {
				continue
			}
			for k := 0; k < st.length; k++ {
				row := st.head - k
				if row < 0 || row >= r.rows {
					continue
				}
				code := 32
				switch {
				case k == 0:
					code = 97
				case k < 3:
					code = 92
				case k > st.length-3:
					code = 2
				}
				c.put(row, col, chars[r.rng.Intn(len(chars))], code)
			}
		}
		c.render(r)
		if !wait(55) {
			return true
		}
		for i := range cols {
			if cols[i].length == 0 {
				continue
			}
			cols[i].head += cols[i].speed
			if cols[i].head-cols[i].length > r.rows {
				cols[i] = column{head: -r.rng.Intn(4), speed: 1 + r.rng.Intn(3), length: 6 + r.rng.Intn(10)}
			}
		}
	}
	return !wait(240)
}

func (r *floodRenderer) introTypewriter(deadline time.Time, wait func(int) bool) bool {
	cur := strings.TrimPrefix(r.primary.Current, "v")
	lat := strings.TrimPrefix(r.primary.Latest, "v")
	lines := []string{
		fmt.Sprintf("%s 有新版本 v%s", r.primary.Name, lat),
		fmt.Sprintf("当前 v%s -> 最新 v%s", cur, lat),
		"运行 " + r.primary.Command + " 更新",
	}
	startRow := max(1, r.rows/2-len(lines)/2)
	total := 0
	for _, line := range lines {
		total += len([]rune(line))
	}
	typed := 0
	for {
		c := newFloodCanvas(r.cols, r.rows)
		remaining := typed
		cursorRow, cursorCol := startRow, 1
		for i, line := range lines {
			indent := max(1, (r.cols-VisibleWidth(line))/2)
			row := startRow + i
			if remaining <= 0 {
				cursorRow, cursorCol = row, indent
				break
			}
			runes := []rune(line)
			shown := min(remaining, len(runes))
			c.putString(row, indent, string(runes[:shown]), 97)
			cursorRow, cursorCol = row, indent+VisibleWidth(string(runes[:shown]))
			remaining -= shown
			if remaining == 0 && shown < len(runes) {
				break
			}
		}
		if (typed/2)%2 == 0 {
			c.put(cursorRow, cursorCol, '_', 92)
		}
		c.render(r)
		if typed >= total || !time.Now().Before(deadline) {
			break
		}
		typed++
		if !wait(40) {
			return true
		}
	}
	return !wait(550)
}

func (r *floodRenderer) introGlitch(deadline time.Time, wait func(int) bool) bool {
	noise := []rune("#%&$@*!?01=+")
	text := fmt.Sprintf("%s UPDATE v%s", r.primary.Name, strings.TrimPrefix(r.primary.Latest, "v"))
	end := time.Now().Add(900 * time.Millisecond)
	frame := 0
	for time.Now().Before(end) && time.Now().Before(deadline) {
		c := newFloodCanvas(r.cols, r.rows)
		for row := 0; row < r.rows; row++ {
			for col := 0; col < r.cols; col++ {
				if r.rng.Intn(5) == 0 {
					c.put(row, col, noise[r.rng.Intn(len(noise))], floodPick(r.rng, []int{90, 37, 32}))
				}
			}
		}
		if frame%3 == 2 {
			row := r.rows / 2
			col := max(1, (r.cols-VisibleWidth(text))/2)
			c.putString(row, col, text, 97)
		}
		c.render(r)
		frame++
		if !wait(55) {
			return true
		}
	}
	return !wait(180)
}

func (r *floodRenderer) introScan(deadline time.Time, wait func(int) bool) bool {
	cur := strings.TrimPrefix(r.primary.Current, "v")
	lat := strings.TrimPrefix(r.primary.Latest, "v")
	type msg struct {
		row  int
		text string
	}
	msgs := []msg{
		{r.rows/2 - 1, fmt.Sprintf("%s 有新版本 v%s", r.primary.Name, lat)},
		{r.rows / 2, fmt.Sprintf("v%s -> v%s", cur, lat)},
		{r.rows/2 + 1, "运行 " + r.primary.Command + " 更新"},
	}
	for scanRow := 0; scanRow < r.rows && time.Now().Before(deadline); scanRow++ {
		c := newFloodCanvas(r.cols, r.rows)
		for _, m := range msgs {
			if m.row >= 0 && m.row < r.rows && m.row < scanRow {
				indent := max(1, (r.cols-VisibleWidth(m.text))/2)
				c.putString(m.row, indent, m.text, 92)
			}
		}
		for col := 0; col < r.cols; col++ {
			c.put(scanRow, col, '=', 97)
		}
		c.render(r)
		if !wait(36) {
			return true
		}
	}
	return !wait(280)
}

func (r *floodRenderer) introBounce(deadline time.Time, wait func(int) bool) bool {
	text := "EGA v" + strings.TrimPrefix(r.primary.Latest, "v")
	width := VisibleWidth(text)
	x, y := 1, 1
	dx, dy := 2, 1
	code := 96
	end := time.Now().Add(1400 * time.Millisecond)
	for time.Now().Before(end) && time.Now().Before(deadline) {
		c := newFloodCanvas(r.cols, r.rows)
		c.putString(y, x, text, code)
		c.render(r)
		if !wait(55) {
			return true
		}
		x += dx
		y += dy
		if x <= 0 || x+width >= r.cols {
			dx = -dx
			x = max(0, min(x, max(0, r.cols-width-1)))
			code = floodPick(r.rng, []int{91, 92, 93, 94, 95, 96, 97})
		}
		if y <= 0 || y >= r.rows-1 {
			dy = -dy
			y = max(0, min(y, max(0, r.rows-2)))
			code = floodPick(r.rng, []int{91, 92, 93, 94, 95, 96, 97})
		}
	}
	return !wait(180)
}

func (r *floodRenderer) introCountdown(deadline time.Time, wait func(int) bool) bool {
	steps := []string{"3", "2", "1", "GO!"}
	for _, step := range steps {
		if !time.Now().Before(deadline) {
			break
		}
		art := floodArtLines(step)
		width := VisibleWidth(art[0])
		row := max(1, r.rows/2-2)
		col := max(1, (r.cols-width)/2+1)
		code := 91
		frames := 1
		if step == "GO!" {
			code = 92
			frames = 3
		}
		for f := 0; f < frames; f++ {
			off := 0
			if frames > 1 {
				off = []int{0, -2, 2}[f]
			}
			c := newFloodCanvas(r.cols, r.rows)
			for j, line := range art {
				c.putString(row+j, max(1, col+off), line, code)
			}
			tag := "运行 " + r.primary.Command + " 更新"
			c.putString(min(r.rows-1, row+6), max(1, (r.cols-VisibleWidth(tag))/2), tag, 93)
			c.render(r)
			if !wait(115) {
				return true
			}
		}
		if !wait(110) {
			return true
		}
	}
	return !wait(180)
}

func (r *floodRenderer) introTape(deadline time.Time, wait func(int) bool) bool {
	lat := strings.TrimPrefix(r.primary.Latest, "v")
	const inner = 44
	lineRule := strings.Repeat("═", inner)
	end := time.Now().Add(1250 * time.Millisecond)
	counter := 0
	frame := 0
	baseRow := max(1, r.rows/2-3)
	for time.Now().Before(end) && time.Now().Before(deadline) {
		leftReel, rightReel := "(@)", "( )"
		if frame%2 == 0 {
			leftReel, rightReel = "( )", "(@)"
		}
		lines := []string{
			lineRule,
			PadRight(r.primary.Name+" TAPE  v"+lat, inner),
			"",
			PadRight(fmt.Sprintf("%s   ______   %s   COUNTER %04d", leftReel, rightReel, counter), inner),
			"",
			lineRule,
		}
		c := newFloodCanvas(r.cols, r.rows)
		col := max(1, (r.cols-inner)/2)
		for i, line := range lines {
			code := 97
			if i == 0 || i == len(lines)-1 {
				code = 93
			}
			c.putString(baseRow+i, col, line, code)
		}
		c.render(r)
		counter = (counter + 7 + r.rng.Intn(13)) % 10000
		frame++
		if !wait(45) {
			return true
		}
	}
	return !wait(180)
}

func (r *floodRenderer) introProgress(deadline time.Time, wait func(int) bool) bool {
	label := "正在提升更新意愿"
	barWidth := min(40, max(10, r.cols-16))
	for p := 0; p <= 100 && time.Now().Before(deadline); p += 5 + r.rng.Intn(5) {
		if p > 100 {
			p = 100
		}
		filled := p * barWidth / 100
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		text := fmt.Sprintf("[%s] %3d%%", bar, p)
		c := newFloodCanvas(r.cols, r.rows)
		centerRow := r.rows / 2
		c.putString(centerRow, max(1, (r.cols-VisibleWidth(text))/2), text, 93)
		c.putString(max(0, centerRow-2), max(1, (r.cols-VisibleWidth(label))/2), label, 96)
		c.render(r)
		if !wait(42) {
			return true
		}
	}
	burstChars := []rune("*#!+@%")
	for f := 0; f < 3 && time.Now().Before(deadline); f++ {
		c := newFloodCanvas(r.cols, r.rows)
		spread := float64(f+1) * 4
		cx := float64(r.cols) / 2
		cy := float64(r.rows) / 2
		for row := 0; row < r.rows; row++ {
			for col := 0; col < r.cols; col++ {
				dist := math.Hypot((float64(col)-cx)/2, float64(row)-cy)
				if dist <= spread && r.rng.Intn(3) == 0 {
					c.put(row, col, burstChars[r.rng.Intn(len(burstChars))], floodPick(r.rng, []int{91, 93, 97}))
				}
			}
		}
		msg := "UPDATE v" + strings.TrimPrefix(r.primary.Latest, "v")
		c.putString(r.rows/2, max(1, (r.cols-VisibleWidth(msg))/2), msg, 97)
		c.render(r)
		if !wait(70) {
			return true
		}
	}
	return !wait(180)
}

func (r *floodRenderer) introRadar(deadline time.Time, wait func(int) bool) bool {
	cx := float64(r.cols) / 2
	cy := float64(r.rows) / 2
	radius := math.Min(float64(r.rows)/2-2, float64(r.cols)/4-2)
	if radius < 4 {
		radius = 4
	}
	type blip struct{ x, y float64 }
	var blips []blip
	for i := 0; i < 4; i++ {
		ang := r.rng.Float64() * 2 * math.Pi
		d := (0.3 + 0.6*r.rng.Float64()) * radius
		blips = append(blips, blip{cx + math.Cos(ang)*d*2, cy + math.Sin(ang)*d})
	}
	angle := 0.0
	end := time.Now().Add(1350 * time.Millisecond)
	for time.Now().Before(end) && time.Now().Before(deadline) {
		c := newFloodCanvas(r.cols, r.rows)
		for row := 0; row < r.rows; row++ {
			for col := 0; col < r.cols; col++ {
				dx := (float64(col) - cx) / 2
				dy := float64(row) - cy
				dist := math.Hypot(dx, dy)
				if dist > radius {
					continue
				}
				ang := math.Atan2(dy, dx)
				diff := math.Mod(angle-ang+20*math.Pi, 2*math.Pi)
				switch {
				case diff < 0.18:
					c.put(row, col, '#', 97)
				case diff < 0.7:
					c.put(row, col, '.', 32)
				case math.Abs(dist-radius) < 0.6:
					c.put(row, col, '*', 92)
				default:
					c.put(row, col, '.', 2)
				}
			}
		}
		for _, bp := range blips {
			bang := math.Atan2(bp.y-cy, (bp.x-cx)/2)
			if math.Abs(math.Mod(angle-bang+20*math.Pi, 2*math.Pi)) < 0.35 && r.rng.Intn(3) != 0 {
				c.put(int(math.Round(bp.y)), int(math.Round(bp.x)), 'X', 91)
			}
		}
		text := "SCANNING v" + strings.TrimPrefix(r.primary.Latest, "v")
		c.putString(min(r.rows-1, int(cy)+2), max(1, (r.cols-VisibleWidth(text))/2), text, 93)
		c.render(r)
		angle += 0.35
		if !wait(45) {
			return true
		}
	}
	return !wait(180)
}

func floodTrainArt(smokePhase int, latest string) []string {
	smoke := []string{"  o  ", " o o ", "  o  ", " o   "}
	lat := strings.TrimPrefix(latest, "v")
	return []string{
		"          " + smoke[smokePhase%len(smoke)] + "                  ",
		"     ______        .  o  .              ",
		" ___|      |___   _______________       ",
		"|___|______|___|_| EGA v" + lat + "    |___________",
		"  (o)  (o)  (o) (o)   (o)   (o)   (o)   (o)  ",
	}
}

func (r *floodRenderer) introTrain(deadline time.Time, wait func(int) bool) bool {
	frame := floodTrainArt(0, r.primary.Latest)
	width := 0
	for _, line := range frame {
		if w := VisibleWidth(line); w > width {
			width = w
		}
	}
	codes := []int{90, 90, 93, 96, 93}
	x := -width
	phase := 0
	baseRow := max(0, r.rows/2-3)
	for x <= r.cols && time.Now().Before(deadline) {
		c := newFloodCanvas(r.cols, r.rows)
		for i, line := range floodTrainArt(phase, r.primary.Latest) {
			c.putString(baseRow+i, x, line, codes[min(i, len(codes)-1)])
		}
		c.render(r)
		if !wait(60) {
			return true
		}
		x += 6
		phase++
	}
	return !wait(240)
}

func (r *floodRenderer) clearScreen() {
	if r.ansi {
		r.write("\x1b[2J\x1b[H")
	} else {
		r.write("\n\n")
	}
}

func (r *floodRenderer) moveTo(row, col int) {
	if !r.ansi {
		return
	}
	if row < 1 {
		row = 1
	}
	if col < 1 {
		col = 1
	}
	r.write(fmt.Sprintf("\x1b[%d;%dH", row, col))
}

func (r *floodRenderer) writeLine(line string) {
	r.lines++
	r.write(line + "\n")
}

func (r *floodRenderer) write(s string) { _, _ = r.w.WriteString(s) }

func (r *floodRenderer) colorf(code int, s string) string {
	if !r.ansi {
		return s
	}
	return fmt.Sprintf("\x1b[%dm%s\x1b[0m", code, s)
}

func (r *floodRenderer) boldf(code int, s string) string {
	if !r.ansi {
		return s
	}
	return fmt.Sprintf("\x1b[1;%dm%s\x1b[0m", code, s)
}

var floodBlockFont = map[rune][5]string{
	'A': {" ### ", "#   #", "#####", "#   #", "#   #"},
	'C': {" ####", "#    ", "#    ", "#    ", " ####"},
	'D': {"#### ", "#   #", "#   #", "#   #", "#### "},
	'E': {"#####", "#    ", "#### ", "#    ", "#####"},
	'G': {" ####", "#    ", "#  ##", "#   #", " ####"},
	'I': {"#####", "  #  ", "  #  ", "  #  ", "#####"},
	'L': {"#    ", "#    ", "#    ", "#    ", "#####"},
	'N': {"#   #", "##  #", "# # #", "#  ##", "#   #"},
	'O': {" ### ", "#   #", "#   #", "#   #", " ### "},
	'P': {"#### ", "#   #", "#### ", "#    ", "#    "},
	'R': {"#### ", "#   #", "#### ", "#  # ", "#   #"},
	'S': {" ####", "#    ", " ### ", "    #", "#### "},
	'T': {"#####", "  #  ", "  #  ", "  #  ", "  #  "},
	'U': {"#   #", "#   #", "#   #", "#   #", " ### "},
	'V': {"#   #", "#   #", "#   #", " # # ", "  #  "},
	'W': {"#   #", "#   #", "# # #", "# # #", " # # "},
	'0': {" ### ", "#  ##", "# # #", "##  #", " ### "},
	'1': {"  #  ", " ##  ", "  #  ", "  #  ", "#####"},
	'2': {" ### ", "#   #", "  ## ", " #   ", "#####"},
	'3': {"#### ", "    #", " ### ", "    #", "#### "},
	'4': {"#   #", "#   #", "#####", "    #", "    #"},
	'5': {"#####", "#    ", "#### ", "    #", "#### "},
	'6': {" ### ", "#    ", "#### ", "#   #", " ### "},
	'7': {"#####", "   # ", "  #  ", " #   ", " #   "},
	'8': {" ### ", "#   #", " ### ", "#   #", " ### "},
	'9': {" ### ", "#   #", " ####", "    #", " ### "},
	'.': {"     ", "     ", "     ", "  ## ", "  ## "},
	'-': {"     ", "     ", "#####", "     ", "     "},
	'!': {"  #  ", "  #  ", "  #  ", "     ", "  #  "},
	' ': {"     ", "     ", "     ", "     ", "     "},
	'?': {" ### ", "#   #", "   # ", "     ", "   # "},
}

func floodArtLines(text string) [5]string {
	var out [5]string
	for _, ch := range strings.ToUpper(text) {
		glyph, ok := floodBlockFont[ch]
		if !ok {
			glyph = floodBlockFont['?']
		}
		for i := 0; i < 5; i++ {
			out[i] += glyph[i] + " "
		}
	}
	return out
}

func floodPick[T any](rng *rand.Rand, items []T) T { return items[rng.Intn(len(items))] }
