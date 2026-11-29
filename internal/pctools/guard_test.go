package pctools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const guardReport1 = "\xEF\xBB\xBF" + `{"Meta":{"Started":"2026-11-26T23:14:56","Minutes":1,"Counts":{"low":3,"info":1}},
 "Findings":[
  {"Id":"F003","Severity":"low","SeverityAr":"منخفض","Category":"startup","CategoryAr":"التشغيل التلقائي","Title":"برنامج غير موقّع يشتغل تلقائياً مع الجهاز","Why":"w","Advice":"§ افتح الإعدادات","Item":"Mem Reduct / memreduct.exe","Fix":{"Type":"remove_regvalue","Key":"HKCU\\x","Name":"memreduct"},"FixAr":"حذف التشغيل التلقائي"},
  {"Id":"F002","Severity":"low","Category":"startup","Title":"برنامج غير موقّع يشتغل تلقائياً مع الجهاز","Item":"RocketDock","Fix":{"Type":"remove_regvalue"}},
  {"Id":"F009","Severity":"high","Category":"startup","Title":"x","Item":"C:\\Program Files\\Smile Booster\\SmileBooster.exe","Fix":{"Type":"disable_task"}},
  {"Id":"F018","Severity":"info","Category":"certs","Title":"شهادة","Item":"thumb","Fix":null}
 ],
 "Changes":[{"Kind":"startup","KindAr":"تشغيل تلقائي","Change":"added","Item":"HKCU|RocketDock|x"},{"Kind":"programs","KindAr":"برنامج","Change":"removed","Item":"Old"}],
 "Inventory":{"huge":true}}`

const guardReport2 = `{"Meta":{"Started":"2026-11-28T00:20:00","Minutes":2},
 "Findings":[
  {"Id":"F001","Severity":"medium","Category":"browser","Title":"إضافة جديدة","Item":"Bad ext","Fix":{"Type":"remove_ext"}},
  {"Id":"F002","Severity":"low","Category":"startup","Title":"برنامج غير موقّع يشتغل تلقائياً مع الجهاز","Item":"RocketDock","Fix":{"Type":"remove_regvalue"}}
 ]}`

func TestParseGuardReport(t *testing.T) {
	r, ok := parseGuardReport("Scan_20261126_231456", []byte(guardReport1))
	if !ok || r.When != "2026-11-26 23:14" {
		t.Fatalf("parse: %+v", r)
	}
	if len(r.Findings) != 3 {
		t.Fatalf("findings = %d, want 3 (Smile Booster's own finding dropped)", len(r.Findings))
	}
	if r.Counts.Low != 2 || r.Counts.Info != 1 || r.Counts.High != 0 || r.Fixable != 2 {
		t.Errorf("counts %+v fixable %d", r.Counts, r.Fixable)
	}
	if r.Findings[0].Advice != " افتح الإعدادات" || r.Findings[2].Fixable {
		t.Errorf("advice/fixable: %+v", r.Findings)
	}
	if len(r.Changes) != 2 || r.Changes[0].Change != "added" {
		t.Errorf("changes = %+v", r.Changes)
	}
}

func TestGuardHistoryAndCompare(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"Scan_20261126_231456": guardReport1, "Scan_20261128_002000": guardReport2} {
		_ = os.MkdirAll(filepath.Join(dir, name), 0o755)
		f := "report.json"
		if name == "Scan_20261128_002000" {
			f = "findings.json" // older tool versions only kept findings.json
		}
		_ = os.WriteFile(filepath.Join(dir, name, f), []byte(body), 0o644)
	}
	_ = os.MkdirAll(filepath.Join(dir, "not-a-scan"), 0o755)
	h := listGuardScans(dir)
	if len(h) != 2 || h[0].Name != "Scan_20261128_002000" || h[1].Added != 1 {
		t.Fatalf("history = %+v", h)
	}
	if _, ok := loadGuardReport(dir, "../etc"); ok {
		t.Error("bad scan names must be refused")
	}
	a, _ := loadGuardReport(dir, "Scan_20261126_231456")
	b, _ := loadGuardReport(dir, "Scan_20261128_002000")
	d := compareGuard(a, b)
	if len(d.New) != 1 || d.New[0].Item != "Bad ext" || len(d.Solved) != 2 || d.Still != 1 {
		t.Errorf("diff = new %d solved %d still %d", len(d.New), len(d.Solved), d.Still)
	}
}

