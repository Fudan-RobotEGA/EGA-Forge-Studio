package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
)

// Status 表示统一状态语义。
type Status string

const (
	StatusOK    Status = "OK"
	StatusInfo  Status = "INFO"
	StatusWarn  Status = "WARN"
	StatusError Status = "ERROR"
	StatusSkip  Status = "SKIP"
	StatusFlash Status = "FLASH"
)

// Printer 是命令输出渲染的统一入口，负责无框仪表盘排版、色彩、对齐与动效。
type Printer struct {
	Out      io.Writer
	ErrOut   io.Writer
	Style    Style
	ErrStyle Style
	Width    int
	IsTTY    bool
	ErrIsTTY bool
}

// New 根据 cobra.Command 的输出流构造 Printer。
func New(cmd *cobra.Command) *Printer {
	var out, errOut io.Writer = os.Stdout, os.Stderr
	if cmd != nil {
		out = cmd.OutOrStdout()
		errOut = cmd.ErrOrStderr()
	}
	return NewWithWriters(out, errOut)
}

// NewWithWriters 根据指定输出流自动探测终端能力构造 Printer。
func NewWithWriters(out, errOut io.Writer) *Printer {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	tc := SupportsTrueColor()
	outColor := ColorEnabled(out)
	errColor := ColorEnabled(errOut)
	outTTY := WriterIsTTY(out)
	errTTY := WriterIsTTY(errOut)
	width := 80
	if outTTY || errTTY || ForceColorEnabled() {
		width = TerminalWidth()
	}
	return &Printer{
		Out:      out,
		ErrOut:   errOut,
		Style:    Style{Color: outColor, TrueColor: tc && outColor},
		ErrStyle: Style{Color: errColor, TrueColor: tc && errColor},
		Width:    width,
		IsTTY:    outTTY,
		ErrIsTTY: errTTY,
	}
}

// NewPlain 构造固定无色、80 列宽的 Printer（常用于单测与非 TTY 渲染）。
func NewPlain(out, errOut io.Writer) *Printer {
	if out == nil {
		out = io.Discard
	}
	if errOut == nil {
		errOut = out
	}
	return &Printer{
		Out:    out,
		ErrOut: errOut,
		Width:  80,
	}
}

// Line 向主输出流写一行文本。
func (p *Printer) Line(text string) {
	_, _ = fmt.Fprintln(p.Out, text)
}

// Blank 输出一个空行。
func (p *Printer) Blank() {
	_, _ = fmt.Fprintln(p.Out)
}

// Divider 输出暗灰水平分隔线（上限 60 列，窄终端自动收缩）。
func (p *Printer) Divider() {
	w := min(60, max(24, p.Width-2))
	_, _ = fmt.Fprintln(p.Out, p.Style.Dim(strings.Repeat("─", w)))
}

// TitleBar 输出无边框顶栏：左侧高亮色条 `▎` + 粗体标题 + 暗灰元信息，并紧跟分隔线。
func (p *Printer) TitleBar(title string, meta ...string) {
	var cleanMeta []string
	for _, m := range meta {
		if strings.TrimSpace(m) != "" {
			cleanMeta = append(cleanMeta, m)
		}
	}
	if p.Style.Color {
		bar := p.Style.Accent("▎")
		head := bar + " " + p.Style.Bold(title)
		if len(cleanMeta) > 0 {
			head += " " + p.Style.Dim("· "+strings.Join(cleanMeta, " · "))
		}
		p.Line(head)
	} else {
		head := title
		if len(cleanMeta) > 0 {
			head += " · " + strings.Join(cleanMeta, " · ")
		}
		p.Line(head)
	}
	p.Divider()
}

// Section 输出分组标题。
func (p *Printer) Section(title string) {
	p.Blank()
	p.Line(p.Style.Bold(title))
}

// StatusBadge 返回带语义颜色的状态标签；彩色模式下使用清爽符号徽章，无色模式下保持 [OK] 等传统标签。
func (p *Printer) StatusBadge(st Status) string {
	return formatBadge(p.Style, st)
}

