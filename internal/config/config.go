// Package config stores the user's settings (JSON in %APPDATA%\SmileBooster) and the log.
package config

import (
	"encoding/json"
	"fmt"
	"gamebooster/internal/hotkey"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const AppName = "SmileBooster"
const AppTitle = "Smile Booster"
const Version = "3.1.0"

// LegacyAppName is the old name (Game Booster 2.0); its settings are moved over once.
const LegacyAppName = "GameBooster"

// Dir returns %APPDATA%\SmileBooster (created if missing). The first time, the
// settings and game list of the old "Game Booster" are copied over.
func Dir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	dir := filepath.Join(base, AppName)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		_ = os.MkdirAll(dir, 0o755)
		old := filepath.Join(base, LegacyAppName, "settings.json")
		if data, err := os.ReadFile(old); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "settings.json"), data, 0o644)
		}
	}
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

// LegacyDir is the old %APPDATA%\GameBooster folder (may not exist).
func LegacyDir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, LegacyAppName)
}

// Settings is everything the user can change. JSON names are stable.
type Settings struct {
	SuspendList         []string `json:"suspend_list"`
	ShowSystemProcesses bool     `json:"show_system_processes"`

	Games                   []string `json:"games"`
	AutoBoost               bool     `json:"auto_boost"`
	AutoDetectLibraryGames  bool     `json:"auto_detect_library_games"`
	RequireWindowForLibrary bool     `json:"require_window_for_library"`
	DetectFullscreen        bool     `json:"detect_fullscreen"`
	DeactivateGraceTicks    int      `json:"deactivate_grace_ticks"`
	PollIntervalSec         float64  `json:"poll_interval_sec"`

	PurgeStandbyOnStart   bool    `json:"purge_standby_on_start"`
	TrimBackgroundOnStart bool    `json:"trim_background_on_start"`
	AutoPurgeEnabled      bool    `json:"auto_purge_enabled"`
	AutoPurgeStandbyMB    float64 `json:"auto_purge_standby_mb"`
	AutoPurgeFreeMB       float64 `json:"auto_purge_free_mb"`
	AutoPurgeCooldownSec  float64 `json:"auto_purge_cooldown_sec"`

	PowerPlanSwitch  bool   `json:"power_plan_switch"`
	HPSchemeGUID     string `json:"hp_scheme_guid"`
	GamePriorityHigh bool   `json:"game_priority_high"`
	// background apps get below-normal priority while a game runs
	BackgroundLowPriority bool `json:"background_low_priority"`

	CleanMinAgeHours float64  `json:"clean_min_age_hours"`
	CleanSelected    []string `json:"clean_selected"`

	ShowConsole bool `json:"show_console"`

	OverlayEnabled      bool    `json:"overlay_enabled"`
	OverlayMode         string  `json:"overlay_mode"`  // game | always
	OverlayLayer        string  `json:"overlay_layer"` // top | bottom | normal
	OverlayClickThrough bool    `json:"overlay_click_through"`
	OverlayLocked       bool    `json:"overlay_locked"`
	OverlayOpacity      float64 `json:"overlay_opacity"`
	OverlayScale        float64 `json:"overlay_scale"`
	OverlayX            int     `json:"overlay_x"`
	OverlayY            int     `json:"overlay_y"`
	OverlayShowLoad     bool    `json:"overlay_show_load"`
	OverlayShowRAM      bool    `json:"overlay_show_ram"`
	OverlayShowFPS      bool    `json:"overlay_show_fps"`
	OverlayHorizontal   bool    `json:"overlay_horizontal"`

	TempWarnCPU       float64 `json:"temp_warn_cpu"`
	TempHotCPU        float64 `json:"temp_hot_cpu"`
	TempWarnGPU       float64 `json:"temp_warn_gpu"`
	TempHotGPU        float64 `json:"temp_hot_gpu"`
	CPUSensor         string  `json:"cpu_sensor"` // "" auto | package | cores
	SensorIntervalSec float64 `json:"sensor_interval_sec"`

	Rec RecSettings `json:"rec"` // game recording

	// Screen colours (like the NVIDIA control panel), saved as profiles.
	ColorProfiles []ColorProfile    `json:"color_profiles"`
	ColorActive   map[string]string `json:"color_active"` // screen (\\.\DISPLAYn) -> profile chosen by the user ("" = normal)
	ColorGames    map[string]string `json:"color_games"`  // game exe -> profile used while it runs

	HotkeysEnabled bool   `json:"hotkeys_enabled"`
	RecHotkey      string `json:"rec_hotkey"`    // start/stop recording, e.g. "Ctrl+Alt+R"
	MarkerHotkey   string `json:"marker_hotkey"` // marker while recording
	MinimizeToTray bool   `json:"minimize_to_tray"`
	Lang           string `json:"lang"` // "en" (default) or "ar"
	StartMinimized bool   `json:"start_minimized"`
	// updates from GitHub: off switch, the version already announced, and the
	// version an update was started for (checked at the next start)
	UpdateCheckOff bool   `json:"update_check_off,omitempty"`
	UpdateNotified string `json:"update_notified,omitempty"`
	UpdatePending  string `json:"update_pending,omitempty"`
	UpdateAuto     bool   `json:"update_auto,omitempty"` // install new versions by itself (when not playing or recording)
	// NVIDIA driver alert: off switch, the version already announced or hidden,
	// and NVIDIA's ids for this card (looked up once)
	NvCheckOff  bool           `json:"nv_check_off,omitempty"`
	NvNotified  string         `json:"nv_notified,omitempty"`
	NvDismissed string         `json:"nv_dismissed,omitempty"`
	NvPSID      int            `json:"nv_psid,omitempty"`
	NvPFID      int            `json:"nv_pfid,omitempty"`
	Maint       MaintSettings  `json:"maint"`
	Clips       ClipSettings   `json:"clips"`
	ScreenTr    ScreenTr       `json:"screen_tr"`
	Replay      ReplaySettings `json:"replay"`
	Notify      bool           `json:"notify"`
	PawnIOAsked bool           `json:"pawnio_asked"`
	// The window: "simple" shows the main pages and options, "advanced" all;
	// the side-menu groups folded shut; 1 once the first-run guide is done or
	// skipped (people who used the program before it came count as done).
	UIMode    string   `json:"ui_mode"`
	NavClosed []string `json:"nav_closed"`
	Setup     int      `json:"setup"`
	TipsOff   []string `json:"tips_off"` // home-page tips the user closed

	// AutoAddGames adds games installed later to "My games" by itself.
	// GamesSeen are the games already found once (added or not): a game the
	// user took off the list, or left unticked in the guide, isn't added again.
	AutoAddGames bool     `json:"auto_add_games"`
	GamesSeen    []string `json:"games_seen"`

	// the game library: games hidden from it, and games added by hand (exe paths)
	LibHidden []string          `json:"lib_hidden"`
	LibNames  map[string]string `json:"lib_names"` // the name to look a game up by on other sites, by its id in the library
	LibExtra  []string          `json:"lib_extra"`
	// GameFolders are folders the user keeps games in: each folder inside is a game
	GameFolders []string `json:"game_folders"`
	// StudioLang is the studio's own language: "ar" | "en" ("" = the program's)
	StudioLang string `json:"studio_lang"`
	// CapModel is the captions model for Arabic: "gulf" (dialect) | "normal" ("" = gulf)
	CapModel string `json:"cap_model"`
	// CapWords are names and words the captions should spell right (comma separated)
	CapWords string `json:"cap_words"`
	// CapFixes are corrections the user made (wrong word, right word), applied to new captions
	CapFixes [][2]string `json:"cap_fixes"`
	// StudioPanels are the studio's side panel widths the user dragged (0 = automatic) and whether they are locked
	StudioPanels StudioPanels `json:"studio_panels"`
	// StudioBrand is what the user typed for intros and outros: name, colours, accounts (JSON made by the studio page)
	StudioBrand string `json:"studio_brand"`
	// StudioFormats are the user's own ways of saving a video and his favourites (JSON made by the studio page)
	StudioFormats string `json:"studio_formats"`
	// StudioTitles are the video titles already given, so they don't come again (JSON made by the studio page)
	StudioTitles string `json:"studio_titles,omitempty"`
	// StudioStyles are the editing templates the user saved (JSON made by the studio page)
	StudioStyles string `json:"studio_styles,omitempty"`
	// UIScale is the size of texts and buttons: 0.9 to 1.5 (1 = normal)
	UIScale float64 `json:"ui_scale"`
	// PageUse counts how often each page is opened: the home page shows what is used most
	PageUse map[string]int `json:"page_use"`
	// StudioKeys are the studio's shortcuts the user changed (JSON made by the studio page)
	StudioKeys string `json:"studio_keys"`
	// StudioFolder is where the studio saves videos ("" = the clips' folder)
	StudioFolder string `json:"studio_folder"`
	// MontageFolders are folders whose files the Montage page shows
	MontageFolders []string `json:"montage_folders"`
	// Theme is the colours of the program and the studio (JSON made by the pages; "" = red)
	Theme string `json:"theme"`
}

