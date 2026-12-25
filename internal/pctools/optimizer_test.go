package pctools

import (
	"encoding/json"
	"strings"
	"testing"
)

// in the shape scan.ps1 writes (PowerShell ConvertTo-Json, with a BOM)
const optReport = "\xEF\xBB\xBF" + `{
 "System": {"ScanTime": "2026-11-28T00:10:00", "TotalRAM_GB": 63.6, "FreeRAM_GB": 41.2, "ProcessCount": 288, "Printers": ["Microsoft Print to PDF", "OneNote (Desktop)"]},
 "Processes": [{"Name": "Spotify", "RAM_MB": 410.5, "Path": "C:\\Users\\H\\AppData\\Roaming\\Spotify\\Spotify.exe"},
               {"Name": "Discord", "RAM_MB": 600, "Path": "C:\\Users\\H\\AppData\\Local\\Discord\\app-1\\Discord.exe"}],
 "Startup": [
   {"Source": "HKCU_Run", "Name": "Spotify", "Exe": "C:\\Users\\H\\AppData\\Roaming\\Spotify\\Spotify.exe", "State": "Enabled", "Company": "Spotify Ltd", "Product": "Spotify"},
   {"Source": "HKCU_Run", "Name": "Discord", "Exe": "C:\\Users\\H\\AppData\\Local\\Discord\\Update.exe", "State": "Enabled", "Company": "Discord Inc."},
   {"Source": "HKCU_Run", "Name": "Steam", "Exe": "E:\\Steam\\steam.exe", "State": "Enabled", "Company": "Valve Corporation"},
   {"Source": "HKCU_Run", "Name": "MicrosoftEdgeAutoLaunch_ABC", "Exe": "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe", "State": "Enabled"},
   {"Source": "HKLM_Run", "Name": "OldThing", "Exe": "C:\\x.exe", "State": "Disabled"}
 ],
 "StoreStartup": {"Package": "Microsoft.StartExperiencesApp_8wekyb3d8bbwe", "TaskId": "MicrosoftStartFeedProvider", "State": "Enabled"},
 "Tasks": [
   {"TaskName": "Firefox Background Update 308046B0AF4A39CB", "TaskPath": "\\Mozilla\\", "State": "Ready", "Author": "Mozilla"},
   {"TaskName": "MicrosoftEdgeUpdateTaskMachineCore", "TaskPath": "\\", "State": "Ready"},
   {"TaskName": "SomeVendor Telemetry", "TaskPath": "\\", "State": "Ready", "Company": "SomeVendor"},
   {"TaskName": "MSI Task Host - LEDKeeper2_Host", "TaskPath": "\\", "State": "Ready", "Company": "MSI"},
   {"TaskName": "Old", "TaskPath": "\\", "State": "Disabled"}
 ],
 "Services": [
   {"Name": "Spooler", "DisplayName": "Print Spooler", "State": "Running", "StartMode": "Auto", "IsMicrosoft": true, "RAM_MB": null},
   {"Name": "AdobeUpdateService", "DisplayName": "AdobeUpdateService", "State": "Running", "StartMode": "Auto", "Company": "Adobe", "IsMicrosoft": false, "RAM_MB": 12.3},
   {"Name": "MSI_Center_Service", "DisplayName": "MSI Center Service", "State": "Running", "StartMode": "Auto", "Company": "Micro-Star INT'L", "IsMicrosoft": false},
   {"Name": "BEService", "DisplayName": "BattlEye Service", "State": "Stopped", "StartMode": "Auto", "IsMicrosoft": false},
   {"Name": "WSearch", "DisplayName": "Windows Search", "State": "Running", "StartMode": "Auto", "IsMicrosoft": true},
   {"Name": "Audiosrv", "DisplayName": "Windows Audio", "State": "Running", "StartMode": "Auto", "IsMicrosoft": true},
   {"Name": "Themes", "DisplayName": "Themes", "State": "Running", "StartMode": "Auto", "IsMicrosoft": true},
   {"Name": "edgeupdate", "DisplayName": "Microsoft Edge Update", "State": "Stopped", "StartMode": "Auto", "IsMicrosoft": false},
   {"Name": "VendorSvc", "DisplayName": "Vendor Helper", "State": "Running", "StartMode": "Auto", "Company": "Vendor Inc", "IsMicrosoft": false},
   {"Name": "ManualSvc", "DisplayName": "Manual One", "State": "Stopped", "StartMode": "Manual", "IsMicrosoft": false}
 ]
}`

