// Network analysis: turn the raw Network-Report.txt (written by Network-Check.ps1)
// into a plain summary, a list of findings, and the fixes to offer.
// Platform-independent so it is unit-tested.
package pctools

import (
	"fmt"
	"gamebooster/internal/i18n"
	"regexp"
	"strconv"
	"strings"
)

// NetFinding is one thing the analysis noticed, with an optional in-app fix.
type NetFinding struct {
	Level  string `json:"level"`  // good | warn | bad | info
	Title  string `json:"title"`  // short headline
	Detail string `json:"detail"` // one or two lines of explanation
	Fix    string `json:"fix"`    // action id to offer ("setdns" | "nicoff" | "flush" | "resettcp"), or ""
}

// NetAnalysis is the interpreted result shown above the raw report.
type NetAnalysis struct {
	Summary        string       `json:"summary"`
	Level          string       `json:"level"` // overall: good | warn | bad
	Findings       []NetFinding `json:"findings"`
	FastestDNS     string       `json:"fastestDns"`     // ip of the fastest public DNS, when worth switching
	FastestDNSName string       `json:"fastestDnsName"` // e.g. "Cloudflare"
	PowerSaving    bool         `json:"powerSaving"`    // a power-saving option is still on on the card
}

// NetworkResult is the full outcome of a network action.
type NetworkResult struct {
	Text     string      `json:"text"`    // raw report / script log
	OK       bool        `json:"ok"`      // finished successfully
	Message  string      `json:"message"` // one line for the user
	Reboot   bool        `json:"reboot"`  // a restart is needed to finish
	Analysis NetAnalysis `json:"analysis"`
	Backup   NetBackup   `json:"backup"` // what "restore" would put back
	When     string      `json:"when"`   // when the shown report was made
}

const num = `([0-9]+(?:[.,\x{066B}][0-9]+)?)` // PowerShell N1 output, any culture's decimal mark

var (
	reGateway = regexp.MustCompile(`Gateway \(router\):[ \t]*([0-9]+\.[0-9]+\.[0-9]+\.[0-9]+)`)
	rePing    = regexp.MustCompile(`(?m)^(\S+)\s+sent=(\d+)\s+lost=(\d+)\s*\(` + num + `%\)\s+min=\d+\s+avg=` + num + `\s+p95=\d+\s+max=\d+\s+jitter=` + num)
	reAllLost = regexp.MustCompile(`(?m)^(\S+): ALL LOST`)
	reDNS     = regexp.MustCompile(`(?m)^(\S.*?)\s+median=(\d+) ms`)
	reDNSFail = regexp.MustCompile(`(?m)^(\S.*?)\s+ALL FAILED`)
	reRegion  = regexp.MustCompile(`(?m)^(\S.*?)\s+min=(\d+)\s+median=(\d+)\s+max=(\d+) ms\s+ok=(\d+)/10`)
	reIP      = regexp.MustCompile(`([0-9]+\.[0-9]+\.[0-9]+\.[0-9]+)`)
)

// nicPowerKeywords are the card options the power-saving fix turns off
// (same list as Net-Action.ps1).
var nicPowerKeywords = []string{"*EEE", "AdvancedEEE", "EnableGreenEthernet", "PowerSavingMode",
	"*SelectiveSuspend", "ULPMode", "ReduceSpeedOnPowerDown"}

var reAllowOff = regexp.MustCompile(`(?m)^AllowComputerToTurnOffDevice\s*:\s*(\w+)`)

// ltr isolates a left-to-right fragment ("0.4 ms", "Cloudflare (1.1.1.1)") so it
// keeps its order inside an Arabic sentence.
func ltr(format string, a ...any) string { return "\u2066" + fmt.Sprintf(format, a...) + "\u2069" }