// StudioPanels is the studio layout the user chose.
type StudioPanels struct {
	Rail   int  `json:"rail"`
	Insp   int  `json:"insp"`
	Locked bool `json:"locked"`
	Slim   bool `json:"slim"` // the tools list shows only its icons
	Nav    int  `json:"nav"`  // the tools list's own width (0 = automatic)
	// Open is which parts of the tools list are open: "base,auto,mine" ("" = the basics, "-" = none)
	Open string `json:"open"`
	// View is the preview's quality: "" (automatic) | "full" | "half" | "quarter"
	View string `json:"view"`
	// TL is the timeline's own height, Rows the height of each of its rows (0 / missing = automatic)
	TL   int            `json:"tl"`
	Rows map[string]int `json:"rows"`
}

// ColorAdjust is one screen colour setting. Per channel (red, green, blue):
// brightness and contrast 0-100 (50 = unchanged), gamma 0.30-2.80 (1.00 = unchanged).
// Vibrance is NVIDIA digital vibrance 50-100 (50 = unchanged).
type ColorAdjust struct {
	Brightness [3]int     `json:"brightness"`
	Contrast   [3]int     `json:"contrast"`
	Gamma      [3]float64 `json:"gamma"`
	Vibrance   int        `json:"vibrance"`
}

// NeutralColor is the "no change" setting.
func NeutralColor() ColorAdjust {
	return ColorAdjust{Brightness: [3]int{50, 50, 50}, Contrast: [3]int{50, 50, 50}, Gamma: [3]float64{1, 1, 1}, Vibrance: 50}
}

