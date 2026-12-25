//go:build windows

package ui

import (
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/montage"
	"gamebooster/internal/phone"
	"gamebooster/internal/qr"
	"gamebooster/internal/recorder"
	"gamebooster/internal/winsys"
)

// one file at a time is offered to the phone
var phoneNow struct {
	mu sync.Mutex
	s  *phone.Share
}

const phoneRule = "Smile Booster - send to phone"

// phoneStop ends the offer and takes the opening in the firewall away.
func (a *App) phoneStop() {
	phoneNow.mu.Lock()
	s := phoneNow.s
	phoneNow.s = nil
	phoneNow.mu.Unlock()
	if s != nil {
		s.Close()
		if a.admin {
			phoneRuleOff()
		}
	}
}

func phoneRuleOff() {
	_, _ = winsys.RunHidden(10*time.Second, "netsh", "advfirewall", "firewall", "delete", "rule", "name="+phoneRule)
}

func (a *App) bindPhone(b func(string, any)) {
	if a.admin {
		go phoneRuleOff() // one left from a sudden close
	}
	b("gbPhoneSend", func(file string) map[string]any {
		c, ok := a.rec.Library().Get(file)
		if !ok {
			var i montage.Item
			if i, ok = monFile(file); ok {
				c = recorder.Clip{File: i.File, Size: i.Size}
			}
		}
		if !ok {
			return map[string]any{"error": i18n.T("الملف مو موجود. يمكن انحذف أو انتقل.")}
		}
		a.phoneStop()
		ip, err := phone.LocalIP()
		if err != nil {
			return map[string]any{"error": i18n.T("الجهاز مو متصل بشبكة البيت الحين. وصّله بنفس الشبكة اللي عليها التلفون وجرّب مرة ثانية.")}
		}
		name := filepath.Base(c.File)
		s, err := phone.Offer(ip, c.File, i18n.Lang() != "en", func(int64) {
			config.Logf(i18n.T("وصل الملف للتلفون: %s"), name)
			a.emit("phone", map[string]any{"got": true})
		})
		if err != nil {
			config.Logf("%s %v", i18n.T("ما قدرنا نجهّز الملف للتلفون:"), err)
			return map[string]any{"error": i18n.T("ما قدرنا نجهّز الملف للتلفون. التفاصيل بالسجل.")}
		}
		svg, err := qr.SVG(s.URL)
		if err != nil {
			s.Close()
			return map[string]any{"error": err.Error()}
		}
		if a.admin { // only this program, this port, and only from the home network; taken away at the end
			_, _ = winsys.RunHidden(10*time.Second, "netsh", "advfirewall", "firewall", "add", "rule", "name="+phoneRule, "dir=in", "action=allow",
				"program="+winsys.ExePath(), "protocol=TCP", "localport="+strconv.Itoa(s.Port), "remoteip=localsubnet")
		}
		phoneNow.mu.Lock()
		phoneNow.s = s
		phoneNow.mu.Unlock()
		go func() {
			<-s.Done()
			phoneNow.mu.Lock()
			last := phoneNow.s == s // its time ran out (else it was stopped, or another took its place)
			if last {
				phoneNow.s = nil
			}
			phoneNow.mu.Unlock()
			if last {
				if a.admin {
					phoneRuleOff()
				}
				a.emit("phone", map[string]any{"ended": true})
			}
		}()
		return map[string]any{"ok": true, "url": s.URL, "qr": svg, "codec": c.Codec, "size": c.Size}
	})
	b("gbPhoneStop", func() { go a.phoneStop() })
}