func pf(s string) float64 {
	s = strings.NewReplacer(",", ".", "٫", ".").Replace(s)
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// section returns the body of the report section whose header contains title,
// up to the next "====...==== NAME ====...====" header.
func section(report, title string) string {
	i := strings.Index(report, "==================== "+title)
	if i < 0 {
		return ""
	}
	body := report[i:]
	if nl := strings.IndexByte(body, '\n'); nl >= 0 {
		body = body[nl+1:]
	} else {
		return ""
	}
	if j := strings.Index(body, "\n===================="); j >= 0 {
		body = body[:j]
	}
	return body
}

type pingStat struct {
	target            string
	loss, avg, jitter float64
	allLost           bool
}

type dnsStat struct {
	label  string
	ip     string
	median int
	failed bool
}

// analyzeNetwork reads the report text and builds the summary + findings.
func analyzeNetwork(report string) NetAnalysis {
	report = strings.ReplaceAll(report, "\r\n", "\n")
	var a NetAnalysis
	gw := ""
	if m := reGateway.FindStringSubmatch(report); m != nil {
		gw = m[1]
	}

	// --- ping ---
	pingSec := section(report, "PING TEST")
	var router *pingStat
	var inet []pingStat
	addPing := func(ps pingStat) {
		if gw != "" && ps.target == gw {
			r := ps
			router = &r
		} else if reIP.MatchString(ps.target) {
			inet = append(inet, ps)
		}
	}
	for _, m := range rePing.FindAllStringSubmatch(pingSec, -1) {
		addPing(pingStat{target: m[1], loss: pf(m[4]), avg: pf(m[5]), jitter: pf(m[6])})
	}
	for _, m := range reAllLost.FindAllStringSubmatch(pingSec, -1) {
		addPing(pingStat{target: m[1], loss: 100, allLost: true})
	}

	// --- dns ---
	dnsSec := section(report, "DNS SPEED")
	var dns []dnsStat
	for _, m := range reDNS.FindAllStringSubmatch(dnsSec, -1) {
		med, _ := strconv.Atoi(m[2])
		label := strings.TrimSpace(m[1])
		dns = append(dns, dnsStat{label: label, ip: reIP.FindString(label), median: med})
	}
	for _, m := range reDNSFail.FindAllStringSubmatch(dnsSec, -1) {
		label := strings.TrimSpace(m[1])
		dns = append(dns, dnsStat{label: label, ip: reIP.FindString(label), failed: true})
	}

	// --- card power saving (from the advanced-settings table) ---
	advSec := section(report, "NIC ADVANCED SETTINGS")
	powerOn, powerSeen := false, false
	for _, line := range strings.Split(advSec, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		for _, k := range nicPowerKeywords {
			for i, w := range f {
				if w == k && i+1 < len(f) { // ... RegistryKeyword RegistryValue
					powerSeen = true
					if v := f[i+1]; v != "0" {
						powerOn = true
					}
				}
			}
		}
	}
	if m := reAllowOff.FindStringSubmatch(section(report, "NIC POWER MANAGEMENT")); m != nil {
		powerSeen = true
		if m[1] == "Enabled" {
			powerOn = true
		}
	}
	a.PowerSaving = powerOn

	bad, warn := 0, 0
	add := func(level, title, detail, fix string) {
		a.Findings = append(a.Findings, NetFinding{Level: level, Title: title, Detail: detail, Fix: fix})
		switch level {
		case "bad":
			bad++
		case "warn":
			warn++
		}
	}

	// router / local link
	if router != nil {
		switch {
		case router.allLost:
			add("bad", i18n.T("الراوتر ما يرد"), i18n.T("ولا رد من الراوتر طول الفحص. تأكد إن كيبل الشبكة مركّب زين، وجرّب تطفي الراوتر وتشغّله."), "")
		case router.loss > 1:
			add("bad", i18n.T("فقدان حزم بينك وبين الراوتر"),
				i18n.T("فقدان ")+ltr("%.1f%%", router.loss)+i18n.T(" بين الجهاز والراوتر. السبب غالباً كيبل الشبكة أو منفذ الراوتر. جرّب كيبل ثاني أو منفذ ثاني بالراوتر."), "")
		case router.avg > 5 || router.jitter > 5:
			add("warn", i18n.T("استجابة الراوتر فيها تذبذب"),
				i18n.T("متوسط ")+ltr("%.1f ms", router.avg)+i18n.T(" وتذبذب ")+ltr("%.1f ms", router.jitter)+i18n.T(" للراوتر (الطبيعي أقل من ")+ltr("2 ms")+i18n.T(" على الكيبل). السبب غالباً الكيبل أو توفير الطاقة بالكرت."), "")
		default:
			add("good", i18n.T("الاتصال بالراوتر ممتاز"), i18n.T("البنج للراوتر ")+ltr("%.1f ms", router.avg)+i18n.T(" بدون فقدان حزم."), "")
		}
	} else if gw == "" {
		add("bad", i18n.T("ما فيه اتصال بالراوتر"), i18n.T("الجهاز ما لقى راوتر (Gateway). تأكد إن كيبل الشبكة مركّب أو إن الواي فاي متصل."), "")
	}

	// internet
	var worstLoss, worstJitter, worstAvg float64
	allDown := len(inet) > 0
	for _, p := range inet {
		worstLoss = max(worstLoss, p.loss)
		worstJitter = max(worstJitter, p.jitter)
		worstAvg = max(worstAvg, p.avg)
		if !p.allLost {
			allDown = false
		}
	}
	routerOK := router != nil && !router.allLost && router.loss <= 1
	if len(inet) > 0 {
		switch {
		case allDown:
			add("bad", i18n.T("ما فيه إنترنت"), i18n.T("الإنترنت ما يرد طول الفحص. لو الراوتر شغّال، المشكلة من مزوّد الخدمة."), "")
		case worstLoss > 2:
			who := i18n.T("غالباً من مزوّد الإنترنت.")
			if !routerOK {
				who = i18n.T("ويبدأ من داخل البيت (الراوتر أو الكيبل)، صلّح هذي أول.")
			}
			add("bad", i18n.T("فقدان حزم للإنترنت"),
				i18n.T("فقدان يوصل ")+ltr("%.1f%%", worstLoss)+i18n.T("، ")+who+i18n.T(" لو استمر وكلّمت مزوّد الخدمة، قول لهم الرقم هذا."), "")
		case worstJitter > 10:
			where := i18n.T("الراوتر ثابت، فالتذبذب جاي من برّا البيت أو من استخدام ثاني للنت بنفس الوقت (تحميل أو بث). جرّب الفحص وقت ما أحد يستخدم النت، ولو استمر فهو من مزوّد الخدمة.")
			if !routerOK || (router != nil && router.jitter > 5) {
				where = i18n.T("والتذبذب يبدأ من داخل البيت (بين الجهاز والراوتر)، فالكيبل أو إعدادات الكرت هي السبب الأقرب.")
			}
			if powerOn {
				where += i18n.T(" إطفاء توفير الطاقة بالكرت (تحت) يساعد.")
			}
			add("warn", i18n.T("تذبذب بالبنج (jitter) عالي"),
				i18n.T("التذبذب يوصل ")+ltr("%.1f ms", worstJitter)+i18n.T("، وهذا يسبب لاق متقطّع بالألعاب حتى لو البنج نفسه زين. ")+where, "")
		default:
			add("good", i18n.T("البنج للإنترنت ثابت"), i18n.T("أعلى تذبذب ")+ltr("%.1f ms", worstJitter)+i18n.T(" وفقدان ")+ltr("%.1f%%", worstLoss)+i18n.T(". ممتاز للألعاب."), "")
		}
		if !allDown && worstAvg > 80 {
			add("info", i18n.T("البنج الأساسي مرتفع"),
				i18n.T("متوسط ")+ltr("%.0f ms", worstAvg)+i18n.T(" للإنترنت. هذا من بُعد المسافة أو مزوّد الخدمة، مب من جهازك، وما يحتاج تعديل بالجهاز."), "")
		}
	}

	// card power saving
	if powerOn {
		add("warn", i18n.T("توفير الطاقة شغّال بكرت الشبكة"),
			i18n.T("الكرت يحاول يوفّر كهرباء، وهذا ممكن يسبب تأخير بسيط أو انقطاع لحظي. إطفاؤه آمن وله رجوع."), "nicoff")
	} else if powerSeen {
		add("good", i18n.T("توفير الطاقة بالكرت مطفي"), i18n.T("إعدادات كرت الشبكة مضبوطة للألعاب."), "")
	}

	// dns
	var cur, fastest *dnsStat
	for i := range dns {
		d := &dns[i]
		if strings.HasPrefix(d.label, "Current") {
			if cur == nil {
				cur = d // the first current server is the one Windows asks first
			}
			continue
		}
		if !d.failed && d.ip != "" && (fastest == nil || d.median < fastest.median) {
			fastest = d
		}
	}
	switch {
	case cur != nil && cur.failed && fastest != nil:
		a.FastestDNS, a.FastestDNSName = fastest.ip, dnsName(fastest.label)
		add("bad", i18n.T("الـ DNS الحالي ما يرد"),
			i18n.T("كل محاولات الـ DNS الحالي فشلت، وهذا يخلّي المواقع ما تفتح. التحويل لـ ")+ltr("%s (%s)", a.FastestDNSName, fastest.ip)+i18n.T(" يحلّها."), "setdns")
	case cur != nil && fastest != nil && cur.median > fastest.median+3 && float64(cur.median) > float64(fastest.median)*1.3:
		a.FastestDNS, a.FastestDNSName = fastest.ip, dnsName(fastest.label)
		add("warn", i18n.T("الـ DNS الحالي أبطأ من المتاح"),
			i18n.T("الحالي ")+ltr("%d ms", cur.median)+i18n.T("، و")+ltr("%s (%s)", a.FastestDNSName, fastest.ip)+" "+ltr("%d ms", fastest.median)+
				i18n.T(". التحويل يسرّع فتح المواقع والتحميل شوي (ما يغيّر البنج داخل اللعبة)."), "setdns")
	case cur != nil && !cur.failed:
		add("good", i18n.T("الـ DNS الحالي سريع"), i18n.T("زمن الاستجابة ")+ltr("%d ms", cur.median)+i18n.T("، وما يحتاج تغيير."), "")
	}

	// game-server regions (informational)
	var regs []string
	for _, m := range reRegion.FindAllStringSubmatch(section(report, "TCP CONNECT TIME"), -1) {
		name := strings.TrimSpace(m[1])
		if p := strings.Index(name, " ("); p > 0 {
			name = name[:p]
		}
		regs = append(regs, regionAR(name)+" "+ltr("%s ms", m[3]))
	}
	if len(regs) > 0 {
		add("info", i18n.T("البنج لسيرفرات الألعاب القريبة"),
			strings.Join(regs, " · ")+i18n.T(". اختار باللعبة السيرفر اللي رقمه أقل."), "")
	}

	switch {
	case bad > 0:
		a.Level, a.Summary = "bad", i18n.T("فيه مشكلة واضحة بالشبكة. شوف التفاصيل تحت وطبّق الحل المقترح.")
	case warn > 0:
		a.Level, a.Summary = "warn", i18n.T("شبكتك شغّالة، بس فيه تحسينات تنفع للألعاب. تقدر تطبّقها بضغطة تحت.")
	default:
		a.Level, a.Summary = "good", i18n.T("شبكتك ممتازة ✓ ما فيه مشاكل، والبنج ثابت.")
	}
	return a
}

func regionAR(name string) string {
	switch name {
	case "Bahrain":
		return i18n.T("البحرين")
	case "UAE":
		return i18n.T("الإمارات")
	case "Frankfurt":
		return i18n.T("فرانكفورت")
	}
	return name
}

func dnsName(label string) string {
	for _, n := range []string{"Cloudflare", "Google", "Quad9", "OpenDNS"} {
		if strings.Contains(label, n) {
			return n
		}
	}
	if f := strings.Fields(label); len(f) > 0 {
		return f[0]
	}
	return label
}