func formatBadge(s Style, st Status) string {
	if !s.Color {
		if st == StatusFlash {
			return "[OK]"
		}
		return "[" + string(st) + "]"
	}
	switch st {
	case StatusOK:
		return s.BrightGreen("✓ OK")
	case StatusFlash:
		return s.BrightGreen("⚡ OK")
	case StatusWarn:
		return s.BrightYellow("▲ WARN")
	case StatusError:
		return s.BrightRed("✗ ERR")
	case StatusSkip:
		return s.Gray("· SKIP")
	default:
		return s.BrightCyan("› INFO")
	}
}

// Status 输出一行状态信息。
func (p *Printer) Status(st Status, message string) {
	p.Line(p.StatusBadge(st) + " " + message)
}

// ErrStatus 向 stderr 输出一行状态信息。
func (p *Printer) ErrStatus(st Status, message string) {
	_, _ = fmt.Fprintln(p.ErrOut, formatBadge(p.ErrStyle, st)+" "+message)
}

// CheckRow 对齐输出诊断检查行（状态列 + 名称列 + 结果）。
func (p *Printer) CheckRow(st Status, name, result string) {
	badge := p.StatusBadge(st)
	badgeWidth := 8
	if p.Style.Color {
		badgeWidth = 8
	}
	_, _ = fmt.Fprintf(p.Out, "  %s %s  %s\n", PadRight(badge, badgeWidth), PadRight(name, 18), result)
}

// CheckDetail 在检查行下方输出缩进详情（彩色态支持树形连接线）。
func (p *Printer) CheckDetail(text string, last bool) {
	if p.Style.Color {
		branch := "├─ "
		if last {
			branch = "└─ "
		}
		_, _ = fmt.Fprintf(p.Out, "           %s%s\n", p.Style.Dim(branch), p.Style.Dim(text))
		return
	}
	_, _ = fmt.Fprintf(p.Out, "           %s\n", text)
}

// CheckHint 在检查行下方输出高亮建议命令。
func (p *Printer) CheckHint(text string) {
	if p.Style.Color {
		_, _ = fmt.Fprintf(p.Out, "           %s%s\n", p.Style.Dim("└─ 建议："), p.Style.BrightCyan(text))
		return
	}
	_, _ = fmt.Fprintf(p.Out, "           建议：%s\n", text)
}

// KV 按 CJK 实际显示宽度自动对齐键值摘要。
func (p *Printer) KV(pairs [][2]string) {
	maxKey := 0
	for _, pair := range pairs {
		if w := VisibleWidth(pair[0]); w > maxKey {
			maxKey = w
		}
	}
	if maxKey < 6 {
		maxKey = 6
	}
	for _, pair := range pairs {
		key := PadRight(pair[0], maxKey)
		if p.Style.Color {
			key = p.Style.Dim(key)
		}
		_, _ = fmt.Fprintf(p.Out, "  %s  %s\n", key, pair[1])
	}
}

// Bullets 输出统一缩进列表。
func (p *Printer) Bullets(items []string) {
	for _, item := range items {
		bullet := "-"
		if p.Style.Color {
			bullet = p.Style.Dim("-")
		}
		_, _ = fmt.Fprintf(p.Out, "  %s %s\n", bullet, item)
	}
}

// TreeItems 以树形连接线输出文件或变更条目（彩色态用 ├─ / └─，纯文本用 "  - "）。
func (p *Printer) TreeItems(items []string) {
	for i, item := range items {
		if p.Style.Color {
			branch := "├─"
			if i == len(items)-1 {
				branch = "└─"
			}
			_, _ = fmt.Fprintf(p.Out, "  %s %s\n", p.Style.Dim(branch), item)
		} else {
			_, _ = fmt.Fprintf(p.Out, "  - %s\n", item)
		}
	}
}

// DiffTag 渲染彩色差异标签：'+' 绿色、'~' 黄色、'-' 红色。
func (p *Printer) DiffTag(kind rune, label string) string {
	switch kind {
	case '+':
		return p.Style.BrightGreen("+ " + label)
	case '~':
		return p.Style.BrightYellow("~ " + label)
	case '-':
		return p.Style.BrightRed("- " + label)
	default:
		return label
	}
}

