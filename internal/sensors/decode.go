package sensors

import (
	"strconv"
	"strings"
)

// Register decoding shared by the Windows readers (kept separate so it can be tested anywhere).

const (
	amdRangeSelMask = 0x80000
	amdTjSelMask    = 0x30000
	amdCCDValid     = 0x800
)

// cpuInfo is parsed from the registry: "AMD64 Family 25 Model 33 Stepping 2".
type cpuInfo struct {
	name, vendor  string
	family, model int
}

func parseIdentifier(name, vendor, ident string) cpuInfo {
	ci := cpuInfo{name: name, vendor: vendor}
	f := strings.Fields(ident)
	for i := 0; i+1 < len(f); i++ {
		switch strings.ToLower(f[i]) {
		case "family":
			ci.family, _ = strconv.Atoi(f[i+1])
		case "model":
			ci.model, _ = strconv.Atoi(f[i+1])
		}
	}
	return ci
}

// intelTemp decodes IA32_(PACKAGE_)THERM_STATUS: TjMax minus the digital readout.
func intelTemp(eax uint32, tjMax float64) (float64, bool) {
	if eax&0x80000000 == 0 {
		return 0, false
	}
	return tjMax - float64((eax>>16)&0x7F), true
}

// intelTjMax decodes IA32_TEMPERATURE_TARGET (falls back to 100 °C).
func intelTjMax(eax uint32) float64 {
	t := float64((eax >> 16) & 0xFF)
	if t >= 60 && t <= 130 {
		return t
	}
	return 100
}

// amdTctlOffset is the Tctl -> Tdie offset of a few early Ryzen models (Linux k10temp table).
func amdTctlOffset(name string) float64 {
	switch {
	case strings.Contains(name, "1600X"), strings.Contains(name, "1700X"), strings.Contains(name, "1800X"):
		return -20
	case strings.Contains(name, "Threadripper 19"), strings.Contains(name, "Threadripper 29"):
		return -27
	case strings.Contains(name, "2700X"):
		return -10
	}
	return 0
}

// amdTctl decodes THM_TCON_CUR_TMP (SMN 0x59800) of Ryzen CPUs.
func amdTctl(raw uint32, offset float64) (float64, string) {
	t := float64(raw>>21) * 0.125
	if raw&amdRangeSelMask != 0 || raw&amdTjSelMask == amdTjSelMask {
		t -= 49
	}
	if offset < 0 {
		return t + offset, "Tdie"
	}
	return t, "Tctl/Tdie"
}

// amdCCD decodes one per-CCD temperature register.
func amdCCD(raw uint32, turin bool) (float64, bool) {
	present := raw&0xFFF > 0
	if turin {
		present = raw&amdCCDValid != 0
	}
	t := (float64(raw&0xFFF)*125 - 305000) * 0.001
	return t, present && t > 0 && t < 125
}

// amdK10Temp decodes the reported temperature control register of AMD family 10h-16h.
func amdK10Temp(v uint32, family, model int) float64 {
	mask := uint32(0x7FF)
	if family == 0x15 && model <= 0x0F {
		mask = 0x7FC
	}
	t := float64((v>>21)&mask) / 8
	if (family == 0x15 || family == 0x16) && v&0x30000 == 0x30000 {
		t -= 49
	}
	return t
}
