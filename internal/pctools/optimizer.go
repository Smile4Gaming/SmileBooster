// PC Optimizer: read the scan (report.json from scan.ps1), suggest what to turn
// off at startup, and read the performance check (perf-report.json).
// Platform-independent so it is unit-tested.
package pctools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"gamebooster/internal/i18n"
	"regexp"
	"sort"
	"strings"
)

// OptItem is one thing that starts with Windows and could be turned off.
type OptItem struct {
	Key      string  `json:"key"`    // unique id sent back when applying
	Kind     string  `json:"kind"`   // service | task | store | startup
	Name     string  `json:"name"`   // what to show
	Detail   string  `json:"detail"` // company / description / path
	RAMMB    float64 `json:"ramMb"`
	Level    string  `json:"level"`  // recommended | optional | keep
	Reason   string  `json:"reason"` // why, in one line
	Selected bool    `json:"selected"`

	// identifiers for apply-selected.ps1
	Service  string `json:"-"`
	TaskPath string `json:"-"`
	TaskName string `json:"-"`
	Package  string `json:"-"`
	TaskID   string `json:"-"`
	Source   string `json:"-"`
	Entry    string `json:"-"`
}

// OptScan is the interpreted optimizer scan.
type OptScan struct {
	OK        bool      `json:"ok"`
	Message   string    `json:"message"`
	When      string    `json:"when"`
	RAMTotal  float64   `json:"ramTotal"`
	RAMFree   float64   `json:"ramFree"`
	Processes int       `json:"processes"`
	Items     []OptItem `json:"items"`
}

// list decodes a JSON value that PowerShell may have written as one object or an array.
func list(raw json.RawMessage) []json.RawMessage {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '[' {
		var out []json.RawMessage
		_ = json.Unmarshal(raw, &out)
		return out
	}
	return []json.RawMessage{raw}
}

func trimBOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}) }

// protectedRx are programs that are never offered: voice/stream tools, the audio
// interface, motherboard/graphics/audio drivers, anti-cheat and game launchers'
// services, and Smile Booster itself.
var protectedRx = regexp.MustCompile(`(?i)discord|\bobs|obs64|goxlr|tc-helicon|elgato|stream ?deck|\bmsi\b|msi[_ ]|mystic|lightkeeper|nvidia|nvcontainer|nvdisplay|\bamd\b|amd[ _]|radeon|realtek|rtkaud|battleye|beservice|easyanticheat|vanguard|\bvgc\b|faceit|steam|battlestate|bsglauncher|smile ?booster|pawnio|defender|securityhealth|wscsvc|audiosrv|audioendpoint|logitech|lghub|razer|corsair|icue|wooting`)

// launchers whose autostart may be turned off even though their services are protected
var launcherRx = regexp.MustCompile(`(?i)^steam$|steam\.exe|epicgameslauncher|battle\.net`)

type known struct{ level, reason string }

var knownServices = map[string]known{
	"jhi_service":                        {"recommended", "خدمة Intel للإدارة عن بعد. ما تحتاجها بجهاز ألعاب."},
	"wmiregistrationservice":             {"recommended", "خدمة Intel للإدارة عن بعد. ما تحتاجها بجهاز ألعاب."},
	"intel(r) proset monitoring service": {"recommended", "تراقب كرت شبكة Intel، وما يحتاج تشتغل طول الوقت."},
	"adobeupdateservice":                 {"recommended", "تحديث Adobe التلقائي، يشتغل بالخلفية طول الوقت."},
	"adobearmservice":                    {"recommended", "تحديث Adobe التلقائي، يشتغل بالخلفية طول الوقت."},
	"garenaplatform":                     {"recommended", "خدمة Garena. تشتغل بروحها لما تفتح البرنامج."},
	"exitlagpmservice":                   {"recommended", "خدمة ExitLag. تشتغل بروحها لما تفتح البرنامج."},
	"museauthservice":                    {"recommended", "خدمة Muse Hub، ما تحتاجها طول الوقت."},
	"letsviewservice":                    {"recommended", "خدمة LetsView (عرض الجوال على الكمبيوتر)."},
	"mapsbroker":                         {"recommended", "خرائط الويندوز، ما أحد يستخدمها بجهاز ألعاب."},
	"retaildemo":                         {"recommended", "وضع العرض بمحلات الكمبيوتر، ما له فايدة."},
	"remoteregistry":                     {"recommended", "تسمح بتعديل الجهاز عن بعد. الأفضل تكون مطفية."},
	"fax":                                {"recommended", "خدمة الفاكس."},
	"diagtrack":                          {"optional", "ترسل بيانات استخدام لمايكروسوفت. إيقافها آمن."},
	"wersvc":                             {"optional", "ترسل تقارير الأعطال لمايكروسوفت."},
	"lfsvc":                              {"optional", "خدمة الموقع الجغرافي."},
	"phonesvc":                           {"optional", "خدمة ربط الجوال بالكمبيوتر."},
	"sysmain":                            {"optional", "تسرّع فتح البرامج. على قرص NVMe الفرق قليل، والأفضل تخليها."},
	"wsearch":                            {"optional", "فهرسة البحث. لو توقفها، البحث بقائمة ابدأ يصير أبطأ."},
	"xblauthmanager":                     {"optional", "تحتاجها لألعاب Xbox و Game Pass."},
	"xblgamesave":                        {"optional", "تحتاجها لحفظ ألعاب Xbox و Game Pass."},
	"xboxnetapisvc":                      {"optional", "تحتاجها لألعاب Xbox و Game Pass."},
	"xboxgipsvc":                         {"optional", "تحتاجها لو تستخدم يد Xbox."},
}