func byKey(s OptScan) map[string]OptItem {
	m := map[string]OptItem{}
	for _, it := range s.Items {
		m[it.Key] = it
	}
	return m
}

func TestAnalyzeOptimizer(t *testing.T) {
	s := AnalyzeOptimizer([]byte(optReport))
	if !s.OK || s.Processes != 288 || s.When != "2026-11-28 00:10" {
		t.Fatalf("summary: %+v", s)
	}
	m := byKey(s)
	expect := map[string]string{
		"svc:Spooler":            "recommended", // no real printer
		"svc:AdobeUpdateService": "recommended",
		"svc:MSI_Center_Service": "keep",
		"svc:BEService":          "keep",
		"svc:WSearch":            "optional",
		"svc:VendorSvc":          "optional",
		"store:Microsoft.StartExperiencesApp_8wekyb3d8bbwe|MicrosoftStartFeedProvider": "recommended",
		"task:\\Mozilla\\|Firefox Background Update 308046B0AF4A39CB":                  "recommended",
		"task:\\|SomeVendor Telemetry":                                                 "optional",
		"task:\\|MSI Task Host - LEDKeeper2_Host":                                      "keep",
		"run:HKCU_Run|Spotify":                                                         "optional",
		"run:HKCU_Run|Discord":                                                         "keep",
		"run:HKCU_Run|Steam":                                                           "optional", // launcher autostart may go
		"run:HKCU_Run|MicrosoftEdgeAutoLaunch_ABC":                                     "recommended",
	}
	for k, lvl := range expect {
		it, ok := m[k]
		if !ok {
			t.Errorf("missing %s", k)
			continue
		}
		if it.Level != lvl {
			t.Errorf("%s level = %s, want %s (%s)", k, it.Level, lvl, it.Reason)
		}
		if it.Selected != (lvl == "recommended") {
			t.Errorf("%s selected = %v", k, it.Selected)
		}
	}
	for _, k := range []string{"svc:Audiosrv", "svc:Themes", "svc:edgeupdate", "svc:ManualSvc", "task:\\|MicrosoftEdgeUpdateTaskMachineCore", "task:\\|Old", "run:HKLM_Run|OldThing"} {
		if _, ok := m[k]; ok {
			t.Errorf("%s should not be offered", k)
		}
	}
	if m["run:HKCU_Run|Spotify"].RAMMB != 410.5 {
		t.Errorf("startup RAM = %v", m["run:HKCU_Run|Spotify"].RAMMB)
	}
	if s.Items[0].Level != "recommended" || s.Items[len(s.Items)-1].Level != "keep" {
		t.Error("recommended first, protected last")
	}
	// apply list: only known keys, never protected ones
	al := optApplyList(s, []string{"svc:AdobeUpdateService", "run:HKCU_Run|Steam", "svc:MSI_Center_Service", "svc:Fake", "task:\\Mozilla\\|Firefox Background Update 308046B0AF4A39CB"})
	b, _ := json.Marshal(al)
	j := string(b)
	if len(al) != 3 || strings.Contains(j, "MSI") || strings.Contains(j, "Fake") ||
		!strings.Contains(j, `"Kind":"startup","Name":"Steam","Source":"HKCU_Run","Entry":"Steam"`) ||
		!strings.Contains(j, `"TaskPath":"\\Mozilla\\","TaskName":"Firefox Background Update 308046B0AF4A39CB"`) {
		t.Errorf("apply list = %s", j)
	}
}

func TestOptimizerPrinterKept(t *testing.T) {
	r := strings.Replace(optReport, `"Printers": ["Microsoft Print to PDF", "OneNote (Desktop)"]`, `"Printers": ["Canon G3010 series"]`, 1)
	if it := byKey(AnalyzeOptimizer([]byte(r)))["svc:Spooler"]; it.Level != "keep" {
		t.Errorf("with a real printer the spooler must be kept, got %s", it.Level)
	}
}