// Clamp keeps every value in its range.
func (c ColorAdjust) Clamp() ColorAdjust {
	for i := 0; i < 3; i++ {
		c.Brightness[i] = min(100, max(0, c.Brightness[i]))
		c.Contrast[i] = min(100, max(0, c.Contrast[i]))
		if c.Gamma[i] == 0 {
			c.Gamma[i] = 1
		}
		c.Gamma[i] = min(2.8, max(0.3, c.Gamma[i]))
	}
	if c.Vibrance == 0 {
		c.Vibrance = 50
	}
	c.Vibrance = min(100, max(50, c.Vibrance))
	return c
}

// IsNeutral reports whether the setting changes nothing.
func (c ColorAdjust) IsNeutral() bool { return c.Clamp() == NeutralColor() }

// ColorProfile is a saved colour setting for one screen.
type ColorProfile struct {
	Name    string      `json:"name"`
	Monitor string      `json:"monitor"` // \\.\DISPLAYn
	Model   string      `json:"model"`   // the screen's own name, e.g. TM28EUI (for display)
	Adjust  ColorAdjust `json:"adjust"`
	// A profile taken from Windows Color Management: its file in Windows' colour
	// folder, and its calibration curve (768 values: red, green, blue) if it has one.
	ICC  string   `json:"icc,omitempty"`
	Ramp []uint16 `json:"ramp,omitempty"`
	// Linked: the file was already linked to the screen before it was added, so
	// "normal colours" leaves it linked (that is how Windows had it).
	Linked bool `json:"linked,omitempty"`
}

