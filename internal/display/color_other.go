//go:build !windows

package display

import "gamebooster/internal/config"

// Screen is one monitor (Windows only).
type Screen struct {
	Device, Name      string
	Number            int
	Primary, Vibrance bool
}

func Screens() []Screen                                { return nil }
func Apply(device string, c config.ColorAdjust) error  { return nil }
func Matches(device string, c config.ColorAdjust) bool { return true }
func InstallProfile(device, name string, r Ramp) error { return nil }
func UseProfile(device, name string, all []string)     {}
func RemoveProfile(device, name string)                {}
func AllowFullRange()                                  {}
func ApplyRamp(device string, r Ramp) error            { return nil }
func RampMatches(device string, r Ramp) bool           { return true }
func ListProfiles(device string) []ICCInfo             { return nil }
func ReadProfile(file string) (ICCInfo, bool)          { return ICCInfo{}, false }
func OpenColorManagement() error                       { return nil }
