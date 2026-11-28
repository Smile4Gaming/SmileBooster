package pctools

import (
	"strings"
	"testing"
)

// realistic report in the exact layout Network-Check.ps1 writes
const sampleReport = `
==================== SYSTEM ====================
Date: 2026-11-27 21:00:00

==================== DEFAULT ROUTES (which adapter carries the internet) ====================
ifIndex InterfaceAlias AddressFamily DestinationPrefix NextHop     RouteMetric IfMetric
------- -------------- ------------- ----------------- -------     ----------- --------
     11 Ethernet 4     IPv4          0.0.0.0/0         192.168.1.1           0       25
Primary adapter: Ethernet 4 | Realtek Gaming 5GbE Family Controller | 2.5 Gbps
Gateway (router): 192.168.1.1

==================== NIC ADVANCED SETTINGS: Ethernet 4 ====================
DisplayName               DisplayValue      RegistryKeyword     RegistryValue
-----------               ------------      ---------------     -------------
Energy-Efficient Ethernet Enabled           *EEE                1
Green Ethernet            Enabled           EnableGreenEthernet 1
Jumbo Frame               Disabled          *JumboPacket        1514
Power Saving Mode         Enabled           PowerSavingMode     1
Speed & Duplex            Auto Negotiation  *SpeedDuplex        0
Backup of current NIC settings saved: C:\x\NIC-Backup.csv

==================== PING TEST (240 pings, one every 0.5 s = 2 minutes, line idle) ====================
192.168.1.1      sent=240 lost=0 (0.0%)  min=0  avg=0.4  p95=1  max=3  jitter=0.3 ms  spikes(>min+30ms)=0
1.1.1.1          sent=240 lost=1 (0.4%)  min=8  avg=12.5  p95=20  max=55  jitter=14.2 ms  spikes(>min+30ms)=4
8.8.8.8          sent=240 lost=0 (0.0%)  min=9  avg=13.1  p95=18  max=40  jitter=11.8 ms  spikes(>min+30ms)=2

Raw sequence 192.168.1.1 (ms, -1 = lost):
0 0 1 0 0

==================== PATHPING 8.8.8.8 ====================
Tracing route to 8.8.8.8

==================== DNS SPEED (ms, lower is better; 20 lookups each) ====================
Current 192.168.1.1          median=22 ms  max=60 ms  failed=0
Cloudflare 1.1.1.1           median=6 ms  max=18 ms  failed=0
Google 8.8.8.8               median=9 ms  max=25 ms  failed=0
Quad9 9.9.9.9                median=11 ms  max=30 ms  failed=0
OpenDNS 208.67.222.222       ALL FAILED

==================== TCP CONNECT TIME TO CLOUD REGIONS (about the ping to servers there; 10 tries) ====================
Bahrain (AWS me-south-1)       min=11  median=12  max=15 ms  ok=10/10
UAE (AWS me-central-1)         min=19  median=21  max=30 ms  ok=10/10
Frankfurt (AWS eu-central-1)   min=95  median=97  max=110 ms  ok=10/10

==================== ISP ====================
ISP: AS1234 Example | City: Kuwait City | Country: KW

END OF REPORT
`

// plain drops the bidi isolation marks so tests can match the visible text.
func plain(s string) string { return strings.NewReplacer("\u2066", "", "\u2069", "").Replace(s) }

func fixes(a NetAnalysis) map[string]bool {
	m := map[string]bool{}
	for _, f := range a.Findings {
		if f.Fix != "" {
			m[f.Fix] = true
		}
	}
	return m
}

func TestAnalyzeNetwork_RealLayout(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		a := analyzeNetwork(strings.ReplaceAll(sampleReport, "\n", nl))
		if a.Level != "warn" {
			t.Errorf("level = %q, want warn (findings: %+v)", a.Level, a.Findings)
		}
		f := fixes(a)
		if !f["nicoff"] {
			t.Error("expected the nicoff fix (power saving is on)")
		}
		if !f["setdns"] {
			t.Error("expected the setdns fix (current DNS 22 ms vs Cloudflare 6 ms)")
		}
		if a.FastestDNS != "1.1.1.1" || a.FastestDNSName != "Cloudflare" {
			t.Errorf("fastest DNS = %q %q, want Cloudflare 1.1.1.1", a.FastestDNSName, a.FastestDNS)
		}
		if !a.PowerSaving {
			t.Error("power saving should be detected as on")
		}
		n := 0
		for _, x := range a.Findings {
			if x.Fix == "nicoff" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("nicoff offered %d times, want exactly once", n)
		}
		foundRegions := false
		for _, x := range a.Findings {
			if d := plain(x.Detail); strings.Contains(d, "البحرين 12 ms") && strings.Contains(d, "فرانكفورت 97 ms") {
				foundRegions = true
			}
		}
		if !foundRegions {
			t.Error("expected a regions info finding")
		}
	}
}