// ColorProfileByName finds a saved profile (case-insensitive).
func (s *Settings) ColorProfileByName(name string) (ColorProfile, bool) {
	for _, p := range s.ColorProfiles {
		if strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(name)) {
			return p, true
		}
	}
	return ColorProfile{}, false
}

// RecTrack is one audio source recorded into its own track.
//
//	Kind "app"    = one program and its child processes (Target = exe name, e.g. discord.exe)
//	Kind "allbut" = everything the PC plays except one program (Target = exe name)
//	Kind "output" = everything played on one output device (Target = device id, "" = default)
//	Kind "input"  = a microphone / input device (Target = device id, "" = default)
type RecTrack struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Volume *int   `json:"volume,omitempty"` // percent, 0..200 (nil = 100)
}

// Gain is the track's volume as a factor (1 = as captured).
func (t RecTrack) Gain() float32 {
	if t.Volume == nil {
		return 1
	}
	return float32(*t.Volume) / 100
}

// RecSettings are the recording options.
type RecSettings struct {
	ByGame  bool       `json:"by_game"` // a folder for every game inside it
	Folder  string     `json:"folder"`  // where recordings are saved ("" = ask the user)
	Monitor string     `json:"monitor"` // display device name, e.g. \\.\DISPLAY1 ("" = main screen)
	FPS     int        `json:"fps"`
	Height  int        `json:"height"`  // output height, 0 = same as the screen
	Quality string     `json:"quality"` // high | balanced | small
	Codec   string     `json:"codec"`   // hevc | h264 | av1
	Cursor  bool       `json:"cursor"`
	Mix     bool       `json:"mix"` // first track = all sources mixed (CapCut/TikTok read only the first)
	Tracks  []RecTrack `json:"tracks"`
	Duck    int        `json:"duck"` // lower game/music by this % while the mic talks (0 = off)
	Cam     RecCam     `json:"cam"`
}

// RecCam is the webcam placed on recordings.
type RecCam struct {
	Device string `json:"device"` // DirectShow camera name ("" = no camera)
	Pos    string `json:"pos"`    // tl | tr | bl | br | ml | mr
	Size   int    `json:"size"`   // % of the picture's width
}

// DefaultRec is the factory recording setup: game sound (everything except
// Discord), the microphone and Discord, each on its own track, plus a mix.
func DefaultRec() RecSettings {
	return RecSettings{FPS: 60, Quality: "balanced", Codec: "hevc", Cursor: true, Mix: true,
		Tracks: []RecTrack{
			{Name: "Game", Kind: "allbut", Target: "discord.exe"},
			{Name: "Mic", Kind: "input"},
			{Name: "Discord", Kind: "app", Target: "discord.exe"},
		}}
}