func TestFixRunsAndRestore(t *testing.T) {
	dir := t.TempDir()
	run := filepath.Join(dir, "Fix_20261128_003000")
	_ = os.MkdirAll(run, 0o755)
	_ = os.WriteFile(filepath.Join(run, "fix_results.json"), []byte(`{"Scan":"Scan_20261128_002000","Time":"2026-11-28T00:30:00",
	 "Results":[{"Id":"F002","Title":"t","Item":"RocketDock","Ok":true,"Message":"انحذف"},{"Id":"F001","Title":"e","Item":"Bad","Ok":false,"Message":"لازم تسكّر المتصفح أول"}],
	 "Backups":[{"Kind":"registry","Key":"HKCU\\x","Backup":"C:\\q\\a.reg"}]}`), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "Fix_20261128_004000"), 0o755) // empty run (nothing fixed): hidden
	runs := listFixRuns(dir)
	if len(runs) != 1 || runs[0].OK != 1 || runs[0].Backups != 1 || runs[0].Restored {
		t.Fatalf("runs = %+v", runs)
	}
	_ = os.WriteFile(filepath.Join(run, "restored.json"), []byte(`{}`), 0o644)
	if runs = listFixRuns(dir); !runs[0].Restored {
		t.Error("restored flag")
	}
	r := parseRestoreResult([]byte(`{"Results":[{"What":"HKCU\\x","Ok":true,"Message":"رجع"},{"What":"C:\\a","Ok":false,"Message":"مو موجود"}],"Skipped":["Defender"]}`))
	if r.Done != 1 || r.Failed != 1 || len(r.Skipped) != 1 || !r.OK {
		t.Errorf("restore = %+v", r)
	}
	if r := parseRestoreResult([]byte(`{"Results":[{"What":"","Ok":true}],"Already":true}`)); !r.Already || !strings.Contains(r.Message, "من قبل") {
		t.Errorf("already = %+v", r)
	}
	if ids := validFixIDs([]string{"F001", "F12", "x; rm", "F0001a"}); strings.Join(ids, ",") != "F001,F12" {
		t.Errorf("ids = %v", ids)
	}
}

func TestRewriteRoot(t *testing.T) {
	in := `{"Backup":"C:\\Users\\Hussain\\Desktop\\PC\\PCGuard\\Quarantine\\Fix_1\\a.reg"}`
	out := rewriteRoot(in, `C:\Users\Hussain\Desktop\PC\PCGuard`, `C:\Users\Hussain\AppData\Roaming\SmileBooster\tools\guard`)
	if out != `{"Backup":"C:\\Users\\Hussain\\AppData\\Roaming\\SmileBooster\\tools\\guard\\Quarantine\\Fix_1\\a.reg"}` {
		t.Errorf("got %s", out)
	}
}

func TestGuardIgnore(t *testing.T) {
	if a, b := IgnoreKey("process", "ssh.exe (PID 55840) parent=claude.exe\nC:\\x"), IgnoreKey("PROCESS", "ssh.exe  parent=claude.exe"); a != b || a != "process|ssh.exe parent=claude.exe" {
		t.Errorf("keys must ignore PIDs and spacing: %q %q", a, b)
	}
	dir := t.TempDir()
	reports := filepath.Join(dir, "Reports")
	_ = os.MkdirAll(filepath.Join(reports, "Scan_20261128_002000"), 0o755)
	_ = os.WriteFile(filepath.Join(reports, "Scan_20261128_002000", "report.json"), []byte(guardReport2), 0o644)
	key := IgnoreKey("browser", "Bad ext")
	list, err := setIgnore(ignorePath(reports), GuardIgnoreEntry{Key: key, Title: "إضافة جديدة", Item: "Bad ext"}, true)
	if err != nil || len(list) != 1 || list[0].When == "" {
		t.Fatalf("set: %v %+v", err, list)
	}
	r, ok := loadGuardReport(reports, "Scan_20261128_002000")
	if !ok || r.Ignored != 1 || r.Counts.Medium != 0 || r.Counts.Low != 1 || r.Fixable != 1 {
		t.Fatalf("ignored finding must leave the counts: %+v", r)
	}
	if last := r.Findings[len(r.Findings)-1]; !last.Ignored || last.Key != key {
		t.Errorf("ignored findings go last: %+v", r.Findings)
	}
	if list, _ = setIgnore(ignorePath(reports), GuardIgnoreEntry{Key: key}, false); len(list) != 0 {
		t.Errorf("unignore: %+v", list)
	}
	if r, _ = loadGuardReport(reports, "Scan_20261128_002000"); r.Ignored != 0 || r.Counts.Medium != 1 {
		t.Errorf("after unignore: %+v", r)
	}
}
