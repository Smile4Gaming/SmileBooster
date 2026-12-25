//go:build windows

package studio

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/projlist"
	"gamebooster/internal/recorder"
	"gamebooster/internal/winsys"
)

// startEmpty is the studio with nothing in it.
func (a *app) startEmpty() {
	a.empty = true
	a.clip = recorder.Clip{Title: i18n.T("مشروع جديد")}
	a.info = Info{Width: 1920, Height: 1080, FPS: 60}
	a.proj = &Project{Version: 1, Width: 1920, Height: 1080, FPS: 60, Segments: []Segment{}, Zoom: Zoom{Level: 1.8}, Vertical: Vertical{Layout: "blur"}}
	a.cache = filepath.Join(a.dataDir, "studio", "cache", "empty")
	_ = os.MkdirAll(a.cache, 0o755)
	a.draft = filepath.Join(a.cache, "none.json")
	go sweepDrafts(filepath.Join(a.dataDir, "studio", "drafts"))
}

// sweepDrafts removes the drafts of empty starts from over two weeks ago
// (what was worth keeping is among the projects).
func sweepDrafts(dir string) {
	list, _ := filepath.Glob(filepath.Join(dir, "new-*"))
	for _, f := range list {
		if st, err := os.Stat(f); err == nil && time.Since(st.ModTime()) > 14*24*time.Hour {
			_ = os.Remove(f)
		}
	}
}

// startWith begins a project with these files: the videos one after another
// on the timeline, everything among the project's files. It says "" or why it couldn't.
func (a *app) startWith(files []string) string {
	var got []MediaItem
	for _, e := range a.takeFiles(files) {
		if e == nil {
			continue
		}
		str := func(k string) string { v, _ := e[k].(string); return v }
		num := func(k string) int { v, _ := e[k].(int); return v }
		n, _ := e["len"].(float64)
		got = append(got, MediaItem{Kind: str("kind"), File: str("file"), Name: str("name"), Len: n,
			W: num("w"), H: num("h"), FPS: num("fps"), Audio: num("audio"), Codec: str("codec")})
	}
	base := baseVideo(got)
	if base < 0 {
		return "novideo"
	}
	a.fresh, a.empty = true, false
	if !a.loadClip(got[base].File, "") {
		a.fresh, a.empty = false, true
		return "bad"
	}
	a.clip.Title = i18n.T("مشروع جديد")
	a.proj.startWith(got, base)
	a.srv.Add("src", a.info.File)
	return ""
}

func projTitle(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// keepUnsaved puts a project that was started empty, changed and closed
// without saving among the projects, so the work isn't lost.
func (a *app) keepUnsaved() {
	a.mu.Lock()
	p, path, n := a.proj, a.projPath, a.edits
	a.mu.Unlock()
	if !a.fresh || path != "" || n == 0 || p == nil || len(p.Segments) == 0 {
		return
	}
	now := time.Now()
	path = recorder.UniquePath(filepath.Join(ProjectsDir(), i18n.T("ما انحفظ")+" "+now.Format("2006-01-02 15-04")+ProjectExt))
	if err := WriteProjectFile(path, projTitle(path), p, now); err != nil {
		config.Logf("studio: keeping an unsaved project: %v", err)
		return
	}
	_ = os.Remove(a.draft)
	projlist.Add(a.dataDir, projlist.Recent{Path: path, Title: projTitle(path), Source: p.Source, At: now.Unix()})
}

func (a *app) bindEmpty(b func(string, any)) {
	// stStart asks for the first files of an empty studio, then the page
	// loads again with the project in it
	b("stStart", func() map[string]any {
		if !a.empty {
			return nil
		}
		files, ok := winsys.PickOpenFiles(i18n.T("اختار الفيديوهات اللي تبي تمنتجها"), i18n.T("فيديوهات وصور وأصوات"), mediaPattern, winsys.DesktopDir())
		if !ok || len(files) == 0 {
			return nil
		}
		if why := a.startWith(files); why != "" {
			return map[string]any{"error": why}
		}
		a.wv.Dispatch(func() { a.wv.Navigate(a.srv.Base()) })
		return map[string]any{"ok": true}
	})
}