func (r *RecSettings) normalize() {
	switch r.FPS {
	case 30, 60, 120:
	default:
		r.FPS = 60
	}
	switch r.Height {
	case 0, 720, 1080, 1440, 2160:
	default:
		r.Height = 0
	}
	switch r.Quality {
	case "high", "balanced", "small":
	default:
		r.Quality = "balanced"
	}
	switch r.Codec {
	case "hevc", "h264", "av1":
	default:
		r.Codec = "hevc"
	}
	r.Duck = min(max(r.Duck, 0), 80)
	switch r.Cam.Pos {
	case "tl", "tr", "bl", "br", "ml", "mr":
	default:
		r.Cam.Pos = "br"
	}
	if r.Cam.Size == 0 {
		r.Cam.Size = 22
	}
	r.Cam.Size = min(max(r.Cam.Size, 12), 40)
	var t []RecTrack
	for _, k := range r.Tracks {
		k.Name = strings.TrimSpace(k.Name)
		k.Target = strings.TrimSpace(k.Target)
		switch k.Kind {
		case "app", "allbut":
			k.Target = strings.ToLower(k.Target)
			if k.Target == "" {
				continue
			}
		case "output", "input":
		default:
			continue
		}
		if k.Name == "" {
			k.Name = fmt.Sprintf("Track %d", len(t)+1)
		}
		if k.Volume != nil {
			v := min(max(*k.Volume, 0), 200)
			k.Volume = &v
		}
		if len(t) < 5 { // a mix plus up to 5 sources keeps files friendly for editors
			t = append(t, k)
		}
	}
	r.Tracks = t
}

// Defaults returns the factory settings. hasBattery turns the power-plan switch off on laptops.
func Defaults(hasBattery bool) Settings {
	return Settings{
		SuspendList:             []string{},
		Games:                   []string{},
		AutoAddGames:            true,
		AutoBoost:               true,
		AutoDetectLibraryGames:  true,
		RequireWindowForLibrary: true,
		DeactivateGraceTicks:    3,
		PollIntervalSec:         2,
		PurgeStandbyOnStart:     true,
		AutoPurgeEnabled:        true,
		AutoPurgeStandbyMB:      1024,
		AutoPurgeFreeMB:         1024,
		AutoPurgeCooldownSec:    30,
		PowerPlanSwitch:         !hasBattery,
		BackgroundLowPriority:   true,
		CleanMinAgeHours:        1,
		CleanSelected:           []string{"user_temp", "all_users_temp", "windows_temp", "crash_reports"},
		OverlayEnabled:          true,
		OverlayMode:             "game",
		OverlayLayer:            "top",
		OverlayOpacity:          0.88,
		OverlayScale:            1.0,
		UIScale:                 1,
		OverlayX:                40,
		OverlayY:                40,
		OverlayShowLoad:         true,
		OverlayShowRAM:          true,
		OverlayShowFPS:          true,
		TempWarnCPU:             80,
		TempHotCPU:              90,
		TempWarnGPU:             78,
		TempHotGPU:              87,
		SensorIntervalSec:       1,
		Rec:                     DefaultRec(),
		Maint:                   MaintSettings{Days: []int{5}, Time: "04:00", Tasks: []string{"clean", "guard", "network"}},
		Clips:                   ClipSettings{Level: 2, Marks: true, ShotKey: true, ShotHotkey: "Ctrl+Alt+P"},
		ScreenTr:                ScreenTr{Hotkey: "Ctrl+Alt+T"},
		Replay:                  ReplaySettings{Seconds: 60, UseHotkey: true, Hotkey: "Ctrl+Alt+S", Sensitivity: 2},
		HotkeysEnabled:          true,
		MinimizeToTray:          true,
		Notify:                  true,
	}
}

// Store is a thread-safe holder of Settings that saves to disk.
type Store struct {
	mu   sync.RWMutex
	path string
	s    Settings
	seen time.Time // the file as this process last wrote or read it
	size int64
}

// Open loads settings from path (or defaults when missing/broken).
// MaintSettings is the scheduled maintenance the owner sets up.
type MaintSettings struct {
	On    bool     `json:"on"`
	Days  []int    `json:"days"`           // 0 = Sunday ... 6 = Saturday
	Time  string   `json:"time"`           // "04:00"
	Tasks []string `json:"tasks"`          // clean | guard | network | apps
	Last  string   `json:"last,omitempty"` // when it last ran (RFC 3339)
}

// ScreenTr is the shortcut that shows the game's screen in Arabic.
type ScreenTr struct {
	On     bool   `json:"on"`
	Hotkey string `json:"hotkey"`
}

