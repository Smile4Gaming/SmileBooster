//go:build windows

package ui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/montage"
	"gamebooster/internal/recorder"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

// The Montage page: what the studio saved, and every file in the folders the
// user chose. Only files on this list can be opened or sent from the page.
var mon struct {
	mu             sync.Mutex
	files          map[string]montage.Item
	running, again bool
}

type monFolder struct {
	Path string `json:"path"`
	OK   bool   `json:"ok"` // false: its drive is out, or it was deleted
}

// monLoad looks over the folders and tells the page (off the window's thread:
// a slow or sleeping drive must not hold the window).
func (a *App) monLoad() {
	mon.mu.Lock()
	if mon.running {
		mon.again = true
		mon.mu.Unlock()
		return
	}
	mon.running = true
	mon.mu.Unlock()
	go func() {
		for {
			a.monScan()
			mon.mu.Lock()
			if !mon.again {
				mon.running = false
				mon.mu.Unlock()
				return
			}
			mon.again = false
			mon.mu.Unlock()
		}
	}()
}

func (a *App) monScan() {
	known, items := map[string]bool{}, []montage.Item{} // known: this program's files, and whether the studio made them
	for _, c := range a.rec.Library().List() {
		known[strings.ToLower(filepath.Clean(c.File))] = c.Edited
		if c.Edited {
			items = append(items, montage.Item{File: c.File, Title: c.Title, Kind: "video", Ext: montage.Ext(c.File), Date: c.Date, Size: c.Size,
				Duration: c.Duration, Width: c.Width, Height: c.Height, Studio: true})
		}
	}
	dirs, folders := a.store.Get().MontageFolders, []monFolder{}
	for _, d := range dirs {
		st, err := os.Stat(d)
		folders = append(folders, monFolder{d, err == nil && st.IsDir()})
	}
	raw := 0 // recordings of this program that lie in the same folder stay in the Library
	found, more := montage.Scan(dirs, func(f string) bool {
		edited, ok := known[strings.ToLower(f)]
		if ok && !edited {
			raw++
		}
		return ok
	})
	items = append(items, found...)
	files := make(map[string]montage.Item, len(items))
	for _, i := range items {
		files[strings.ToLower(i.File)] = i
	}
	mon.mu.Lock()
	mon.files = files
	mon.mu.Unlock()
	a.emit("montage", map[string]any{"items": items, "folders": folders, "more": more, "raw": raw})
}

// monFile gives a file on the Montage list.
func monFile(file string) (montage.Item, bool) {
	mon.mu.Lock()
	i, ok := mon.files[strings.ToLower(file)]
	mon.mu.Unlock()
	if !ok {
		return i, false
	}
	st, err := os.Stat(i.File)
	return i, err == nil && st.Mode().IsRegular()
}

type monInfo struct {
	Duration float64 `json:"duration"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
}

// monThumb sends a file's picture and length to the page (made once, then kept).
func (a *App) monThumb(file string) {
	i, ok := monFile(file)
	if !ok || i.Kind == "other" || i.Cloud {
		return
	}
	out := thumbPath(a.dataDir, recorder.Clip{File: i.File})
	side := strings.TrimSuffix(out, ".jpg") + ".json"
	thumbs.mu.Lock()
	if thumbs.busy[side] {
		thumbs.mu.Unlock()
		return
	}
	thumbs.busy[side] = true
	thumbs.mu.Unlock()
	go func() {
		defer func() { thumbs.mu.Lock(); delete(thumbs.busy, side); thumbs.mu.Unlock() }()
		var info monInfo
		b, err := os.ReadFile(side)
		if err != nil || json.Unmarshal(b, &info) != nil {
			thumbs.sem <- struct{}{}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			log, _ := recorder.RunFFmpegLow(ctx, []string{"-hide_banner", "-i", i.File}, nil)
			cancel()
			info.Duration, info.Width, info.Height = montage.ReadInfo(log)
			if i.Kind == "image" {
				info.Duration = 0
			}
			if i.Kind != "audio" {
				if _, err := os.Stat(out); err != nil {
					_ = recorder.Thumb(i.File, min(info.Duration*0.3, 20), 480, out)
				}
			}
			<-thumbs.sem
			if b, err := json.Marshal(info); err == nil && os.MkdirAll(filepath.Dir(side), 0o755) == nil {
				_ = os.WriteFile(side, b, 0o644)
			}
		}
		d := map[string]any{"file": file, "info": info, "src": ""}
		if i.Kind != "audio" {
			if b, err := os.ReadFile(out); err == nil {
				d["src"] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
			}
		}
		a.emit("mon_thumb", d)
	}()
}

func (a *App) bindMontage(b func(string, any)) {
	b("gbMonLoad", func() { a.monLoad() })
	b("gbMonThumb", func(file string) { a.monThumb(file) })
	b("gbMonFolderAdd", func() {
		go func() {
			start := a.store.Get().StudioFolder
			if start == "" {
				start = filepath.Join(os.Getenv("USERPROFILE"), "Videos")
			}
			p, ok := winsys.PickFolder(i18n.T("اختار مجلد الفيديوهات والملفات الجاهزة"), start)
			if !ok || p == "" {
				return
			}
			p = filepath.Clean(p)
			a.store.Update(func(s *config.Settings) {
				for _, d := range s.MontageFolders {
					if strings.EqualFold(d, p) {
						return
					}
				}
				s.MontageFolders = append(s.MontageFolders, p)
			})
			a.monLoad()
		}()
	})
	b("gbMonFolderRemove", func(p string) { // only from the list: the folder and its files stay
		a.store.Update(func(s *config.Settings) {
			var list []string
			for _, d := range s.MontageFolders {
				if !strings.EqualFold(d, p) {
					list = append(list, d)
				}
			}
			s.MontageFolders = list
		})
		a.monLoad()
	})
	b("gbMonFolderOpen", func(p string) {
		for _, d := range a.store.Get().MontageFolders {
			if strings.EqualFold(d, p) {
				winsys.OpenURL(d)
				return
			}
		}
	})
	reveal := func(f string) {
		w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr("explorer.exe"), w32.StrPtr(`/select,"`+f+`"`), 0, w32.SW_SHOWNORMAL)
	}
	b("gbMonOpen", func(file string) bool {
		i, ok := monFile(file)
		if ok && i.Kind == "other" { // never run a file from here: only show where it is
			reveal(i.File)
		} else if ok {
			winsys.OpenURL(i.File)
		}
		return ok
	})
	b("gbMonReveal", func(file string) {
		if i, ok := monFile(file); ok {
			reveal(i.File)
		}
	})
}
