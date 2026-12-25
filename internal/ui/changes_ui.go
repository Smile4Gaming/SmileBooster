//go:build windows

package ui

import (
	"errors"
	"strings"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/gameset"
	"gamebooster/internal/i18n"
	"gamebooster/internal/pctools"
)

// The list of changes: everything this program changed on the PC that can
// still be put back, read from the backups themselves.

type change struct {
	Group string `json:"group"` // game | start | net | guard
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	Show  string `json:"show"`
	When  string `json:"when,omitempty"`
}

func (a *App) changesList() []change {
	out := []change{}
	for _, it := range gameset.Check() {
		if it.Changed {
			out = append(out, change{Group: "game", Kind: "set", Key: it.ID})
		}
	}
	for _, c := range pctools.OptChanges() {
		out = append(out, change{Group: "start", Kind: c.Kind, Key: c.Name, Show: c.Show})
	}
	if n := pctools.NetBackupInfo(); n.Has {
		what := ""
		if n.DNS != "" {
			what = "dns"
		}
		if n.NIC {
			what += "nic"
		}
		out = append(out, change{Group: "net", Kind: what, Key: "net", When: strings.Replace(n.Created, "T", " ", 1)})
	}
	for _, r := range pctools.GuardLoad().Runs {
		if r.Restored || r.Backups == 0 {
			continue
		}
		var names []string
		for _, it := range r.Items {
			if it.OK {
				names = append(names, it.Title)
			}
		}
		out = append(out, change{Group: "guard", Kind: "run", Key: r.Name, Show: strings.Join(names, i18n.T("، ")), When: r.When})
	}
	return out
}

func (a *App) changeUndo(c change) (msg string, err error) {
	switch c.Group {
	case "game":
		return "", gameset.Undo(c.Key)
	case "start":
		for _, o := range pctools.OptChanges() {
			if o.Kind == c.Kind && o.Name == c.Key {
				r := pctools.OptUndo(o)
				if !r.OK || r.Done == 0 {
					return "", errors.New(r.Message)
				}
				return r.Message, nil
			}
		}
	case "net":
		r := pctools.NetAction("restore", "")
		if !r.OK {
			return "", errors.New(r.Message)
		}
		return r.Message, nil
	case "guard":
		r := pctools.GuardRestore(c.Key)
		if !r.OK {
			return "", errors.New(r.Message)
		}
		return r.Message, nil
	}
	return "", errors.New(i18n.T("ما فيه شي يحتاج رجوع."))
}

func (a *App) bindChanges(b func(string, any)) {
	send := func() { a.emit("changes", map[string]any{"list": a.changesList(), "admin": a.admin}) }
	b("gbChanges", func() { go send() })
	b("gbChangeUndo", func(c change) {
		if !a.toolBusy.CompareAndSwap(false, true) {
			a.emit("change_done", map[string]any{"busy": true})
			return
		}
		go func() {
			defer a.toolBusy.Store(false)
			at := time.Now()
			msg, err := a.changeUndo(c)
			d := map[string]any{"ok": err == nil, "group": c.Group, "key": c.Key, "show": c.Show, "msg": msg}
			if errors.Is(err, gameset.ErrAdmin) {
				d["admin"] = true
			} else if err != nil {
				d["error"] = err.Error()
			}
			name := c.Show
			if name == "" {
				name = c.Key
			}
			if err == nil {
				config.Logf(i18n.T("سجل التعديلات: رجّعنا «%s» مثل ما كان (%.0f ثانية)"), name, time.Since(at).Seconds())
			} else {
				config.Logf(i18n.T("سجل التعديلات: ما رجع «%s»: %v"), name, err)
			}
			a.emit("change_done", d)
			send()
		}()
	})
}
