//go:build windows

package studio

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/projlist"
	"gamebooster/internal/winsys"
)

// ProjectsDir is where project files are saved by default.
func ProjectsDir() string { return projlist.Dir() }

var badName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

func (a *app) bindProjects(b func(string, any)) {
	// stProjectSave writes the project file (asking where the first time, or
	// always with "save as"); each save is also kept as a version.
	b("stProjectSave", func(p Project, as bool) map[string]any {
		if a.empty {
			return map[string]any{"cancelled": true}
		}
		p.Source, p.Duration = a.info.File, a.info.Duration
		p.Normalize()
		a.mu.Lock()
		path := a.projPath
		a.mu.Unlock()
		if path == "" || as {
			dir := ProjectsDir()
			_ = os.MkdirAll(dir, 0o755)
			name := strings.TrimSpace(badName.ReplaceAllString(a.clip.Title, " "))
			if name == "" {
				name = "Project"
			}
			if path != "" {
				dir, name = filepath.Dir(path), strings.TrimSuffix(filepath.Base(path), ProjectExt)
			}
			chosen, ok := winsys.PickSaveFile(i18n.T("احفظ المشروع"), i18n.T("مشروع Smile Booster"), "*"+ProjectExt, ProjectExt, dir, name+ProjectExt)
			if !ok {
				return map[string]any{"cancelled": true}
			}
			if !strings.EqualFold(filepath.Ext(chosen), ProjectExt) {
				chosen += ProjectExt
			}
			path = chosen
		}
		title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		now := time.Now()
		if err := WriteProjectFile(path, title, &p, now); err != nil {
			return map[string]any{"error": err.Error()}
		}
		if a.fresh { // from now on its draft goes with the project file
			old := a.draft
			a.draft = DraftPath(a.dataDir, path)
			_ = os.Rename(strings.TrimSuffix(old, ".json")+".view", a.viewFile())
			_ = os.Remove(old)
		}
		_ = p.Save(a.draft)
		_ = AddVersion(a.dataDir, &p, "save", now)
		projlist.Add(a.dataDir, projlist.Recent{Path: path, Title: title, Source: a.info.File, At: now.Unix()})
		a.mu.Lock()
		a.projPath, a.proj, a.lastVer = path, &p, now
		a.mu.Unlock()
		config.Logf(i18n.T("انحفظ مشروع الاستوديو: %s"), path)
		return map[string]any{"ok": true, "path": path, "title": title}
	})
	// stProjectOpen opens a project ("" asks which). The same clip's project
	// comes into this window; another clip's opens its own window.
	b("stProjectOpen", func(path string) map[string]any {
		if path == "" {
			var ok bool
			if path, ok = projlist.Pick(); !ok {
				return map[string]any{"cancelled": true}
			}
		}
		f, err := ReadProjectFile(path)
		if err != nil {
			return map[string]any{"error": i18n.T("هذا الملف مو مشروع Smile Booster، أو خربان.")}
		}
		if a.empty || !strings.EqualFold(filepath.Clean(f.Project.Source), filepath.Clean(a.info.File)) {
			if _, err := os.Stat(f.Project.Source); projlist.NetHost(f.Project.Source) == "" && err != nil {
				return map[string]any{"error": i18n.T("المقطع الأصلي لهالمشروع مو موجود. يمكن انحذف أو انتقل.")}
			}
			if err := projlist.Launch(path); err != nil {
				return map[string]any{"error": err.Error()}
			}
			if a.empty { // the empty window gives its place to the project's
				time.AfterFunc(1500*time.Millisecond, func() { a.wv.Dispatch(a.wv.Terminate) })
			}
			return map[string]any{"elsewhere": true, "title": f.Title}
		}
		if !askNet(f) {
			return map[string]any{"cancelled": true}
		}
		p, err := f.ForClip(a.info)
		if err != nil {
			return map[string]any{"error": i18n.T("المشروع ما يناسب هالمقطع (يمكن المقطع تغيّر بعد ما انحفظ المشروع).")}
		}
		a.mu.Lock()
		cur := a.proj
		a.mu.Unlock()
		_ = AddVersion(a.dataDir, cur, "restore", time.Now())
		_ = p.Save(a.draft)
		projlist.Add(a.dataDir, projlist.Recent{Path: path, Title: f.Title, Source: a.info.File, At: time.Now().Unix()})
		a.mu.Lock()
		a.proj, a.projPath = p, path
		a.mu.Unlock()
		return map[string]any{"project": p, "path": path, "title": f.Title}
	})
	b("stRecent", func() []projlist.Recent { return projlist.List(a.dataDir) })
	b("stVersions", func() []VersionInfo { return Versions(a.dataDir, a.info.File) })
	// stVersionLoad brings an old version back; the editing as it is now is kept first.
	b("stVersionLoad", func(id string) map[string]any {
		p, err := LoadVersion(a.dataDir, a.info, id)
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		a.mu.Lock()
		cur := a.proj
		a.mu.Unlock()
		_ = AddVersion(a.dataDir, cur, "restore", time.Now())
		_ = p.Save(a.draft)
		a.mu.Lock()
		a.proj = p
		a.mu.Unlock()
		return map[string]any{"project": p}
	})
}