// Note 输出暗灰补充说明行。
func (p *Printer) Note(text string) {
	_, _ = fmt.Fprintf(p.Out, "  %s\n", p.Style.Dim(text))
}

// Hint 输出缩进的下一步行动建议。
func (p *Printer) Hint(text string) {
	if text == "" {
		return
	}
	if p.Style.Color {
		_, _ = fmt.Fprintf(p.Out, "  %s %s\n", p.Style.Dim("└─ 提示："), p.Style.BrightCyan(text))
		return
	}
	_, _ = fmt.Fprintf(p.Out, "  提示：%s\n", text)
}

// TableOptions 控制表格列对齐、空态提示与截断行为。
type TableOptions struct {
	RightAlign   map[int]bool // 按列索引右对齐（适合数值/ID/计数）
	EmptyMessage string       // 空表时的 [INFO] 提示，空串则不输出
	Indent       string       // 行前缀缩进（默认无）
	MaxWidth     int          // 最大宽度限制（默认取 Printer.Width）
}

// Table 输出 ANSI 感知、支持 CJK 双宽和超宽截断的对齐表格。
func (p *Printer) Table(headers []string, rows [][]string, opts TableOptions) {
	if len(rows) == 0 {
		if opts.EmptyMessage != "" {
			p.Status(StatusInfo, opts.EmptyMessage)
		}
		return
	}
	colCount := len(headers)
	widths := make([]int, colCount)
	for i, h := range headers {
		widths[i] = VisibleWidth(h)
	}
	for _, row := range rows {
		for i := 0; i < colCount && i < len(row); i++ {
			if w := VisibleWidth(row[i]); w > widths[i] {
				widths[i] = w
			}
		}
	}

	// 若总宽度超过终端可用宽度，适度收缩最后一列防止折行炸版。
	maxW := opts.MaxWidth
	if maxW <= 0 {
		maxW = p.Width
	}
	indentW := VisibleWidth(opts.Indent)
	if colCount > 1 && maxW >= 40 {
		total := indentW + (colCount-1)*2
		for _, w := range widths {
			total += w
		}
		if total > maxW {
			overflow := total - maxW
			last := colCount - 1
			minLast := max(10, VisibleWidth(headers[last]))
			if widths[last]-overflow >= minLast {
				widths[last] -= overflow
			} else if widths[last] > minLast {
				widths[last] = minLast
			}
		}
	}

	formatCell := func(cell string, col int, isHeader bool) string {
		if col == colCount-1 && VisibleWidth(cell) > widths[col] {
			cell = Truncate(cell, widths[col])
		}
		var padded string
		if opts.RightAlign != nil && opts.RightAlign[col] {
			padded = PadLeft(cell, widths[col])
		} else {
			padded = PadRight(cell, widths[col])
		}
		if isHeader {
			return p.Style.Bold(padded)
		}
		return padded
	}

	formatRow := func(row []string, isHeader bool) string {
		cells := make([]string, colCount)
		for i := 0; i < colCount; i++ {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			cells[i] = formatCell(cell, i, isHeader)
		}
		joined := strings.Join(cells, "  ")
		if !p.Style.Color {
			joined = strings.TrimRight(joined, " ")
		}
		return opts.Indent + joined
	}

	seps := make([]string, colCount)
	for i, w := range widths {
		seps[i] = strings.Repeat("─", w)
	}
	p.Line(formatRow(headers, true))
	p.Line(opts.Indent + p.Style.Dim(strings.Join(seps, "──")))
	for _, row := range rows {
		p.Line(formatRow(row, false))
	}
}

