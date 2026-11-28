//go:build windows

package ui

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/w32"
)

const (
	wmTray        = w32.WM_APP + 10
	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetVer     = 4
	nifMessage    = 0x1
	nifIcon       = 0x2
	nifTip        = 0x4
	nifInfo       = 0x10
	niifInfo      = 0x1
	ninSelect     = w32.WM_USER + 0
	ninKeySelect  = w32.WM_USER + 1
	wmContextMenu = 0x007B
)

type notifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	TimeoutVersion  uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUIDItem        windows.GUID
	BalloonIcon     uintptr
}

// Tray is the notification-area icon.
type Tray struct {
	hwnd  uintptr
	icon  uintptr
	added bool
}

func copyUTF16(dst []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func (t *Tray) data(flags uint32) notifyIconData {
	var d notifyIconData
	d.Size = uint32(unsafe.Sizeof(d))
	d.Wnd = t.hwnd
	d.ID = 1
	d.Flags = flags
	d.CallbackMessage = wmTray
	d.Icon = t.icon
	return d
}

// NewTray adds the icon; clicks arrive at hwnd as wmTray messages.
func NewTray(hwnd, icon uintptr, tip string) *Tray {
	t := &Tray{hwnd: hwnd, icon: icon}
	t.Add(tip)
	return t
}

// Add (re)creates the icon, e.g. after Explorer restarted.
func (t *Tray) Add(tip string) {
	d := t.data(nifMessage | nifIcon | nifTip)
	copyUTF16(d.Tip[:], tip)
	r, _, _ := w32.ShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&d)))
	t.added = r != 0
	d.TimeoutVersion = 4 // NOTIFYICON_VERSION_4
	w32.ShellNotifyIconW.Call(nimSetVer, uintptr(unsafe.Pointer(&d)))
}

// SetTip changes the tooltip.
func (t *Tray) SetTip(tip string) {
	d := t.data(nifTip)
	copyUTF16(d.Tip[:], tip)
	w32.ShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d)))
}

// Notify shows a balloon / toast.
func (t *Tray) Notify(title, text string) {
	d := t.data(nifInfo)
	copyUTF16(d.Info[:], text)
	copyUTF16(d.InfoTitle[:], title)
	d.InfoFlags = niifInfo
	w32.ShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d)))
}

// Remove deletes the icon.
func (t *Tray) Remove() {
	d := t.data(0)
	w32.ShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&d)))
}

// buildMenu fills a popup menu (items with Sub become submenus).
func buildMenu(items []MenuItem) uintptr {
	m, _, _ := w32.CreatePopupMenu.Call()
	for _, it := range items {
		if len(it.Sub) > 0 {
			sub := buildMenu(it.Sub)
			w32.AppendMenuW.Call(m, 0x10, sub, w32.StrPtr(it.Text)) // MF_POPUP: destroyed with its parent
			continue
		}
		if it.ID == 0 {
			w32.AppendMenuW.Call(m, 0x800, 0, 0)
			continue
		}
		flags := uintptr(0)
		if it.Checked {
			flags |= 0x8
		}
		w32.AppendMenuW.Call(m, flags, uintptr(it.ID), w32.StrPtr(it.Text))
	}
	return m
}

// Menu shows a popup menu at the cursor and returns the chosen id (0 = none).
func Menu(owner uintptr, items []MenuItem) int {
	m := buildMenu(items)
	defer w32.DestroyMenu.Call(m)
	var pt w32.Point
	w32.GetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	w32.SetForegroundWindow.Call(owner)
	cmd, _, _ := w32.TrackPopupMenu.Call(m, 0x0100|0x0080|0x0008|0x0020, uintptr(pt.X), uintptr(pt.Y), 0, owner, 0)
	w32.PostMessageW.Call(owner, 0, 0, 0)
	return int(cmd)
}

// MenuItem is one popup-menu entry; ID 0 is a separator; Sub makes a submenu.
type MenuItem struct {
	ID      int
	Text    string
	Checked bool
	Sub     []MenuItem
}
