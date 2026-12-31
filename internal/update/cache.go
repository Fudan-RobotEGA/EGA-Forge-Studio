package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Entry 的 CheckedAt 是最近一次尝试时间。失败时保留上一次成功结果及其时间。
type Entry struct {
	CheckedAt       int64    `json:"checkedAt"`
	Latest          string   `json:"latest,omitempty"`
	SuccessAt       int64    `json:"successAt,omitempty"`
	Failed          bool     `json:"failed,omitempty"`
	Notices         int      `json:"notices,omitempty"`
	FirstNotifiedAt int64    `json:"firstNotifiedAt,omitempty"`
	Notes           []string `json:"notes,omitempty"`
	NotesFor        string   `json:"notesFor,omitempty"`
}

type State struct {
	CLI       Entry            `json:"cli,omitempty"`
	Forge     map[string]Entry `json:"forge,omitempty"`
	SpawnedAt int64            `json:"spawnedAt,omitempty"`
}

func CacheFile(home string) (string, error) {
	if strings.TrimSpace(home) == "" {
		var err error
		home, err = EGAHomeDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(home, "update-check.json"), nil
}

func Read(file string) State {
	var s State
	if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &s) != nil {
		return State{}
	}
	return s
}

func Write(file string, s State) {
	if file == "" {
		return
	}
	dir := filepath.Dir(file)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, "update-check-*.tmp")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	encoder := json.NewEncoder(f)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(s)
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), file)
	}
}

func (e Entry) NeedsRefresh(now time.Time) bool {
	ttl := 24 * time.Hour
	if e.Failed {
		ttl = 6 * time.Hour
	}
	age := now.Sub(time.UnixMilli(e.CheckedAt))
	return e.CheckedAt <= 0 || age < 0 || age >= ttl
}

func (e Entry) result(latest string, err error, now time.Time) Entry {
	if e.SuccessAt == 0 && !e.Failed && e.Latest != "" {
		e.SuccessAt = e.CheckedAt
	}
	e.CheckedAt = now.UnixMilli()
	latest = strings.TrimSpace(latest)
	_, invalid := NormalizeReleaseTag(latest)
	e.Failed = err != nil || invalid != nil
	if !e.Failed {
		if e.Latest != latest {
			// 上游有更新版本时重置提醒计数，确保新版本首次提醒播完整版。
			e.Notices = 0
			e.FirstNotifiedAt = 0
			if e.NotesFor != latest {
				e.Notes = nil
				e.NotesFor = ""
			}
		}
		e.SuccessAt, e.Latest = e.CheckedAt, latest
	}
	return e
}

type Request struct {
	HomeDir                  string
	CheckCLI                 bool
	ForgeUpstream, ForgeRoot string
	Force                    bool
	Now                      func() time.Time
	ResolveCLI               func(time.Duration) (string, error)
	ResolveCLINotes          func(string, time.Duration) []string
	ResolveForge             func(string, string, time.Duration) (string, error)
}

// Check 供 CLI 后台子进程及 Studio 异步调用。两个源分别超时，不持有工程或会话锁。
func Check(req Request) State {
	file, _ := CacheFile(req.HomeDir)
	s := Read(file)
	now := req.Now
	if now == nil {
		now = time.Now
	}
	url := req.ForgeUpstream
	cli, forge := s.CLI, s.Forge[url]
	doCLI := req.CheckCLI && (req.Force || cli.NeedsRefresh(now()))
	doForge := url != "" && (req.Force || forge.NeedsRefresh(now()))
	if !doCLI && !doForge {
		return s
	}
	const timeout = 4 * time.Second
	var wg sync.WaitGroup
	if doCLI {
		wg.Go(func() {
			resolve := req.ResolveCLI
			if resolve == nil {
				resolve = ResolveSelfUpdateTagWithin
			}
			tag, err := resolve(timeout)
			cli = cli.result(tag, err, now())
			if !cli.Failed && cli.Latest != "" && cli.NotesFor != cli.Latest {
				fetchNotes := req.ResolveCLINotes
				if fetchNotes == nil && req.ResolveCLI == nil {
					fetchNotes = FetchCLIReleaseNotes
				}
				if fetchNotes != nil {
					if notes := fetchNotes(cli.Latest, 3*time.Second); len(notes) > 0 {
						cli.Notes = notes
						cli.NotesFor = cli.Latest
					}
				}
			}
		})
	}
	if doForge {
		wg.Go(func() {
			resolve := req.ResolveForge
			if resolve == nil {
				resolve = LatestStableTag
			}
			tag, err := resolve(req.ForgeRoot, url, timeout)
			forge = forge.result(tag, err, now())
		})
	}
	wg.Wait()
	// 请求期间其他进程可能刚更新过另一个上游。
	s = Read(file)
	if doCLI {
		s.CLI = cli
	}
	if doForge {
		if s.Forge == nil {
			s.Forge = make(map[string]Entry)
		}
		s.Forge[url] = forge
	}
	Write(file, s)
	return s
}

// Record 在显式 update / sync 成功查询后刷新同一缓存，空上游表示工具发布仓库。
func Record(home, upstream, tag string) {
	file, err := CacheFile(home)
	if err != nil {
		return
	}
	e := Entry{}.result(tag, nil, time.Now())
	if e.Failed {
		return
	}
	s := Read(file)
	if upstream == "" {
		s.CLI = e
	} else {
		if s.Forge == nil {
			s.Forge = make(map[string]Entry)
		}
		s.Forge[upstream] = e
	}
	Write(file, s)
}