// services never offered (security updates)
var hiddenServices = regexp.MustCompile(`(?i)^(edgeupdate|edgeupdatem|microsoftedgeelevationservice|wuauserv|bits|cryptsvc|mpssvc|windefend)$`)

// previouslyApproved are the items the user approved in the first optimization
// (PC Optimizer, Nov 2026): they come pre-ticked.
var previouslyApproved = struct {
	services []string
	tasks    []*regexp.Regexp
	store    []string
}{
	services: []string{"jhi_service", "wmiregistrationservice", "intel(r) proset monitoring service", "spooler",
		"adobeupdateservice", "garenaplatform", "exitlagpmservice", "museauthservice", "letsviewservice"},
	tasks: []*regexp.Regexp{
		regexp.MustCompile(`(?i)^\\Mozilla\\.*\|Firefox Background Update`),
		regexp.MustCompile(`(?i)^\\Mozilla\\.*\|Firefox Default Browser Agent`),
		regexp.MustCompile(`(?i)^\\Ubisoft\\\|Ubisoft Connect Background Update$`),
		regexp.MustCompile(`(?i)^\\\|Overwolf Updater Task$`),
		regexp.MustCompile(`(?i)^\\GoogleUserPEH\\\|RunPlatformExperienceHelper_`),
		regexp.MustCompile(`(?i)\|SoftLandingCreativeManagementTask$`),
		regexp.MustCompile(`(?i)^\\\|ModifyLinkUpdate$`),
		regexp.MustCompile(`(?i)^\\\|gxx speed launcher$`),
	},
	store: []string{"microsoftstartfeedprovider"},
}

var knownStartup = []struct {
	rx     *regexp.Regexp
	level  string
	reason string
}{
	{regexp.MustCompile(`(?i)MicrosoftEdgeAutoLaunch`), "recommended", "يفتح Edge بالخلفية مع الويندوز حتى لو ما تستخدمه."},
	{regexp.MustCompile(`(?i)teams`), "recommended", "Teams يشتغل مع الويندوز وياكل رام."},
	{regexp.MustCompile(`(?i)^steam$`), "optional", "تقدر تفتح Steam بنفسك وقت تبي تلعب."},
	{regexp.MustCompile(`(?i)epicgameslauncher`), "optional", "تقدر تفتح Epic بنفسك وقت تبي تلعب."},
	{regexp.MustCompile(`(?i)spotify`), "optional", "يفتح Spotify مع الويندوز."},
	{regexp.MustCompile(`(?i)onedrive`), "optional", "مزامنة OneDrive. أوقفه إذا ما تستخدمه."},
	{regexp.MustCompile(`(?i)overwolf`), "optional", "Overwolf ياكل رام ومعالج بالخلفية."},
}

func r1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

