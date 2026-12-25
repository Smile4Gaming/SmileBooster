//go:build windows

package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"gamebooster/internal/config"
	"gamebooster/internal/crash"
	"gamebooster/internal/i18n"
	"gamebooster/internal/report"
	"gamebooster/internal/sysinfo"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

const (
	reportURL = "https://app.smileserver.uk/api/report"
	discord   = "https://discord.gg/AXfkXDvFgH"
)

var rep struct {
	watch sync.Once
	mu    sync.Mutex
	kind  string
	text  string       // what was shown to the user: only this is ever sent
	last  *crash.Crash // the crash being asked about
}

func bootTime() int64 { return time.Now().Add(-windows.DurationSinceBoot()).Unix() }

// CrashBegin marks that the program or the studio runs.
func CrashBegin(kind string) {
	crash.Begin(config.Dir(), kind, config.Version, time.Now(), bootTime())
}

func pidAlive(pid uint32, start int64) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)
	if r, _ := windows.WaitForSingleObject(h, 0); r == windows.WAIT_OBJECT_0 {
		return false
	}
	var c, e, k, u windows.Filetime
	if windows.GetProcessTimes(h, &c, &e, &k, &u) == nil && c.Nanoseconds()/1e9 > start+60 {
		return false // another program was given the same number
	}
	return true
}

// crashWatch looks for a program that closed by itself: once at the start,
// then every few seconds for the studio.
func (a *App) crashWatch() {
	pc := crash.PC{Alive: pidAlive, Version: config.Version, Boot: bootTime()}
	for {
		for _, c := range crash.Collect(a.dataDir, pc, time.Now()) {
			first, _, _ := strings.Cut(c.Text, "\n")
			config.Logf(i18n.T("انقفل بروحه: %s %s"), c.Kind, first)
			if crash.Ignored(a.dataDir, c) {
				continue
			}
			rep.mu.Lock()
			rep.last = &c
			rep.mu.Unlock()
			a.emit("crash", map[string]any{"kind": c.Kind, "at": c.At})
			if a.store.Get().Notify && !a.visible.Load() {
				a.wv.Dispatch(func() {
					a.tray.Notify(i18n.T("صارت مشكلة"), i18n.T("افتح Smile Booster عشان تشوفها، وتقدر تبلّغنا عنها."))
				})
			}
		}
		pc.Watched = true
		select {
		case <-a.stopWatch:
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func readTail(path string, n int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if len(b) > 1<<20 {
		b = b[len(b)-1<<20:]
	}
	return report.Tail(strings.ToValidUTF8(string(b), ""), n)
}

// reportText is everything that would be sent, made safe to share.
func (a *App) reportText(kind string, c *crash.Crash) string {
	var s strings.Builder
	fmt.Fprintf(&s, "Smile Booster %s | %s | admin: %v | lang: %s | %s\n", config.Version, kind, a.admin, a.store.Get().Lang, time.Now().Format("2006-01-02 15:04"))
	if c != nil {
		fmt.Fprintf(&s, "\n=== closed by itself (%s, version %s, %s) ===\n", c.Kind, c.Version, time.Unix(c.At, 0).Format("2006-01-02 15:04"))
		if c.Text == "" {
			s.WriteString("no details were left\n")
		} else {
			s.WriteString(c.Text + "\n")
		}
	}
	sp := sysinfo.Collect(false)
	fmt.Fprintf(&s, "\n=== PC ===\n%s\n", sp.OS)
	for _, g := range sp.Groups {
		for _, it := range g.Items { // the models only: no serial numbers, no details
			fmt.Fprintf(&s, "%s: %s\n", g.Title, it.Value)
		}
	}
	s.WriteString("\n=== log ===\n" + readTail(config.Log.Path(), 80) + "\n")
	if kind != "app" {
		s.WriteString("\n=== studio log ===\n" + readTail(filepath.Join(a.dataDir, "studio-log.txt"), 60) + "\n")
	}
	host, _ := os.Hostname()
	out := report.Scrub(s.String(), os.Getenv("USERNAME"), host, os.Getenv("COMPUTERNAME"), filepath.Base(os.Getenv("USERPROFILE")))
	if len(out) > 55<<10 {
		out = strings.ToValidUTF8(out[:55<<10], "")
	}
	return out
}

func postReport(kind, note, text string) error {
	b, _ := json.Marshal(map[string]string{"kind": kind, "version": config.Version, "note": note, "text": text})
	c := &http.Client{Timeout: 25 * time.Second}
	r, err := c.Post(reportURL, "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		return fmt.Errorf("the server answered %d", r.StatusCode)
	}
	return nil
}

func (a *App) bindReport(b func(string, any)) {
	// gbReport prepares the report and shows it; nothing is sent
	b("gbReport", func(kind string) {
		if kind != "app" && kind != "studio" {
			kind = "user"
		}
		go func() {
			rep.mu.Lock()
			c := rep.last
			rep.mu.Unlock()
			if kind == "user" {
				c = nil
			}
			text := a.reportText(kind, c)
			rep.mu.Lock()
			rep.kind, rep.text = kind, text
			rep.mu.Unlock()
			a.emit("report", map[string]any{"text": text})
		}()
	})
	b("gbReportSend", func(note string) {
		go func() {
			rep.mu.Lock()
			kind, text, c := rep.kind, rep.text, rep.last
			rep.mu.Unlock()
			if r := []rune(strings.TrimSpace(note)); len(r) > 800 {
				note = string(r[:800])
			}
			err := postReport(kind, note, text)
			if err == nil {
				if kind != "user" && c != nil {
					crash.Ignore(a.dataDir, *c) // told once is enough
				}
				config.Logf("%s", i18n.T("انرسل البلاغ"))
				a.emit("report_done", map[string]any{"ok": true})
				return
			}
			config.Logf("%s %v", i18n.T("ما انرسل البلاغ:"), err)
			p := filepath.Join(winsys.DesktopDir(), "SmileBooster report.txt")
			saved := os.WriteFile(p, []byte("\ufeff"+strings.TrimSpace(note)+"\r\n\r\n"+strings.ReplaceAll(text, "\n", "\r\n")), 0o644) == nil
			if saved {
				w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr("explorer.exe"), w32.StrPtr(`/select,"`+p+`"`), 0, w32.SW_SHOWNORMAL)
			}
			a.emit("report_done", map[string]any{"ok": false, "saved": saved, "discord": discord})
		}()
	})
	b("gbCrashIgnore", func() {
		rep.mu.Lock()
		c := rep.last
		rep.mu.Unlock()
		if c != nil {
			crash.Ignore(a.dataDir, *c)
		}
	})
}
