// Shared (platform-independent) helpers for the in-app network fixes.
package pctools

import (
	"bytes"
	"encoding/json"
	"gamebooster/internal/i18n"
	"strings"
)

// NetBackup describes the original settings saved before the first change.
type NetBackup struct {
	Has     bool   `json:"has"`
	Created string `json:"created"`
	DNS     string `json:"dns"` // what DNS goes back to, "" when DNS was not changed
	NIC     bool   `json:"nic"` // card power settings were changed
}

// dnsProviders are the only servers the app will set (the UI offers these).
var dnsProviders = map[string]struct{ name, second string }{
	"1.1.1.1":        {"Cloudflare", "1.0.0.1"},
	"8.8.8.8":        {"Google", "8.8.4.4"},
	"9.9.9.9":        {"Quad9", "149.112.112.112"},
	"208.67.222.222": {"OpenDNS", "208.67.220.220"},
}

// netActionArgs validates an action from the UI and builds the script arguments.
func netActionArgs(action, server string) ([]string, bool) {
	switch action {
	case "setdns":
		p, ok := dnsProviders[server]
		if !ok {
			return nil, false
		}
		return []string{"-Action", "setdns", "-Server", server, "-Server2", p.second}, true
	case "autodns", "flush", "resettcp", "nicoff", "restore":
		return []string{"-Action", action}, true
	}
	return nil, false
}

// netActionMessage is the one-line result shown to the user.
func netActionMessage(action, server, log string, ok bool) string {
	if !ok {
		reason := ""
		if i := strings.Index(log, "RESULT: FAIL:"); i >= 0 {
			reason = strings.TrimSpace(strings.SplitN(log[i+len("RESULT: FAIL:"):], "\n", 2)[0])
		}
		switch {
		case log == "":
			return i18n.T("ما اشتغلت الأداة. جرّب مرة ثانية.")
		case strings.Contains(reason, "No internet adapter"):
			return i18n.T("ما لقينا كرت شبكة متصل بالإنترنت، وما تغيّر شي.")
		}
		return i18n.T("ما تم التعديل، وما تغيّر شي. التفاصيل تحت.")
	}
	switch action {
	case "setdns":
		return i18n.T("تم تحويل الـ DNS إلى ") + ltr("%s (%s)", dnsProviders[server].name, server) + " ✓"
	case "autodns":
		return i18n.T("رجع الـ DNS تلقائي من الراوتر ✓")
	case "flush":
		return i18n.T("تم تفريغ كاش الـ DNS ✓")
	case "resettcp":
		return i18n.T("تمت إعادة ضبط الشبكة ✓ أعد تشغيل الجهاز عشان تتفعّل.")
	case "nicoff":
		if strings.Contains(log, "already off") {
			return i18n.T("توفير الطاقة مطفي من قبل، ما يحتاج شي ✓")
		}
		return i18n.T("تم إطفاء توفير الطاقة عن كرت الشبكة ✓")
	case "restore":
		if strings.Contains(log, "Nothing to restore") {
			return i18n.T("ما فيه شي يحتاج رجوع، البرنامج ما غيّر شي بالشبكة.")
		}
		return i18n.T("رجعت كل إعدادات الشبكة مثل ما كانت قبل ✓")
	}
	return i18n.T("تم ✓")
}

// parseNetBackup reads net-backup.json (written by Net-Action.ps1).
func parseNetBackup(b []byte) NetBackup {
	var raw struct {
		Created string `json:"created"`
		DNS     *struct {
			DHCP    bool     `json:"dhcp"`
			Servers []string `json:"servers"`
		} `json:"dns"`
		NIC *struct {
			Name string `json:"name"`
		} `json:"nic"`
	}
	if json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &raw) != nil {
		return NetBackup{}
	}
	nb := NetBackup{Created: raw.Created, NIC: raw.NIC != nil}
	if raw.DNS != nil {
		if raw.DNS.DHCP {
			nb.DNS = i18n.T("تلقائي من الراوتر")
		} else {
			nb.DNS = strings.Join(raw.DNS.Servers, i18n.T("، "))
		}
	}
	nb.Has = nb.DNS != "" || nb.NIC
	return nb
}