func TestAnalyzeNetwork_AllGood(t *testing.T) {
	good := `Gateway (router): 192.168.1.1

==================== NIC ADVANCED SETTINGS: Ethernet 4 ====================
Energy-Efficient Ethernet Disabled *EEE 0
Green Ethernet Disabled EnableGreenEthernet 0

==================== PING TEST (240 pings) ====================
192.168.1.1      sent=240 lost=0 (0.0%)  min=0  avg=0.4  p95=1  max=3  jitter=0.3 ms  spikes(>min+30ms)=0
1.1.1.1          sent=240 lost=0 (0.0%)  min=8  avg=9.1  p95=11  max=15  jitter=1.2 ms  spikes(>min+30ms)=0

==================== DNS SPEED (ms) ====================
Current 192.168.1.1          median=6 ms  max=12 ms  failed=0
Cloudflare 1.1.1.1           median=6 ms  max=18 ms  failed=0
`
	a := analyzeNetwork(good)
	for _, f := range a.Findings {
		if f.Level == "bad" || f.Level == "warn" {
			t.Errorf("expected no problems, got %s: %s", f.Level, f.Title)
		}
	}
	if a.Level != "good" || a.FastestDNS != "" || a.PowerSaving {
		t.Errorf("got level=%q dns=%q power=%v", a.Level, a.FastestDNS, a.PowerSaving)
	}
}

func TestAnalyzeNetwork_ProblemsAndCultures(t *testing.T) {
	r := `Gateway (router): 192.168.1.1

==================== PING TEST ====================
192.168.1.1      sent=240 lost=6 (2,5%)  min=0  avg=1,4  p95=1  max=3  jitter=0,3 ms  spikes(>min+30ms)=0
1.1.1.1: ALL LOST (240 sent)
8.8.8.8: ALL LOST (240 sent)

==================== DNS SPEED (ms) ====================
Current 192.168.1.1          ALL FAILED
Google 8.8.8.8               median=9 ms  max=25 ms  failed=0
`
	a := analyzeNetwork(r)
	if a.Level != "bad" {
		t.Fatalf("level = %q, want bad", a.Level)
	}
	titles := ""
	for _, f := range a.Findings {
		titles += f.Title + "|"
	}
	for _, want := range []string{"فقدان حزم بينك وبين الراوتر", "ما فيه إنترنت", "الـ DNS الحالي ما يرد"} {
		if !strings.Contains(titles, want) {
			t.Errorf("missing finding %q in %s", want, titles)
		}
	}
	if a.FastestDNS != "8.8.8.8" {
		t.Errorf("fastest DNS = %q, want 8.8.8.8", a.FastestDNS)
	}
}

func TestAnalyzeNetwork_AllowTurnOff(t *testing.T) {
	r := "Gateway (router): 192.168.1.1\n\n==================== NIC ADVANCED SETTINGS: E ====================\nEEE Disabled *EEE 0\n\n" +
		"==================== NIC POWER MANAGEMENT ====================\n\nName : E\nAllowComputerToTurnOffDevice : Enabled\n"
	if a := analyzeNetwork(r); !a.PowerSaving {
		t.Error("AllowComputerToTurnOffDevice=Enabled should count as power saving on")
	}
}

func TestNetActionArgs(t *testing.T) {
	if a, ok := netActionArgs("setdns", "1.1.1.1"); !ok || strings.Join(a, " ") != "-Action setdns -Server 1.1.1.1 -Server2 1.0.0.1" {
		t.Errorf("setdns args = %v %v", a, ok)
	}
	for _, bad := range [][2]string{{"setdns", "6.6.6.6"}, {"setdns", "1.1.1.1; rm"}, {"format", ""}, {"", ""}} {
		if _, ok := netActionArgs(bad[0], bad[1]); ok {
			t.Errorf("should reject %v", bad)
		}
	}
	if _, ok := netActionArgs("restore", "ignored"); !ok {
		t.Error("restore should be accepted")
	}
}

func TestParseNetBackup(t *testing.T) {
	b := parseNetBackup([]byte("\xEF\xBB\xBF" + `{"created":"2026-11-27 22:56:32","dns":{"alias":"Ethernet 4","dhcp":true,"servers":["192.168.1.1"]},"nic":null}`))
	if !b.Has || b.DNS != "تلقائي من الراوتر" || b.NIC {
		t.Errorf("got %+v", b)
	}
	b = parseNetBackup([]byte(`{"created":"x","dns":{"dhcp":false,"servers":["10.0.0.1","10.0.0.2"]},"nic":{"name":"E"}}`))
	if !b.Has || b.DNS != "10.0.0.1، 10.0.0.2" || !b.NIC {
		t.Errorf("got %+v", b)
	}
	if b := parseNetBackup([]byte(`not json`)); b.Has {
		t.Error("bad json should mean no backup")
	}
}

func TestNetActionMessage(t *testing.T) {
	if m := netActionMessage("restore", "", "Nothing to restore - no changes\nRESULT: OK", true); !strings.Contains(m, "ما فيه شي") {
		t.Error(m)
	}
	if m := netActionMessage("nicoff", "", "RESULT: FAIL: No internet adapter found", false); !strings.Contains(m, "ما لقينا كرت") {
		t.Error(m)
	}
	if m := netActionMessage("setdns", "8.8.8.8", "RESULT: OK", true); !strings.Contains(m, "Google") {
		t.Error(m)
	}
}
