//go:build windows

package sysinfo

import (
	"bufio"
	"bytes"
	"encoding/json"
	"gamebooster/internal/i18n"
	"strings"
	"sync"
	"time"

	"gamebooster/internal/winsys"
)

// psScript gathers the inventory and prints one compact JSON object per line
// (NDJSON). One-object-per-line sidesteps PowerShell's habit of collapsing
// single-element arrays, and any non-JSON noise is ignored by the reader.
const psScript = `
$ErrorActionPreference='SilentlyContinue'
[Console]::OutputEncoding=[Text.Encoding]::UTF8
function J($o){ $o | ConvertTo-Json -Compress -Depth 3 }
$os = Get-CimInstance Win32_OperatingSystem
J ([pscustomobject]@{kind='os'; caption=$os.Caption; build=$os.BuildNumber})
$bb = Get-CimInstance Win32_BaseBoard
$bios = Get-CimInstance Win32_BIOS
J ([pscustomobject]@{kind='board'; manufacturer=$bb.Manufacturer; product=$bb.Product; serial=$bb.SerialNumber; bios=$bios.SMBIOSBIOSVersion})
foreach($c in Get-CimInstance Win32_Processor){
  J ([pscustomobject]@{kind='cpu'; name=$c.Name; cores=$c.NumberOfCores; threads=$c.NumberOfLogicalProcessors; clock=$c.MaxClockSpeed; socket=$c.SocketDesignation; serial=$c.ProcessorId})
}
foreach($g in Get-CimInstance Win32_VideoController){
  if($g.Name){ J ([pscustomobject]@{kind='gpu'; name=$g.Name; driver=$g.DriverVersion; vram=[double]$g.AdapterRAM}) }
}
$total=[double]0
foreach($m in Get-CimInstance Win32_PhysicalMemory){
  $total += [double]$m.Capacity
  J ([pscustomobject]@{kind='ram'; manufacturer=$m.Manufacturer; part=$m.PartNumber; capacity=[double]$m.Capacity; speed=$m.Speed; cspeed=$m.ConfiguredClockSpeed; serial=$m.SerialNumber; locator=$m.DeviceLocator; memtype=$m.SMBIOSMemoryType})
}
J ([pscustomobject]@{kind='ramtotal'; capacity=$total})
try {
  $used=$false
  foreach($d in Get-PhysicalDisk){
    $used=$true
    $rc = $d | Get-StorageReliabilityCounter -ErrorAction SilentlyContinue
    J ([pscustomobject]@{kind='disk'; name=$d.FriendlyName; media=[string]$d.MediaType; bus=[string]$d.BusType; size=[double]$d.Size; serial=$d.SerialNumber; health=[string]$d.HealthStatus; wear=[int]$rc.Wear; temp=[int]$rc.Temperature; hours=[int]$rc.PowerOnHours})
  }
  if(-not $used){ throw 'none' }
} catch {
  foreach($d in Get-CimInstance Win32_DiskDrive){
    J ([pscustomobject]@{kind='disk'; name=$d.Model; iface=$d.InterfaceType; size=[double]$d.Size; serial=$d.SerialNumber; pnp=$d.PNPDeviceID})
  }
}
$vc = Get-CimInstance Win32_VideoController | Where-Object { $_.CurrentHorizontalResolution } | Select-Object -First 1
if($vc){ J ([pscustomobject]@{kind='display'; w=[int]$vc.CurrentHorizontalResolution; h=[int]$vc.CurrentVerticalResolution; hz=[int]$vc.CurrentRefreshRate}) }
$bat = Get-CimInstance Win32_Battery | Select-Object -First 1
if($bat){
  $design=(Get-CimInstance -Namespace root\wmi -ClassName BatteryStaticData -ErrorAction SilentlyContinue | Select-Object -First 1).DesignedCapacity
  $full=(Get-CimInstance -Namespace root\wmi -ClassName BatteryFullChargedCapacity -ErrorAction SilentlyContinue | Select-Object -First 1).FullChargedCapacity
  J ([pscustomobject]@{kind='battery'; charge=[int]$bat.EstimatedChargeRemaining; design=[double]$design; full=[double]$full})
}
`

var (
	cacheMu sync.Mutex
	cached  *Specs
)

// Collect returns the inventory, caching it after the first successful read.
// force re-reads even when cached.
func Collect(force bool) Specs {
	cacheMu.Lock()
	if cached != nil && !force {
		s := *cached
		cacheMu.Unlock()
		return s
	}
	cacheMu.Unlock()

	s := collect()
	if s.Error == "" {
		cacheMu.Lock()
		c := s
		cached = &c
		cacheMu.Unlock()
	}
	return s
}

func collect() Specs {
	out, err := winsys.RunHidden(25*time.Second, "powershell.exe",
		"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	if err != nil && len(out) == 0 {
		return Specs{Error: i18n.T("تعذر قراءة مواصفات الجهاز: ") + err.Error()}
	}
	var recs []rec
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var r rec
		if json.Unmarshal([]byte(line), &r) == nil && r.Kind != "" {
			recs = append(recs, r)
		}
	}
	if len(recs) == 0 {
		return Specs{Error: i18n.T("ما قدرنا نقرأ مواصفات الجهاز")}
	}
	return build(recs)
}
