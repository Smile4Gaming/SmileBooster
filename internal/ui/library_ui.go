//go:build windows

package ui

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/pctools"
	"gamebooster/internal/projlist"
	"gamebooster/internal/recorder"
	"gamebooster/internal/winsys"
)

// thumbs makes clip pictures for the Library, two at a time.
var thumbs = struct {
	sem  chan struct{}
	mu   sync.Mutex
	busy map[string]bool
}{sem: make(chan struct{}, 2), busy: map[string]bool{}}

func thumbPath(dataDir string, c recorder.Clip) string {
	st, _ := os.Stat(c.File)
	key := strings.ToLower(c.File)
	if st != nil {
		key += fmt.Sprintf("|%d|%d", st.Size(), st.ModTime().Unix())
	}
	h := sha1.Sum([]byte(key))
	return filepath.Join(dataDir, "thumbs", hex.EncodeToString(h[:8])+".jpg")
}

// clipThumb sends a clip's picture to the page (made once, then kept).
func (a *App) clipThumb(file string) {
	c, ok := a.rec.Library().Get(file)
	if !ok {
		return
	}
	out := thumbPath(a.dataDir, c)
	thumbs.mu.Lock()
	if thumbs.busy[out] {
		thumbs.mu.Unlock()
		return
	}
	thumbs.busy[out] = true
	thumbs.mu.Unlock()
	go func() {
		defer func() { thumbs.mu.Lock(); delete(thumbs.busy, out); thumbs.mu.Unlock() }()
		if _, err := os.Stat(out); err != nil {
			thumbs.sem <- struct{}{}
			at := min(max(c.Duration*0.3, 0), 20)
			err := recorder.Thumb(c.File, at, 480, out)
			<-thumbs.sem
			if err != nil {
				a.emit("lib_thumb", map[string]string{"file": file})
				return
			}
		}
		b, err := os.ReadFile(out)
		if err != nil {
			return
		}
		a.emit("lib_thumb", map[string]string{"file": file, "src": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)})
	}()
}

// openStudio opens a clip in the studio (its own window and process).
// mode is "" (full studio), "smart" (on the smart edit) or "trim" (quick trim).
func (a *App) openStudio(file, mode string) bool {
	if c, ok := a.rec.Library().Get(file); !ok || c.Shot {
		if i, ok := monFile(file); !ok || i.Kind != "video" {
			return false
		}
	}
	args := []string{"--studio", file}
	if mode == "trim" || mode == "smart" {
		args = append(args, "--"+mode)
	}
	if err := projlist.StartStudio(args...); err != nil {
		config.Logf("%s %v", i18n.T("ما قدرنا نفتح الاستوديو:"), err)
		return false
	}
	return true
}

// session remembers when game mode started, to gather that session's clips.
var session struct {
	mu    sync.Mutex
	start time.Time
}

// librarySession runs when game mode starts or ends: at the end, the clips made
// during the game are gathered as "today's clips" with a notification.
func (a *App) librarySession(active bool) {
	session.mu.Lock()
	defer session.mu.Unlock()
	if active {
		session.start = time.Now()
		a.momentsNew()
		return
	}
	start := session.start
	session.start = time.Time{}
	if start.IsZero() || time.Since(start) < 2*time.Minute {
		return
	}
	n, auto := 0, 0
	for _, c := range a.rec.Library().List() {
		if t, err := time.ParseInLocation("2006-01-02 15:04", c.Date, time.Local); err == nil && !t.Before(start.Truncate(time.Minute)) && !c.Edited && !c.Shot {
			if n++; c.Auto {
				auto++
			}
		}
	}
	if n == 0 {
		return
	}
	a.emit("lib_session", map[string]any{"count": n, "auto": auto})
	if a.store.Get().Notify {
		a.wv.Dispatch(func() {
			if auto > 0 {
				a.tray.Notify(fmt.Sprintf(i18n.T("عندك %s 🎬"), shotsAr(auto)), i18n.T("أقوى لحظات اللعب جاهزة بالمكتبة. شوفها واختار اللي يعجبك."))
				return
			}
			a.tray.Notify(i18n.T("مقاطع اليوم 🎬"), fmt.Sprintf(i18n.T("صوّرت %d مقطع باللعبة. تلقاها بالمكتبة تحت «اليوم»."), n))
		})
	}
}

