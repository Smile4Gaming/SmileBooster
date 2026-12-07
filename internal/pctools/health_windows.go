//go:build windows

package pctools

import (
	"bytes"
	"time"

	"gamebooster/internal/winsys"
)

const healthPS = `$ErrorActionPreference = 'SilentlyContinue'
$d = Get-PhysicalDisk | ForEach-Object {
  $r = $_ | Get-StorageReliabilityCounter
  [pscustomobject]@{ name = $_.FriendlyName; media = [string]$_.MediaType; bus = [string]$_.BusType; health = [string]$_.HealthStatus; size = [int64]$_.Size;
    wear = $r.Wear; temp = $r.Temperature; hours = $r.PowerOnHours; readErr = $r.ReadErrorsTotal; writeErr = $r.WriteErrorsTotal } }
$m = Get-CimInstance Win32_PhysicalMemory | ForEach-Object {
  [pscustomobject]@{ maker = [string]$_.Manufacturer; part = ([string]$_.PartNumber).Trim(); size = [int64]$_.Capacity; rated = [int]$_.Speed; now = [int]$_.ConfiguredClockSpeed; type = [int]$_.SMBIOSMemoryType } }
@{ disks = @($d); ram = @($m) } | ConvertTo-Json -Depth 4 -Compress`

// Health reads drive wear and the memory speed.
func Health() (HealthReport, error) {
	out, err := winsys.RunHidden(60*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", healthPS)
	if err != nil {
		return HealthReport{}, err
	}
	return ParseHealth(bytes.TrimSpace(bytes.TrimPrefix(out, []byte("\xef\xbb\xbf"))))
}