// ClipSettings is what the program catches by itself while a game runs, and the
// screenshot shortcut.
type ClipSettings struct {
	Auto       bool   `json:"auto"`  // save strong moments by themselves
	Level      int    `json:"level"` // 1 only the strongest .. 3 many
	Marks      bool   `json:"marks"` // mark strong moments in normal recordings
	ShotKey    bool   `json:"shot_key"`
	ShotHotkey string `json:"shot_hotkey"`
}

func (c *ClipSettings) normalize() {
	c.Level = min(max(c.Level, 1), 3)
	if c.ShotHotkey == "" {
		c.ShotHotkey = "Ctrl+Alt+P"
	}
}

// ReplaySettings is instant replay: a rolling buffer of the last seconds that
// is saved when the owner says his word, presses a shortcut or a Stream Deck key.
type ReplaySettings struct {
	On          bool   `json:"on"`
	Seconds     int    `json:"seconds"`      // 30 | 60 | 120 | 300, or any length the owner types (10 s .. 60 min)
	OutsideGame bool   `json:"outside_game"` // keep it running outside games too
	UseHotkey   bool   `json:"use_hotkey"`
	Hotkey      string `json:"hotkey"`
	Voice       bool   `json:"voice"`       // the word he taught it (voice.json)
	Sensitivity int    `json:"sensitivity"` // 1 strict .. 3 loose
}

func (r *ReplaySettings) normalize() {
	switch {
	case r.Seconds <= 0:
		r.Seconds = 60
	case r.Seconds < 10:
		r.Seconds = 10
	case r.Seconds > 3600:
		r.Seconds = 3600
	}
	if r.Sensitivity < 1 || r.Sensitivity > 3 {
		r.Sensitivity = 2
	}
	if hotkey.Normalize(r.Hotkey) == "" {
		r.Hotkey = "Ctrl+Alt+S"
	}
	r.Hotkey = hotkey.Normalize(r.Hotkey)
}

// SavedLang returns the language saved in settings.json in dir ("en" when none):
// the uninstaller and the installer use it before any window opens.
func SavedLang(dir string) string {
	var v struct {
		Lang string `json:"lang"`
	}
	if data, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		_ = json.Unmarshal(data, &v)
	}
	if v.Lang == "ar" {
		return "ar"
	}
	return "en"
}

func Open(path string, defaults Settings) *Store {
	st := &Store{path: path, s: defaults}
	if data, err := os.ReadFile(path); err == nil {
		loaded := defaults
		if json.Unmarshal(data, &loaded) == nil {
			st.s = loaded
			if st.s.Setup == 0 { // used the program before the first-run guide: no guide, everything shown as before
				st.s.Setup = 1
				if st.s.UIMode == "" {
					st.s.UIMode = "advanced"
				}
			}
		}
	}
	st.s.normalize()
	return st
}

