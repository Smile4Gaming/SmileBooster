//go:build windows

package ui

import (
	"errors"
	"fmt"
	"gamebooster/internal/i18n"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/proc"
	"gamebooster/internal/recorder"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

// recClock formats seconds as 01:23 or 1:02:03.
func recClock(s float64) string {
	t := int(s)
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%02d:%02d", t/60, t%60)
}

// recMessage turns a recorder error into a clear sentence (and a code for the page).
func recMessage(err error) (code, msg string) {
	switch {
	case err == nil:
		return "", ""
	case errors.Is(err, recorder.ErrNoEngine):
		return "no_engine", i18n.T("محرّك التصوير مب موجود. ثبّت البرنامج من جديد عشان ينزل معاه.")
	case errors.Is(err, recorder.ErrNoFolder):
		return "no_folder", i18n.T("اختار مكان حفظ المقاطع أول.")
	case errors.Is(err, recorder.ErrNoScreen):
		return "no_screen", i18n.T("ما لقينا شاشة نقدر نصوّرها على كرت الشاشة الأساسي.")
	case errors.Is(err, recorder.ErrNoEncoder):
		return "no_encoder", i18n.T("ما قدرنا نشغّل التصوير على كرت الشاشة. حدّث تعريف الكرت وجرّب مرة ثانية.")
	case errors.Is(err, recorder.ErrTooShort):
		return "too_short", i18n.T("التسجيل كان قصير جداً، فما انحفظ شي.")
	case strings.HasPrefix(err.Error(), "finish:"):
		return "finish", i18n.T("ما قدرنا نجهّز ملف MP4، بس التسجيل محفوظ بصيغة MKV بنفس المجلد.")
	case strings.HasPrefix(err.Error(), "engine:"):
		return "engine", i18n.T("التصوير وقف بسبب خطأ من محرّك التصوير، واللي تسجّل انحفظ. التفاصيل بالسجل.")
	}
	return "error", i18n.T("صار خطأ بالتصوير: ") + err.Error()
}

func (a *App) initRecorder() {
	a.rec = recorder.New(a.dataDir)
	a.rec.OnStatus = func(st recorder.Status) {
		a.emit("rec_status", st)
		text := ""
		switch st.State {
		case "starting":
			text = "● REC ..."
		case "recording":
			text = "● REC " + recClock(st.Elapsed)
			if t := a.markAt.Load(); t != 0 && time.Since(time.Unix(0, t)) < 1500*time.Millisecond {
				text = fmt.Sprintf(i18n.T("✦ علامة %d"), st.Markers)
			}
		case "saving":
			text = i18n.T("● جاري الحفظ...")
		}
		a.overlay.SetRec(text)
	}
	a.rec.OnDone = func(c recorder.Clip, err error) {
		code, msg := recMessage(err)
		a.emit("rec_done", map[string]any{"clip": c, "code": code, "error": msg})
		a.emit("rec_clips", a.rec.Library().List())
		if !a.store.Get().Notify {
			return
		}
		a.wv.Dispatch(func() {
			switch {
			case c.File != "" && err == nil:
				a.tray.Notify(i18n.T("انحفظ المقطع ✓"), fmt.Sprintf("%s (%s)", filepath.Base(c.File), recClock(c.Duration)))
			case c.File != "":
				a.tray.Notify(i18n.T("انحفظ المقطع، بس فيه ملاحظة"), msg)
			case code != "too_short":
				a.tray.Notify(i18n.T("ما انحفظ التسجيل"), msg)
			}
		})
	}
	if recorder.EngineReady() {
		go func() {
			_, _, _ = recorder.PickEncoder(a.store.Get().Rec.Codec) // test the encoder now, not on the first record
			if clips := a.rec.Recover(a.store.Get().Rec.Folder); len(clips) > 0 {
				a.emit("rec_clips", a.rec.Library().List())
				a.wv.Dispatch(func() {
					a.tray.Notify(i18n.T("رجّعنا تسجيل ما اكتمل ✓"), fmt.Sprintf(i18n.T("انحفظ %d مقطع كان ناقص بسبب إغلاق مفاجئ"), len(clips)))
				})
			}
		}()
	}
}

func (a *App) currentGame() string {
	st := a.currentState()
	if st.Active && len(st.GameNames) > 0 {
		return st.GameNames[0]
	}
	return ""
}

// recToggle starts or stops recording (hotkey, tray, page, Stream Deck).
func (a *App) recToggle() {
	if a.rec.Active() {
		a.rec.Stop()
		return
	}
	go func() {
		err := a.rec.Start(a.store.Get().Rec, a.currentGame())
		if err == nil {
			return
		}
		code, msg := recMessage(err)
		if code == "no_folder" {
			a.wv.Dispatch(func() { a.show() })
			a.emit("rec_need_folder", nil)
			return
		}
		a.emit("rec_done", map[string]any{"code": code, "error": msg})
		if a.store.Get().Notify {
			a.wv.Dispatch(func() { a.tray.Notify(i18n.T("ما بدأ التسجيل"), msg) })
		}
	}()
}

func (a *App) recMarker() {
	if a.rec.Marker() {
		a.markAt.Store(time.Now().UnixNano())
	}
}

// recApps lists programs that can be picked as a sound source: ones with a
// window now, plus the usual voice/music apps.
func recApps() []string {
	set := map[string]bool{"discord.exe": true, "spotify.exe": true, "chrome.exe": true, "obs64.exe": true}
	snap := proc.List()
	by := snap.ByPID()
	for pid := range winsys.VisibleWindowPIDs() {
		if p, ok := by[pid]; ok && p.Name != "" && p.Name != "explorer.exe" && p.Name != "smilebooster.exe" {
			set[p.Name] = true
		}
	}
	out := make([]string, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (a *App) recInfo() map[string]any {
	return map[string]any{
		"status":   a.rec.Status(),
		"engine":   recorder.EngineReady(),
		"settings": a.store.Get().Rec,
		"monitors": recorder.Monitors(),
		"devices":  recorder.AudioDevices(),
		"apps":     recApps(),
		"clips":    a.rec.Library().List(),
		"hotkeys":  !a.recHotkeyFailed,
	}
}

func (a *App) bindRecorder(b func(name string, fn any)) {
	b("gbRecInfo", func() map[string]any { return a.recInfo() })
	b("gbRecEncoder", func() {
		go func() {
			name, _, err := recorder.PickEncoder(a.store.Get().Rec.Codec)
			_, msg := recMessage(err)
			a.emit("rec_encoder", map[string]string{"name": name, "error": msg})
		}()
	})
	b("gbRecToggle", func() { a.recToggle() })
	b("gbRecMarker", func() { a.recMarker() })
	b("gbRecSave", func(r config.RecSettings) config.RecSettings {
		folder := a.store.Get().Rec.Folder // the folder only changes through the picker
		a.store.Update(func(s *config.Settings) { r.Folder = folder; s.Rec = r })
		a.meters.dirty.Store(true) // the tracks may have changed
		return a.store.Get().Rec
	})
	b("gbRecPickFolder", func() {
		go func() {
			start := a.store.Get().Rec.Folder
			if start == "" {
				start = filepath.Join(os.Getenv("USERPROFILE"), "Videos")
			}
			dir, ok := winsys.PickFolder(i18n.T("اختار مكان حفظ المقاطع"), start)
			if !ok {
				a.emit("rec_folder", map[string]any{"ok": false})
				return
			}
			a.store.Update(func(s *config.Settings) { s.Rec.Folder = dir })
			a.emit("rec_folder", map[string]any{"ok": true, "folder": dir})
		}()
	})
	b("gbRecClips", func() []recorder.Clip { return a.rec.Library().List() })
	b("gbRecOpen", func(file string) {
		if c, ok := a.rec.Library().Get(file); ok {
			winsys.OpenURL(c.File)
		}
	})
	b("gbRecReveal", func(file string) {
		if c, ok := a.rec.Library().Get(file); ok {
			w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr("explorer.exe"),
				w32.StrPtr(`/select,"`+c.File+`"`), 0, w32.SW_SHOWNORMAL)
		}
	})
	b("gbRecOpenFolder", func() {
		if f := a.store.Get().Rec.Folder; f != "" {
			winsys.OpenURL(f)
		}
	})
	b("gbRecDelete", func(file string) bool {
		err := a.rec.Library().Delete(file)
		a.emit("rec_clips", a.rec.Library().List())
		return err == nil
	})
}
