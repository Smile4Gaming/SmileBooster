//go:build windows

package ui

import (
	"fmt"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/hotkey"
	"gamebooster/internal/i18n"
	"gamebooster/internal/winsys"
)

// freeHotkeys looks after shortcuts another program already has. First it
// waits a little (this program's own old copy may still be closing), then it
// picks a free one by itself, keeps it, and tells the user which.
func (a *App) freeHotkeys(failed []int) {
	combo := func(id int) string {
		s := a.store.Get()
		return map[int]string{hkRecord: s.RecHotkey, hkMarker: s.MarkerHotkey, hkReplay: s.Replay.Hotkey, hkShot: s.Clips.ShotHotkey, hkTrans: s.ScreenTr.Hotkey}[id]
	}
	try := func(id int, c string) bool {
		m, vk, ok := hotkey.Parse(c)
		return ok && a.hotkeys.Rebind(winsys.Hotkey{ID: id, Mods: m, Key: vk})
	}
	names := map[int]string{hkRecord: i18n.T("التصوير"), hkMarker: i18n.T("العلامة"), hkReplay: i18n.T("الإعادة الفورية"), hkShot: i18n.T("صورة الشاشة"), hkTrans: i18n.T("ترجمة الشاشة")}
	for _, id := range failed {
		old := combo(id)
		if old == "" { // the floating window's and game mode's own fixed ones
			config.Logf("%s", i18n.T("بعض الاختصارات مستخدمة من برنامج ثاني"))
			continue
		}
		ok := false
		for i := 0; i < 4 && !ok && !a.quitting.Load(); i++ {
			time.Sleep(2 * time.Second)
			if combo(id) != old { // changed by hand meanwhile
				ok = true
				break
			}
			ok = try(id, old)
		}
		if ok || a.quitting.Load() {
			continue
		}
		s := a.store.Get()
		got := ""
		for _, c := range hotkey.Spares(old, s.RecHotkey, s.MarkerHotkey, s.Replay.Hotkey, s.Clips.ShotHotkey, s.ScreenTr.Hotkey) {
			if try(id, c) {
				got = c
				break
			}
		}
		if got == "" {
			config.Logf(i18n.T("اختصار «%s» %s مستخدم من برنامج ثاني، تقدر تغيّره من صفحة التصوير"), names[id], old)
			continue
		}
		a.store.Update(func(s *config.Settings) {
			switch id {
			case hkRecord:
				s.RecHotkey = got
			case hkMarker:
				s.MarkerHotkey = got
			case hkReplay:
				s.Replay.Hotkey = got
			case hkShot:
				s.Clips.ShotHotkey = got
			case hkTrans:
				s.ScreenTr.Hotkey = got
			}
		})
		msg := fmt.Sprintf(i18n.T("اختصار «%s» %s ماخذه برنامج ثاني، فاخترنا لك %s بداله. تقدر تغيّره من صفحة التصوير."), names[id], old, got)
		config.Logf("%s", msg)
		a.addNote(msg, "warn")
		a.emit("settings", a.store.Get())
		a.emit("toast", map[string]string{"text": msg, "kind": "warn"})
		a.wv.Dispatch(func() { a.tray.Notify(i18n.T("غيّرنا اختصار"), msg) })
	}
	s := a.store.Get()
	a.recHotkeyFailed = !try(hkRecord, s.RecHotkey) || !try(hkMarker, s.MarkerHotkey)
}