// Spinner 提供 TTY 下的轻量旋转加载指示器；非 TTY 自动退化为普通状态行。
type Spinner struct {
	printer *Printer
	label   string
	started time.Time
	active  bool
	stopCh  chan struct{}
	doneCh  chan struct{}
	once    sync.Once
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// StartSpinner 启动一个步骤加载动画（仅当输出为彩色 TTY 时旋转，否则立即打印一行状态）。
func (p *Printer) StartSpinner(label string) *Spinner {
	sp := &Spinner{
		printer: p,
		label:   label,
		started: time.Now(),
	}
	if !p.IsTTY || !p.Style.Color {
		p.Status(StatusInfo, label)
		return sp
	}
	sp.active = true
	sp.stopCh = make(chan struct{})
	sp.doneCh = make(chan struct{})
	go func() {
		defer close(sp.doneCh)
		ticker := time.NewTicker(80 * time.Millisecond)
		defer ticker.Stop()
		idx := 0
		render := func() {
			elapsed := formatElapsed(time.Since(sp.started))
			frame := p.Style.Accent(spinnerFrames[idx%len(spinnerFrames)])
			_, _ = fmt.Fprintf(p.Out, "\r\x1b[2K%s %s %s", frame, sp.label, p.Style.Dim(elapsed))
			idx++
		}
		render()
		for {
			select {
			case <-sp.stopCh:
				_, _ = fmt.Fprint(p.Out, "\r\x1b[2K")
				return
			case <-ticker.C:
				render()
			}
		}
	}()
	return sp
}

// Stop 结束 Spinner 并在原地落定最终状态行（空 message 表示只清理不打印）。
func (s *Spinner) Stop(st Status, message string) {
	s.once.Do(func() {
		if s.active {
			close(s.stopCh)
			<-s.doneCh
		}
		if message != "" {
			if s.printer.Style.Color {
				elapsed := formatElapsed(time.Since(s.started))
				s.printer.Status(st, message+" "+s.printer.Style.Dim("("+elapsed+")"))
			} else {
				s.printer.Status(st, message)
			}
		}
	})
}

// ProgressLine 在 TTY 下原地刷新单行进度条（用于下载、Ninja 编译等长任务）。
type ProgressLine struct {
	printer   *Printer
	started   time.Time
	lastDraw  time.Time
	activeTTY bool
	mu        sync.Mutex
}

// NewProgressLine 创建单行动态进度条。
func (p *Printer) NewProgressLine() *ProgressLine {
	return &ProgressLine{
		printer:   p,
		started:   time.Now(),
		activeTTY: p.IsTTY && p.Style.Color,
	}
}

// Update 刷新当前进度（current/total 为总量；detail 为右侧附加信息如当前文件或速率）。
func (pl *ProgressLine) Update(current, total int64, detail string) {
	if !pl.activeTTY {
		return
	}
	pl.mu.Lock()
	defer pl.mu.Unlock()
	now := time.Now()
	if current < total && now.Sub(pl.lastDraw) < 60*time.Millisecond {
		return
	}
	pl.lastDraw = now

	ratio := 0.0
	if total > 0 {
		ratio = float64(current) / float64(total)
	}
	pct := int(ratio * 100)
	if pct > 100 {
		pct = 100
	}
	barW := min(24, max(10, pl.printer.Width/4))
	bar := pl.printer.Style.ProgressBar(ratio, barW, "96")
	elapsed := formatElapsed(now.Sub(pl.started))
	line := fmt.Sprintf("  %s %3d%%  %s  %s", bar, pct, detail, pl.printer.Style.Dim("("+elapsed+")"))
	if VisibleWidth(line) > pl.printer.Width-1 {
		line = Truncate(line, pl.printer.Width-1)
	}
	_, _ = fmt.Fprintf(pl.printer.Out, "\r\x1b[2K%s", line)
}

// Clear 清除当前动态进度行，便于后续打印普通结果。
func (pl *ProgressLine) Clear() {
	if !pl.activeTTY {
		return
	}
	pl.mu.Lock()
	defer pl.mu.Unlock()
	_, _ = fmt.Fprint(pl.printer.Out, "\r\x1b[2K")
}

// FormatDuration 格式化耗时显示（例如 0.4s、12.8s、1m14s）。
func FormatDuration(d time.Duration) string {
	return formatElapsed(d)
}

func formatElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d >= time.Minute {
		mins := int(d / time.Minute)
		secs := int((d % time.Minute) / time.Second)
		return fmt.Sprintf("%dm%02ds", mins, secs)
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}