func TestParseOptBackup(t *testing.T) {
	b := parseOptBackup([]byte("\xEF\xBB\xBF" + `{"Created":"2026-11-01T20:15:00","Services":[{"Name":"a"},{"Name":"b"}],"Tasks":{"TaskPath":"\\","TaskName":"x"},"Store":[],"Startup":null}`))
	if !b.Has || b.Count != 3 || b.Created != "2026-11-01 20:15" {
		t.Errorf("got %+v", b)
	}
}

func TestAnalyzePerf(t *testing.T) {
	rep := `{"System":{"Board":"Micro-Star B850M","BIOS_Version":"1.A0","BIOS_Date":"2025-05-01"},
	 "RAM":[{"SizeGB":32,"RatedSpeed":6000,"RunningSpeed":4800},{"SizeGB":32,"RatedSpeed":6000,"RunningSpeed":4800}],
	 "Drives":[{"Letter":"C:","Disk":"Samsung 980 PRO","Bus":"NVMe","Media":"SSD"},{"Letter":"E:","Disk":"Samsung 870 QVO","Bus":"SATA","Media":"SSD"}],
	 "Tarkov":{"Path":"E:\\Battlestate Games\\EFT"},
	 "Monitors":[{"Monitor":"TM28EUI","Resolution":"3840x2160","CurrentHz":60,"MaxHzAtThisResolution":144},{"Monitor":"XB241H","Resolution":"1920x1080","CurrentHz":144,"MaxHzAtThisResolution":144}],
	 "Nvidia_BAR1_Total":"256 MiB","Windows":{"GameMode":"on","HAGS":"on"},
	 "Drivers":[{"Name":"NVIDIA Graphics Driver","Version":"591.44"}]}`
	checks := AnalyzePerf([]byte(rep))
	text := ""
	warn := 0
	for _, c := range checks {
		text += c.Level + ":" + plain(c.Title) + " " + plain(c.Detail) + "\n"
		if c.Level == "warn" {
			warn++
		}
	}
	for _, want := range []string{"warn:الشاشة TM28EUI شغّالة على 60 Hz", "good:الشاشة XB241H على أعلى هرتز", "warn:الرام شغّالة أبطأ", "info:تركوف على SSD عادي", "warn:Resizable BAR مطفي", "NVIDIA Graphics Driver 591.44"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if warn != 3 {
		t.Errorf("warnings = %d\n%s", warn, text)
	}
}

func TestApplyUndoResults(t *testing.T) {
	r := parseApplyResult([]byte("\xEF\xBB\xBF" + `{"Time":"x","Results":[{"Kind":"Service","Name":"A","OK":true,"Note":"now: Manual/Stopped"},{"Kind":"Service","Name":"Discord","OK":false,"Note":"protected"}]}`))
	if r.Done != 1 || len(r.Failed) != 1 || !strings.Contains(r.Failed[0], "محمي") {
		t.Errorf("apply = %+v", r)
	}
	if u := parseUndoResult([]byte(`[{"Kind":"Service","Name":"A","Now":"Auto/Running"},{"Kind":"Task","Name":"B"}]`)); u.Done != 2 {
		t.Errorf("undo = %+v", u)
	}
	if u := parseUndoResult([]byte(`{"Kind":"Service","Name":"A"}`)); u.Done != 1 {
		t.Errorf("single-object undo = %+v", u)
	}
}

func TestOptChanges(t *testing.T) {
	got := parseOptChanges([]byte(`{"Created":"2026-12-01T10:00:00","Services":{"Name":"AdobeUpdateService","StartMode":"Auto"},"Tasks":[{"TaskPath":"\\A\\","TaskName":"Up"}],"Store":[{"Package":"Microsoft.Teams_8we","TaskId":"T"}],"Startup":[{"Source":"HKCU_Run","Entry":"Steam","Approved":null}]}`))
	want := []OptChange{{"Services", "AdobeUpdateService", "AdobeUpdateService"}, {"Tasks", "\\A\\Up", "Up"}, {"Store", "Microsoft.Teams_8we|T", "Microsoft.Teams"}, {"Startup", "HKCU_Run|Steam", "Steam"}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%+v, want %+v", got[i], want[i])
		}
	}
}
