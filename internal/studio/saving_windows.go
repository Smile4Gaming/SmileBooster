//go:build windows

package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/ui"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

// studioView is where the user was in a project: the moment, the timeline's
// scale and how far it was scrolled.
type studioView struct {
	T  float64 `json:"t"`
	Px float64 `json:"px"`
	X  float64 `json:"x"`
}

func (a *app) viewFile() string { return strings.TrimSuffix(a.draft, ".json") + ".view" }

func (a *app) loadView() *studioView {
	b, err := os.ReadFile(a.viewFile())
	if err != nil {
		return nil
	}
	var v studioView
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	return &v
}

// folderInfo is a folder and the free room on its drive in MB (-1 = unknown).
func folderInfo(dir string) map[string]any {
	free := int64(-1)
	if p, err := windows.UTF16PtrFromString(dir); err == nil {
		var avail, all, allFree uint64
		if windows.GetDiskFreeSpaceEx(p, &avail, &all, &allFree) == nil {
			free = int64(avail >> 20)
		}
	}
	return map[string]any{"folder": dir, "free": free}
}

// flash makes the studio's button on the taskbar blink until the window is opened.
func (a *app) flash() {
	hwnd := uintptr(a.wv.Window())
	if fg, _, _ := w32.User32.NewProc("GetForegroundWindow").Call(); fg == hwnd {
		return
	}
	info := struct {
		size, _        uint32
		hwnd           uintptr
		flags, count   uint32
		timeout, _pad2 uint32
	}{hwnd: hwnd, flags: 0x2 | 0xC, count: 5} // the taskbar button, until it comes to the front
	info.size = uint32(unsafe.Sizeof(info))
	w32.User32.NewProc("FlashWindowEx").Call(uintptr(unsafe.Pointer(&info)))
}

const shareExt = ".sbstudio"

func (a *app) bindSaving(b func(string, any)) {
	b("stFolderInfo", func(string) map[string]any { return folderInfo(a.outFolder()) })
	b("stFolderPick", func(string) map[string]any {
		p, ok := winsys.PickFolder(i18n.T("وين تبي تحفظ الفيديو؟"), a.outFolder())
		if !ok || p == "" {
			return nil
		}
		a.store.Update(func(s *config.Settings) { s.StudioFolder = p })
		return folderInfo(p)
	})
	b("stDone", func(name string) {
		a.wv.Dispatch(a.flash)
		if name = strings.TrimSpace(strings.ReplaceAll(name, "\n", " ")); name != "" {
			ui.NotifyRunning("saved", name)
		}
	})
	b("stViewSave", func(t, px, x float64) {
		if j, err := json.Marshal(studioView{t, px, x}); err == nil && !a.empty {
			_ = os.WriteFile(a.viewFile(), j, 0o644)
		}
	})
	b("stKeys", func(js string) {
		if len(js) < 16<<10 && json.Valid([]byte(js)) {
			a.store.Update(func(s *config.Settings) { s.StudioKeys = js })
		}
	})
	// the ways of saving and the shortcuts as a file for a friend
	b("stShareSave", func(js string) map[string]any {
		if len(js) > 512<<10 || !json.Valid([]byte(js)) {
			return map[string]any{"error": "bad"}
		}
		home, _ := os.UserHomeDir()
		p, ok := winsys.PickSaveFile(i18n.T("احفظ إعدادات الاستوديو"), i18n.T("إعدادات الاستوديو"), "*"+shareExt, shareExt[1:], filepath.Join(home, "Desktop"), i18n.T("إعداداتي بالاستوديو"))
		if !ok {
			return nil
		}
		if err := os.WriteFile(p, []byte(js), 0o644); err != nil {
			return map[string]any{"error": err.Error()}
		}
		return map[string]any{"ok": true}
	})
	b("stShareLoad", func() map[string]any {
		p, ok := winsys.PickOpenFile(i18n.T("افتح إعدادات من صديق"), i18n.T("إعدادات الاستوديو"), "*"+shareExt)
		if !ok {
			return nil
		}
		st, err := os.Stat(p)
		if err != nil || st.Size() > 512<<10 {
			return map[string]any{"data": ""}
		}
		j, _ := os.ReadFile(p)
		return map[string]any{"data": string(j)}
	})
}