// AnalyzeOptimizer builds the suggestion list from the scan.
func AnalyzeOptimizer(report []byte) OptScan {
	var raw struct {
		System struct {
			ScanTime     string          `json:"ScanTime"`
			TotalRAM_GB  float64         `json:"TotalRAM_GB"`
			FreeRAM_GB   float64         `json:"FreeRAM_GB"`
			ProcessCount int             `json:"ProcessCount"`
			Printers     json.RawMessage `json:"Printers"`
		} `json:"System"`
		Processes    json.RawMessage `json:"Processes"`
		Startup      json.RawMessage `json:"Startup"`
		StoreStartup json.RawMessage `json:"StoreStartup"`
		Tasks        json.RawMessage `json:"Tasks"`
		Services     json.RawMessage `json:"Services"`
	}
	if err := json.Unmarshal(trimBOM(report), &raw); err != nil {
		return OptScan{Message: i18n.T("ما قدرنا نقرا نتيجة الفحص.")}
	}
	out := OptScan{OK: true, When: strings.Replace(raw.System.ScanTime, "T", " ", 1),
		RAMTotal: raw.System.TotalRAM_GB, RAMFree: raw.System.FreeRAM_GB, Processes: raw.System.ProcessCount}
	if len(out.When) > 16 {
		out.When = out.When[:16]
	}

	// RAM used by each program path (startup entries show it)
	ramByPath := map[string]float64{}
	for _, p := range list(raw.Processes) {
		var pr struct {
			Path  string  `json:"Path"`
			RAMMB float64 `json:"RAM_MB"`
		}
		if json.Unmarshal(p, &pr) == nil && pr.Path != "" {
			ramByPath[strings.ToLower(pr.Path)] += pr.RAMMB
		}
	}
	realPrinter := false
	for _, p := range list(raw.System.Printers) {
		var n string
		_ = json.Unmarshal(p, &n)
		if n != "" && !regexp.MustCompile(`(?i)pdf|xps|onenote|fax|anydesk|send to`).MatchString(n) {
			realPrinter = true
		}
	}

	add := func(it OptItem) { out.Items = append(out.Items, it) }

	// services
	for _, s := range list(raw.Services) {
		var sv struct {
			Name, DisplayName, State, StartMode, Exe, Company, Description string
			RAMMB                                                          *float64 `json:"RAM_MB"`
			IsMicrosoft                                                    bool
		}
		if json.Unmarshal(s, &sv) != nil || sv.Name == "" || hiddenServices.MatchString(sv.Name) {
			continue
		}
		if !strings.EqualFold(sv.StartMode, "Auto") { // only things that start with Windows
			continue
		}
		it := OptItem{Key: "svc:" + sv.Name, Kind: "service", Name: firstNonEmpty(sv.DisplayName, sv.Name),
			Detail: firstNonEmpty(sv.Company, sv.Description), Service: sv.Name}
		if sv.RAMMB != nil {
			it.RAMMB = r1(*sv.RAMMB)
		}
		low := strings.ToLower(sv.Name)
		k, isKnown := knownServices[low]
		if sv.IsMicrosoft && !isKnown && low != "spooler" {
			continue // Windows' own services are left alone unless listed above
		}
		switch {
		case protectedRx.MatchString(sv.Name + " " + sv.DisplayName + " " + sv.Exe):
			it.Level, it.Reason = "keep", i18n.T("محمي: يحتاجه ")+firstNonEmpty(sv.Company, i18n.T("برنامج مهم"))+"."
		case low == "spooler":
			if realPrinter {
				it.Level, it.Reason = "keep", i18n.T("عندك طابعة، فتحتاج هالخدمة.")
			} else {
				it.Level, it.Reason = "recommended", i18n.T("خدمة الطابعة. ما تحتاجها لأن ما عندك طابعة.")
			}
		case isKnown:
			it.Level, it.Reason = k.level, i18n.T(k.reason)
		default:
			it.Level = "optional"
			it.Reason = i18n.T("خدمة من ") + firstNonEmpty(sv.Company, i18n.T("برنامج مثبت")) + i18n.T(" تشتغل مع الويندوز. أوقفها إذا ما تستخدم برنامجها.")
		}
		if it.Level != "keep" && contains(previouslyApproved.services, low) {
			it.Level = "recommended"
			it.Reason += i18n.T(" (وافقت عليها بالتحسين اللي قبل)")
		}
		add(it)
	}

	// scheduled tasks
	for _, t := range list(raw.Tasks) {
		var tk struct{ TaskName, TaskPath, State, Execute, Author, Company, Description string }
		if json.Unmarshal(t, &tk) != nil || tk.TaskName == "" || strings.EqualFold(tk.State, "Disabled") {
			continue
		}
		id := tk.TaskPath + "|" + tk.TaskName
		it := OptItem{Key: "task:" + id, Kind: "task", Name: tk.TaskName, Detail: firstNonEmpty(tk.Company, tk.Author, tk.Execute),
			TaskPath: tk.TaskPath, TaskName: tk.TaskName}
		approved := false
		for _, rx := range previouslyApproved.tasks {
			if rx.MatchString(id) {
				approved = true
			}
		}
		switch {
		case protectedRx.MatchString(id + " " + tk.Execute + " " + tk.Author):
			it.Level, it.Reason = "keep", i18n.T("محمي: تحتاجه ")+firstNonEmpty(tk.Company, tk.Author, i18n.T("برامج مهمة"))+"."
		case regexp.MustCompile(`(?i)MicrosoftEdgeUpdate|GoogleUpdate|GoogleUpdater`).MatchString(tk.TaskName):
			continue // browser security updates stay on
		case approved:
			it.Level, it.Reason = "recommended", i18n.T("تحديث أو أداة تشتغل بالخلفية (وافقت عليها بالتحسين اللي قبل).")
		case regexp.MustCompile(`(?i)updat`).MatchString(tk.TaskName):
			it.Level, it.Reason = "optional", i18n.T("تحديث تلقائي يشتغل بالخلفية. البرنامج يقدر يتحدث لما تفتحه.")
		default:
			it.Level, it.Reason = "optional", i18n.T("مهمة مجدولة من ")+firstNonEmpty(tk.Company, tk.Author, i18n.T("برنامج مثبت"))+"."
		}
		add(it)
	}

	// Store apps that start with Windows
	for _, s := range list(raw.StoreStartup) {
		var st struct{ Package, TaskId, State string }
		if json.Unmarshal(s, &st) != nil || st.State != "Enabled" { // "EnabledByPolicy" can't be changed
			continue
		}
		app := st.Package
		if i := strings.Index(app, "_"); i > 0 {
			app = app[:i]
		}
		it := OptItem{Key: "store:" + st.Package + "|" + st.TaskId, Kind: "store", Name: app, Detail: st.TaskId,
			Package: st.Package, TaskID: st.TaskId, Level: "optional", Reason: i18n.T("برنامج من المتجر يشتغل مع الويندوز.")}
		if contains(previouslyApproved.store, strings.ToLower(st.TaskId)) {
			it.Level, it.Reason = "recommended", i18n.T("أخبار وطقس Microsoft Start بالخلفية (وافقت عليها بالتحسين اللي قبل).")
		}
		if protectedRx.MatchString(st.Package) {
			it.Level, it.Reason = "keep", i18n.T("محمي.")
		}
		add(it)
	}

	// Run keys and Startup folders
	for _, s := range list(raw.Startup) {
		var st struct{ Source, Name, Command, Exe, State, Company, Product, Description string }
		if json.Unmarshal(s, &st) != nil || st.Name == "" || !strings.EqualFold(st.State, "Enabled") {
			continue
		}
		it := OptItem{Key: "run:" + st.Source + "|" + st.Name, Kind: "startup",
			Name:   firstNonEmpty(st.Product, strings.TrimSuffix(st.Name, ".lnk")),
			Detail: firstNonEmpty(st.Company, st.Description, st.Exe), RAMMB: r1(ramByPath[strings.ToLower(st.Exe)]),
			Source: st.Source, Entry: st.Name, Level: "optional", Reason: i18n.T("يشتغل مع الويندوز. أوقفه إذا ما تحتاجه يفتح تلقائي.")}
		hay := st.Name + " " + st.Exe + " " + st.Company + " " + st.Product
		if protectedRx.MatchString(hay) && !launcherRx.MatchString(st.Name+" "+st.Exe) {
			it.Level, it.Reason = "keep", i18n.T("محمي: لازم يشتغل مع الويندوز (")+firstNonEmpty(st.Product, st.Company, st.Name)+")."
		} else {
			for _, k := range knownStartup {
				if k.rx.MatchString(st.Name) || k.rx.MatchString(st.Exe) {
					it.Level, it.Reason = k.level, i18n.T(k.reason)
					break
				}
			}
		}
		add(it)
	}

	order := map[string]int{"recommended": 0, "optional": 1, "keep": 2}
	kindOrder := map[string]int{"startup": 0, "store": 1, "service": 2, "task": 3}
	sort.SliceStable(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if order[a.Level] != order[b.Level] {
			return order[a.Level] < order[b.Level]
		}
		if kindOrder[a.Kind] != kindOrder[b.Kind] {
			return kindOrder[a.Kind] < kindOrder[b.Kind]
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	for i := range out.Items {
		out.Items[i].Selected = out.Items[i].Level == "recommended"
	}
	return out
}

// applyItem is one entry of the list apply-selected.ps1 reads.
type applyItem struct {
	Kind     string `json:"Kind"`
	Name     string `json:"Name"`
	TaskPath string `json:"TaskPath,omitempty"`
	TaskName string `json:"TaskName,omitempty"`
	Package  string `json:"Package,omitempty"`
	TaskId   string `json:"TaskId,omitempty"`
	Source   string `json:"Source,omitempty"`
	Entry    string `json:"Entry,omitempty"`
}

// optApplyList turns the keys the user ticked into the script's item list.
// Only keys from the scan are accepted, and protected items are never sent.
func optApplyList(scan OptScan, keys []string) []applyItem {
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	var out []applyItem
	for _, it := range scan.Items {
		if !want[it.Key] || it.Level == "keep" {
			continue
		}
		a := applyItem{Kind: it.Kind, Name: it.Name}
		switch it.Kind {
		case "service":
			a.Name = it.Service
		case "task":
			a.TaskPath, a.TaskName = it.TaskPath, it.TaskName
		case "store":
			a.Package, a.TaskId = it.Package, it.TaskID
		case "startup":
			a.Source, a.Entry = it.Source, it.Entry
		}
		out = append(out, a)
	}
	return out
}

// OptBackup describes what "restore" would put back.
type OptBackup struct {
	Has     bool   `json:"has"`
	Created string `json:"created"`
	Count   int    `json:"count"`
}

func parseOptBackup(b []byte) OptBackup {
	var raw struct {
		Created                         string
		Services, Tasks, Store, Startup json.RawMessage
	}
	if json.Unmarshal(trimBOM(b), &raw) != nil {
		return OptBackup{}
	}
	n := len(list(raw.Services)) + len(list(raw.Tasks)) + len(list(raw.Store)) + len(list(raw.Startup))
	c := strings.Replace(raw.Created, "T", " ", 1)
	if len(c) > 16 {
		c = c[:16]
	}
	return OptBackup{Has: n > 0, Created: c, Count: n}
}

// OptChange is one thing the optimizer turned off and can put back.
type OptChange struct {
	Kind string `json:"kind"` // Services | Tasks | Store | Startup
	Name string `json:"name"` // as undo.ps1 knows it
	Show string `json:"show"`
}

// parseOptChanges lists what backup.json can put back.
func parseOptChanges(b []byte) []OptChange {
	var raw struct{ Services, Tasks, Store, Startup json.RawMessage }
	if json.Unmarshal(trimBOM(b), &raw) != nil {
		return nil
	}
	var out []OptChange
	add := func(kind string, items json.RawMessage) {
		for _, x := range list(items) {
			var it struct{ Name, TaskPath, TaskName, Package, TaskId, Source, Entry string }
			if json.Unmarshal(x, &it) != nil {
				continue
			}
			c := OptChange{Kind: kind}
			switch kind {
			case "Services":
				c.Name, c.Show = it.Name, it.Name
			case "Tasks":
				c.Name, c.Show = it.TaskPath+it.TaskName, it.TaskName
			case "Store":
				c.Name, c.Show = it.Package+"|"+it.TaskId, strings.SplitN(it.Package, "_", 2)[0]
			case "Startup":
				c.Name, c.Show = it.Source+"|"+it.Entry, strings.TrimSuffix(it.Entry, ".lnk")
			}
			if c.Show != "" {
				out = append(out, c)
			}
		}
	}
	add("Services", raw.Services)
	add("Tasks", raw.Tasks)
	add("Store", raw.Store)
	add("Startup", raw.Startup)
	return out
}

// ---------------------------------------------------------------- performance check

// PerfCheck is one line of the performance check.
type PerfCheck struct {
	Level  string `json:"level"` // good | warn | info
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Action string `json:"action"` // "" | display | bios
}

// AnalyzePerf reads perf-report.json.
func AnalyzePerf(report []byte) []PerfCheck {
	var raw struct {
		System struct {
			CPU, Board, BIOS_Version, BIOS_Date, PowerPlan string
		}
		RAM               json.RawMessage
		Drives            json.RawMessage
		Tarkov            json.RawMessage
		Monitors          json.RawMessage
		NvidiaQuery       string
		Nvidia_BAR1_Total string
		Windows           struct{ GameMode, HAGS string }
		Drivers           json.RawMessage
	}
	if json.Unmarshal(trimBOM(report), &raw) != nil {
		return []PerfCheck{{Level: "warn", Title: i18n.T("ما قدرنا نقرا نتيجة فحص الأداء")}}
	}
	var out []PerfCheck
	add := func(level, title, detail, action string) {
		out = append(out, PerfCheck{level, title, detail, action})
	}

	// monitors
	for _, m := range list(raw.Monitors) {
		var mo struct {
			Monitor, Resolution string
			Cur                 int `json:"CurrentHz"`
			Max                 int `json:"MaxHzAtThisResolution"`
		}
		if json.Unmarshal(m, &mo) != nil {
			continue
		}
		name := firstNonEmpty(mo.Monitor, i18n.T("شاشة"))
		if mo.Max > mo.Cur && mo.Cur > 0 {
			add("warn", i18n.T("الشاشة ")+name+i18n.T(" شغّالة على ")+ltr("%d Hz", mo.Cur),
				i18n.T("تقدر توصل ")+ltr("%d Hz", mo.Max)+i18n.T(" على نفس الدقة ")+ltr("%s", mo.Resolution)+i18n.T(". ارفعها من إعدادات العرض المتقدمة، والحركة تصير أنعم."), "display")
		} else if mo.Cur > 0 {
			add("good", i18n.T("الشاشة ")+name+i18n.T(" على أعلى هرتز"), ltr("%s · %d Hz", mo.Resolution, mo.Cur), "")
		}
	}

	// RAM
	var rated, running, total int
	for _, r := range list(raw.RAM) {
		var ra struct {
			SizeGB                   int
			RatedSpeed, RunningSpeed int
		}
		if json.Unmarshal(r, &ra) == nil {
			total += ra.SizeGB
			rated = max(rated, ra.RatedSpeed)
			if running == 0 || ra.RunningSpeed < running {
				running = ra.RunningSpeed
			}
		}
	}
	if running > 0 && rated > running {
		add("warn", i18n.T("الرام شغّالة أبطأ من سرعتها"), i18n.T("تشتغل على ")+ltr("%d MT/s", running)+i18n.T(" وسرعتها ")+ltr("%d MT/s", rated)+
			i18n.T(". شغّل EXPO أو XMP من البيوس عشان تاخذ سرعتها كاملة."), "bios")
	} else if running > 0 {
		add("good", i18n.T("الرام على سرعتها"), ltr("%d GB · %d MT/s", total, running), "")
	}

	// Tarkov's drive
	drives := map[string]struct{ Media, Bus, Disk string }{}
	hasNVMe := false
	for _, d := range list(raw.Drives) {
		var dr struct{ Letter, Disk, Bus, Media string }
		if json.Unmarshal(d, &dr) == nil {
			drives[strings.ToUpper(dr.Letter)] = struct{ Media, Bus, Disk string }{dr.Media, dr.Bus, dr.Disk}
			if strings.EqualFold(dr.Bus, "NVMe") {
				hasNVMe = true
			}
		}
	}
	for _, t := range list(raw.Tarkov) {
		var tk struct{ Path string }
		if json.Unmarshal(t, &tk) != nil || len(tk.Path) < 2 {
			continue
		}
		d, ok := drives[strings.ToUpper(tk.Path[:2])]
		if !ok {
			continue
		}
		switch {
		case strings.EqualFold(d.Media, "HDD"):
			add("warn", i18n.T("تركوف على قرص HDD"), i18n.T("انقلها لقرص SSD، التحميل والتقطيع يتحسن واجد. المكان: ")+ltr("%s", tk.Path), "")
		case !strings.EqualFold(d.Bus, "NVMe") && hasNVMe:
			add("info", i18n.T("تركوف على SSD عادي"), i18n.T("لو تنقلها لقرص NVMe، التحميل يصير أسرع شوي. المكان: ")+ltr("%s", tk.Path), "")
		default:
			add("good", i18n.T("تركوف على أسرع قرص"), ltr("%s (%s)", tk.Path, d.Disk), "")
		}
		break
	}

	// Resizable BAR (NVIDIA)
	if bar := strings.TrimSpace(raw.Nvidia_BAR1_Total); bar != "" {
		var mib int
		fmt.Sscanf(bar, "%d", &mib)
		if mib > 0 && mib <= 256 {
			add("warn", i18n.T("Resizable BAR مطفي"), i18n.T("شغّل Above 4G Decoding و Re-Size BAR Support من البيوس. بعض الألعاب تزيد فريماتها."), "bios")
		} else if mib > 256 {
			add("good", i18n.T("Resizable BAR شغّال"), ltr("BAR1 %d MiB", mib), "")
		}
	}

	// Windows settings
	if strings.HasPrefix(raw.Windows.GameMode, "off") {
		add("info", i18n.T("وضع الألعاب بالويندوز مطفي"), i18n.T("شغّله من الإعدادات ← الألعاب ← وضع الألعاب. يعطي اللعبة أولوية."), "")
	}
	if raw.Windows.HAGS == "on" {
		add("good", i18n.T("جدولة الكرت بالهاردوير (HAGS) شغّالة"), i18n.T("مفيدة مع Frame Generation."), "")
	}

	// drivers / BIOS (information)
	var drv []string
	for _, d := range list(raw.Drivers) {
		var dv struct{ Name, Version string }
		if json.Unmarshal(d, &dv) == nil && dv.Name != "" {
			drv = append(drv, ltr("%s %s", dv.Name, dv.Version))
		}
	}
	if len(drv) > 0 {
		add("info", i18n.T("التعريفات المثبتة"), strings.Join(drv, " · "), "")
	}
	if raw.System.BIOS_Version != "" {
		add("info", i18n.T("البيوس"), ltr("%s · %s (%s)", raw.System.Board, raw.System.BIOS_Version, raw.System.BIOS_Date), "")
	}
	return out
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// OptResult is the outcome of apply / restore.
type OptResult struct {
	OK      bool      `json:"ok"`
	Message string    `json:"message"`
	Done    int       `json:"done"`
	Failed  []string  `json:"failed"`
	Backup  OptBackup `json:"backup"`
}

// parseApplyResult reads apply-result.json ({Time, Results:[{Kind,Name,OK,Note}]}).
func parseApplyResult(b []byte) OptResult {
	var raw struct{ Results json.RawMessage }
	if json.Unmarshal(trimBOM(b), &raw) != nil {
		return OptResult{Message: i18n.T("ما قدرنا نقرا نتيجة التطبيق.")}
	}
	var r OptResult
	for _, x := range list(raw.Results) {
		var it struct {
			Kind, Name, Note string
			OK               bool
		}
		if json.Unmarshal(x, &it) != nil {
			continue
		}
		switch {
		case it.OK:
			r.Done++
		case it.Note == "protected":
			r.Failed = append(r.Failed, it.Name+i18n.T(": محمي، ما انلمس"))
		case it.Note == "not found":
			r.Failed = append(r.Failed, it.Name+i18n.T(": ما انلقى (يمكن انحذف)"))
		default:
			r.Failed = append(r.Failed, it.Name+": "+it.Note)
		}
	}
	r.OK = r.Done > 0 || len(r.Failed) == 0
	if len(r.Failed) == 0 {
		r.Message = fmt.Sprintf(i18n.T("تم إيقاف %d شي ✓ يتفعّل كامل بعد إعادة تشغيل الجهاز."), r.Done)
	} else {
		r.Message = fmt.Sprintf(i18n.T("تم %d، وما تم %d. التفاصيل تحت."), r.Done, len(r.Failed))
	}
	return r
}

// parseUndoResult reads undo-result.json (an array of what was put back).
func parseUndoResult(b []byte) OptResult {
	n := len(list(json.RawMessage(trimBOM(b))))
	if n == 0 {
		return OptResult{OK: true, Message: i18n.T("ما فيه شي يحتاج رجوع.")}
	}
	return OptResult{OK: true, Done: n, Message: fmt.Sprintf(i18n.T("رجع %d شي مثل ما كان ✓"), n)}
}
