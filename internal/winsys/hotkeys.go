//go:build windows

package winsys

import (
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/w32"
)

const (
	ModAlt      = 0x1
	ModControl  = 0x2
	ModShift    = 0x4
	modNoRepeat = 0x4000
)

// Hotkey is one global shortcut.
type Hotkey struct {
	ID   int
	Mods uint32
	Key  uint32
}

// Hotkeys registers global shortcuts on their own thread (they work while a
// game has focus) and calls onPress(id).
type Hotkeys struct {
	threadID uint32
	Failed   []int
	req      chan rebind
}

type rebind struct {
	k    Hotkey
	done chan bool
}

const wmRebind = w32.WM_APP + 77

// Rebind changes one shortcut while the program runs. It returns false when the
// new keys are taken by another program; the old shortcut then keeps working.
func (h *Hotkeys) Rebind(k Hotkey) bool {
	if h == nil || h.threadID == 0 {
		return false
	}
	done := make(chan bool, 1)
	h.req <- rebind{k, done}
	w32.PostThreadMessageW.Call(uintptr(h.threadID), wmRebind, 0, 0)
	select {
	case ok := <-done:
		return ok
	case <-time.After(2 * time.Second):
		return false
	}
}

func StartHotkeys(keys []Hotkey, onPress func(int)) *Hotkeys {
	h := &Hotkeys{req: make(chan rebind, 8)}
	current := map[int]Hotkey{}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		h.threadID = windows.GetCurrentThreadId()
		for _, k := range keys {
			if r, _, _ := w32.RegisterHotKey.Call(0, uintptr(k.ID), uintptr(k.Mods|modNoRepeat), uintptr(k.Key)); r == 0 {
				h.Failed = append(h.Failed, k.ID)
			} else {
				current[k.ID] = k
			}
		}
		close(ready)
		var msg w32.Msg
		for {
			r, _, _ := w32.GetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			if msg.Message == w32.WM_HOTKEY {
				onPress(int(msg.WParam))
			}
			if msg.Message == wmRebind {
				for len(h.req) > 0 {
					rb := <-h.req
					old, had := current[rb.k.ID]
					w32.UnregisterHotKey.Call(0, uintptr(rb.k.ID))
					if rb.k.Key == 0 { // Unbind
						delete(current, rb.k.ID)
						rb.done <- true
						continue
					}
					r, _, _ := w32.RegisterHotKey.Call(0, uintptr(rb.k.ID), uintptr(rb.k.Mods|modNoRepeat), uintptr(rb.k.Key))
					if r != 0 {
						current[rb.k.ID] = rb.k
					} else if had { // keep the old one working
						w32.RegisterHotKey.Call(0, uintptr(old.ID), uintptr(old.Mods|modNoRepeat), uintptr(old.Key))
					}
					rb.done <- r != 0
				}
			}
		}
		for id := range current {
			w32.UnregisterHotKey.Call(0, uintptr(id))
		}
	}()
	<-ready
	return h
}

// Unbind removes one shortcut (its keys are free for other programs again).
func (h *Hotkeys) Unbind(id int) bool { return h.Rebind(Hotkey{ID: id}) }

// Stop ends the hotkey thread.
func (h *Hotkeys) Stop() {
	if h != nil && h.threadID != 0 {
		w32.PostThreadMessageW.Call(uintptr(h.threadID), w32.WM_QUIT, 0, 0)
	}
}