func (s *Settings) normalize() {
	if s.Maint.Time == "" {
		s.Maint.Time = "04:00"
	}
	if s.Maint.Days == nil {
		s.Maint.Days = []int{5}
	}
	if s.Maint.Tasks == nil {
		s.Maint.Tasks = []string{"clean", "guard", "network"}
	}
	if s.Lang != "ar" {
		s.Lang = "en"
	}
	if s.UIMode != "advanced" {
		s.UIMode = "simple"
	}
	if s.NavClosed == nil {
		s.NavClosed = []string{}
	}
	if s.TipsOff == nil {
		s.TipsOff = []string{}
	}
	if hotkey.Normalize(s.RecHotkey) == "" {
		s.RecHotkey = "Ctrl+Alt+R"
	}
	if hotkey.Normalize(s.MarkerHotkey) == "" {
		s.MarkerHotkey = "Ctrl+Alt+B"
	}
	s.RecHotkey, s.MarkerHotkey = hotkey.Normalize(s.RecHotkey), hotkey.Normalize(s.MarkerHotkey)
	s.Replay.normalize()
	s.Clips.normalize()
	if s.ScreenTr.Hotkey == "" {
		s.ScreenTr.Hotkey = "Ctrl+Alt+T"
	}
	if s.ColorActive == nil {
		s.ColorActive = map[string]string{}
	}
	if s.ColorGames == nil {
		s.ColorGames = map[string]string{}
	}
	for i := range s.ColorProfiles {
		s.ColorProfiles[i].Adjust = s.ColorProfiles[i].Adjust.Clamp()
	}
	lower := func(list []string) []string {
		set := map[string]bool{}
		for _, n := range list {
			n = strings.ToLower(strings.TrimSpace(n))
			if n != "" {
				set[n] = true
			}
		}
		out := make([]string, 0, len(set))
		for n := range set {
			out = append(out, n)
		}
		sort.Strings(out)
		return out
	}
	s.SuspendList = lower(s.SuspendList)
	s.Games = lower(s.Games)
	s.GamesSeen = lower(s.GamesSeen)
	if s.DeactivateGraceTicks < 1 {
		s.DeactivateGraceTicks = 3
	}
	if s.PollIntervalSec < 1 {
		s.PollIntervalSec = 2
	}
	if s.SensorIntervalSec < 0.5 {
		s.SensorIntervalSec = 1
	}
	if s.OverlayScale < 0.6 || s.OverlayScale > 2.5 {
		s.OverlayScale = 1
	}
	if s.OverlayOpacity < 0.15 || s.OverlayOpacity > 1 {
		s.OverlayOpacity = 0.88
	}
	if s.UIScale < 0.8 || s.UIScale > 1.6 {
		s.UIScale = 1
	}
	switch s.OverlayMode {
	case "game", "always":
	default:
		s.OverlayMode = "game"
	}
	switch s.OverlayLayer {
	case "top", "bottom", "normal":
	default:
		s.OverlayLayer = "top"
	}
	s.Rec.normalize()
}

// Get returns a copy of the current settings.
func (st *Store) Get() Settings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	c := st.s
	c.SuspendList = append([]string(nil), st.s.SuspendList...)
	c.Games = append([]string(nil), st.s.Games...)
	c.GamesSeen = append([]string(nil), st.s.GamesSeen...)
	c.LibNames = maps.Clone(st.s.LibNames)
	c.LibHidden = append([]string(nil), st.s.LibHidden...)
	c.LibExtra = append([]string(nil), st.s.LibExtra...)
	c.GameFolders = append([]string(nil), st.s.GameFolders...)
	c.MontageFolders = append([]string(nil), st.s.MontageFolders...)
	c.PageUse = maps.Clone(st.s.PageUse)
	c.StudioPanels.Rows = maps.Clone(st.s.StudioPanels.Rows)
	c.CleanSelected = append([]string(nil), st.s.CleanSelected...)
	c.Rec.Tracks = append([]RecTrack(nil), st.s.Rec.Tracks...)
	return c
}

// Update changes settings with fn and saves them.
// The program and the studio are two processes with this one file, so what the
// other one saved is read first: neither puts back old values over the other's.
func (st *Store) Update(fn func(s *Settings)) {
	st.mu.Lock()
	defer st.fileLock()()
	st.reload()
	fn(&st.s)
	st.s.normalize()
	data, err := json.MarshalIndent(st.s, "", "  ")
	if err == nil {
		tmp := st.path + ".tmp"
		if os.WriteFile(tmp, data, 0o644) == nil && os.Rename(tmp, st.path) == nil {
			if fi, err := os.Stat(st.path); err == nil {
				st.seen, st.size = fi.ModTime(), fi.Size()
			}
		}
	}
	st.mu.Unlock()
}

// Refresh takes in what the other process saved.
func (st *Store) Refresh() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.reload()
}