func (a *App) bindLibrary(b func(string, any)) {
	b("gbLibList", func() map[string]any {
		list := a.rec.Library().List()
		var total int64
		for _, c := range list {
			total += c.Size
		}
		return map[string]any{"clips": list, "total": total, "folder": a.store.Get().Rec.Folder}
	})
	b("gbLibThumb", func(file string) { a.clipThumb(file) })
	// the studio's saved projects
	b("gbProjects", func() []projlist.Recent { return projlist.List(config.Dir()) })
	b("gbProjectOpen", func(path string) map[string]any {
		if path == "" {
			var ok bool
			if path, ok = projlist.Pick(); !ok {
				return map[string]any{"cancelled": true}
			}
		}
		_, source, err := projlist.Header(path)
		if err != nil {
			return map[string]any{"error": i18n.T("هذا الملف مو مشروع Smile Booster، أو خربان.")}
		}
		if _, err := os.Stat(source); projlist.NetHost(source) == "" && err != nil {
			return map[string]any{"error": i18n.T("المقطع الأصلي لهالمشروع مو موجود. يمكن انحذف أو انتقل.")}
		}
		if err := projlist.Launch(path); err != nil {
			return map[string]any{"error": err.Error()}
		}
		return map[string]any{"ok": true}
	})
	b("gbLibRename", func(file, name string) map[string]any {
		c, err := a.rec.Library().Rename(file, name)
		if err != nil {
			reason := "error"
			switch {
			case errors.Is(err, recorder.ErrBadName):
				reason = "bad"
			case errors.Is(err, os.ErrExist):
				reason = "exists"
			}
			return map[string]any{"ok": false, "reason": reason}
		}
		a.emit("rec_clips", a.rec.Library().List())
		return map[string]any{"ok": true, "clip": c}
	})
	b("gbStudioOpen", func(file, mode string) bool { return a.openStudio(file, mode) })
	b("gbStudioNew", func() bool {
		if err := projlist.StartStudio("--studio-new"); err != nil {
			config.Logf("%s %v", i18n.T("ما قدرنا نفتح الاستوديو:"), err)
			return false
		}
		return true
	})
	b("gbEmptyScan", func() {
		go func() { a.emit("empty_dirs", booster.FindEmptyDirs(booster.EmptyDirRoots(), 30*24*time.Hour, 4)) }()
	})
	b("gbEmptyRemove", func(paths []string) map[string]int {
		removed, kept := 0, 0
		for _, p := range paths {
			if booster.RemoveEmptyDir(p, booster.EmptyDirRoots()) == nil {
				removed++
			} else {
				kept++
			}
		}
		if removed > 0 {
			config.Logf(i18n.T("انحذف %d مجلد فاضي"), removed)
		}
		return map[string]int{"removed": removed, "kept": kept}
	})
}

var repairBusy, fileBusy atomic.Bool

func (a *App) bindRepair(b func(string, any)) {
	b("gbFileCheck", func() {
		if !fileBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer fileBusy.Store(false)
			path, ok := winsys.PickOpenFile(i18n.T("اختار الملف اللي تبي تفحصه"), i18n.T("كل الملفات"), "*.*")
			if !ok {
				a.emit("file_check", map[string]any{"cancelled": true})
				return
			}
			a.emit("file_check", map[string]any{"busy": true, "name": filepath.Base(path)})
			r, err := pctools.CheckFile(path)
			if err != nil {
				a.emit("file_check", map[string]any{"error": err.Error()})
				return
			}
			config.Logf(i18n.T("فحص ملف: %s (Defender: %s)"), r.Name, r.Defender)
			a.emit("file_check", map[string]any{"result": r})
		}()
	})
	b("gbRepairWindows", func() {
		if !a.admin {
			a.emit("repair_done", pctools.RepairResult{Error: "admin"})
			return
		}
		if !repairBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer repairBusy.Store(false)
			config.Logf("%s", i18n.T("بدأ إصلاح ملفات ويندوز (DISM و SFC)"))
			r := pctools.RepairWindows(func(step string) { a.emit("repair_progress", map[string]string{"step": step}) })
			config.Logf(i18n.T("إصلاح ويندوز: DISM=%s، SFC صلّح %d وما صلّح %d"), r.Image, r.SFC.Repaired, r.SFC.Failed)
			a.emit("repair_done", r)
		}()
	})
}