// reload reads the file when it isn't what this process last wrote or read.
func (st *Store) reload() {
	fi, err := os.Stat(st.path)
	if err != nil || (fi.ModTime().Equal(st.seen) && fi.Size() == st.size) {
		return
	}
	data, err := os.ReadFile(st.path)
	if err != nil {
		return
	}
	if !json.Valid(data) {
		return
	}
	n := mergeFresh(st.s, data) // its lists are new ones: copies handed out before stay as they were
	st.s = n
	st.s.normalize()
	st.seen, st.size = fi.ModTime(), fi.Size()
}

// mergeFresh reads the file over a copy whose lists are its own.
func mergeFresh(s Settings, data []byte) Settings {
	raw, _ := json.Marshal(s)
	var c Settings
	_ = json.Unmarshal(raw, &c)
	_ = json.Unmarshal(data, &c)
	return c
}

// fileLock keeps the other process from saving at the same moment (a lock
// left behind by a crash is taken over after two seconds).
func (st *Store) fileLock() func() {
	lock := st.path + ".lock"
	for i := 0; i < 60; i++ {
		f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return func() { _ = os.Remove(lock) }
		}
		if !os.IsExist(err) && !os.IsPermission(err) {
			break
		}
		if fi, err := os.Stat(lock); err == nil && time.Since(fi.ModTime()) > 2*time.Second {
			_ = os.Remove(lock)
			continue
		}
		time.Sleep(5 * time.Millisecond)
	}
	return func() {}
}

// Replace sets all settings at once (used by the settings page).
func (st *Store) Replace(n Settings) { st.Update(func(s *Settings) { *s = n }) }

// Path returns the settings file path (used for backup/restore).
func (st *Store) Path() string { return st.path }

// NameSet returns a lowercase set of the given list.
func NameSet(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, n := range list {
		m[strings.ToLower(n)] = true
	}
	return m
}

// SetName adds or removes a name in one of the lists ("suspend" or "games").
func (st *Store) SetName(list, name string, on bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return
	}
	st.Update(func(s *Settings) {
		target := &s.SuspendList
		if list == "games" {
			target = &s.Games
		}
		out := (*target)[:0:0]
		for _, n := range *target {
			if n != name {
				out = append(out, n)
			}
		}
		if on {
			out = append(out, name)
		}
		*target = out
	})
}

// ---------------------------------------------------------------- log

// Logger writes to a file and keeps the last lines in memory for the UI.
type Logger struct {
	mu        sync.Mutex
	file      *os.File
	path      string
	lines     []string
	listeners []func(string)
}

var Log = &Logger{}

// OpenLog opens (and rotates) the log file.
func OpenLog(dir string) {
	Log.mu.Lock()
	defer Log.mu.Unlock()
	path := filepath.Join(dir, "log.txt")
	if fi, err := os.Stat(path); err == nil && fi.Size() > 1<<20 {
		_ = os.Rename(path, filepath.Join(dir, "log.old.txt"))
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		Log.file = f
	}
	Log.path = path
}

// Path of the log file.
func (l *Logger) Path() string { return l.path }

// Printf logs one line.
func (l *Logger) Printf(format string, args ...any) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	l.mu.Lock()
	l.lines = append(l.lines, line)
	if len(l.lines) > 1500 {
		l.lines = l.lines[len(l.lines)-1000:]
	}
	if l.file != nil {
		_, _ = l.file.WriteString(time.Now().Format("2006-01-02 ") + line + "\r\n")
	}
	listeners := append([]func(string){}, l.listeners...)
	l.mu.Unlock()
	for _, fn := range listeners {
		fn(line)
	}
}

// Write lets the standard library logger write into our log.
func (l *Logger) Write(p []byte) (int, error) {
	l.Printf("%s", strings.TrimRight(string(p), "\r\n"))
	return len(p), nil
}

// Lines returns the recent log lines.
func (l *Logger) Lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

// OnLine registers a listener for new lines.
func (l *Logger) OnLine(fn func(string)) {
	l.mu.Lock()
	l.listeners = append(l.listeners, fn)
	l.mu.Unlock()
}

// Logf is a shortcut for Log.Printf.
func Logf(format string, args ...any) { Log.Printf(format, args...) }
