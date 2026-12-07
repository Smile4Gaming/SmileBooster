package booster

import (
	"gamebooster/internal/i18n"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/proc"
)

// MemReport is the result of freeing RAM.
type MemReport struct {
	OK      bool    `json:"ok"`
	Message string  `json:"message"`
	FreedMB float64 `json:"freed_mb"`
	FreeMB  float64 `json:"free_mb"`
	Trimmed int     `json:"trimmed"`
}

// Platform holds the operating-system functions the controller needs, so the
// logic can be tested anywhere.
type Platform struct {
	VisibleWindowPIDs func() map[uint32]bool
	FullscreenPID     func() uint32
	FreeMemory        func(exclude map[uint32]bool, trim bool) MemReport
	ShouldAutoPurge   func(standbyMB, freeMB float64) bool
	PurgeStandby      func() (bool, string)
	PowerActive       func() string
	PowerEnsureHigh   func(known string) string
	PowerSet          func(guid string) bool
	HighPerfGUID      string
}

// State is what the UI shows.
type State struct {
	Active    bool              `json:"active"`
	Manual    bool              `json:"manual"`
	Games     map[uint32]string `json:"-"`
	GameNames []string          `json:"games"`
	Suspended int               `json:"suspended"`
	Since     int64             `json:"since"`
	FreedMB   float64           `json:"freed_mb"`
	Failed    []string          `json:"failed"`
	Resumed   int               `json:"resumed"`
}

// Controller runs game mode.
type Controller struct {
	mu        sync.Mutex
	store     *config.Store
	plat      Platform
	Suspender *Suspender
	OnChange  func(State)

	active, manual bool
	games          map[uint32]string
	miss           int
	prevScheme     string
	lastPurge      time.Time
	boosted        map[uint32]bool
	lowered        map[uint32]bool // background apps we moved to below-normal priority
	since          time.Time
	freedMB        float64
	failed         []string
	resumed        int
}

func NewController(store *config.Store, plat Platform, dataDir string) *Controller {
	return &Controller{
		store:     store,
		plat:      plat,
		Suspender: NewSuspender(filepath.Join(dataDir, "suspended.json")),
		games:     map[uint32]string{},
		boosted:   map[uint32]bool{},
	}
}

func (c *Controller) stateLocked() State {
	names := map[string]bool{}
	games := map[uint32]string{}
	for pid, n := range c.games {
		names[n] = true
		games[pid] = n
	}
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	sort.Strings(list)
	var since int64
	if c.active {
		since = c.since.Unix()
	}
	return State{Active: c.active, Manual: c.manual, Games: games, GameNames: list,
		Suspended: c.Suspender.Count(), Since: since, FreedMB: c.freedMB,
		Failed: append([]string(nil), c.failed...), Resumed: c.resumed}
}

// State returns a copy of the current state.
func (c *Controller) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stateLocked()
}

func (c *Controller) emit(st State) {
	if c.OnChange != nil {
		c.OnChange(st)
	}
}

// Detect returns the games running right now.
func (c *Controller) Detect(snap proc.Snapshot) map[uint32]string {
	s := c.store.Get()
	manual := config.NameSet(s.Games)
	games := map[uint32]string{}
	candidates := map[uint32]string{}
	for _, p := range snap {
		if p.Name == "" {
			continue
		}
		if manual[p.Name] {
			games[p.PID] = p.Name
		} else if s.AutoDetectLibraryGames && InLibrary(p.Exe) && LooksLikeGameExe(p.Name) {
			candidates[p.PID] = p.Name
		}
	}
	if len(candidates) > 0 {
		if s.RequireWindowForLibrary && c.plat.VisibleWindowPIDs != nil {
			windowed := c.plat.VisibleWindowPIDs()
			for pid, n := range candidates {
				if windowed[pid] {
					games[pid] = n
				}
			}
		} else {
			for pid, n := range candidates {
				games[pid] = n
			}
		}
	}
	if s.DetectFullscreen && c.plat.FullscreenPID != nil {
		if pid := c.plat.FullscreenPID(); pid != 0 {
			if _, ok := games[pid]; !ok {
				for _, p := range snap {
					if p.PID == pid {
						if p.Name != "" && !FullscreenIgnore[p.Name] && !IsProtected(p.Name) {
							games[pid] = p.Name
						}
						break
					}
				}
			}
		}
	}
	return games
}

func (c *Controller) exclusions(snap proc.Snapshot) map[uint32]bool {
	pids := make([]uint32, 0, len(c.games)+1)
	for pid := range c.games {
		pids = append(pids, pid)
	}
	pids = append(pids, proc.Self())
	return snap.Tree(pids)
}

func (c *Controller) suspendSelected(snap proc.Snapshot) (int, []string) {
	names := config.NameSet(c.store.Get().SuspendList)
	for _, g := range c.games { // never freeze the game itself
		delete(names, g)
	}
	if len(names) == 0 {
		return 0, nil
	}
	if snap == nil {
		snap = proc.List()
	}
	return c.Suspender.SuspendNames(names, c.exclusions(snap), snap)
}

// keepPriority are apps whose speed matters during a stream: never lowered.
var keepPriority = map[string]bool{
	"obs64.exe": true, "obs32.exe": true, "obs.exe": true, "streamlabs obs.exe": true, "streamlabs desktop.exe": true,
	"discord.exe": true, "streamdeck.exe": true, "goxlr app.exe": true, "goxlrapp.exe": true, "tc-helicon goxlr app.exe": true,
	"smilebooster.exe": true, "ffmpeg.exe": true, "msi.centralserver.exe": true, "msi center.exe": true, "nvidia app.exe": true,
	"nvcontainer.exe": true, "explorer.exe": true, "voicemeeter.exe": true, "voicemeeterpro.exe": true, "voicemeeter8x64.exe": true,
}

// lowerBackground gives the programs open beside the game a lower priority,
// so Windows hands the game the processor first. They keep running (unlike
// freezing) and go back to normal when the game closes. The game itself and
// streaming apps are never touched.
func (c *Controller) lowerBackground(snap proc.Snapshot) {
	if !c.store.Get().BackgroundLowPriority || c.plat.VisibleWindowPIDs == nil {
		return
	}
	if c.lowered == nil {
		c.lowered = map[uint32]bool{}
	}
	windowed := c.plat.VisibleWindowPIDs()
	n := 0
	for _, p := range snap {
		if !windowed[p.PID] || c.games[p.PID] != "" || keepPriority[p.Name] || IsProtected(p.Name) || p.PID == proc.Self() || c.lowered[p.PID] {
			continue
		}
		isGame := false
		for _, g := range c.games {
			isGame = isGame || g == p.Name
		}
		if !isGame && proc.LowerIfNormal(p.PID) {
			c.lowered[p.PID] = true
			n++
		}
	}
	if n > 0 {
		config.Logf(i18n.T("أولوية أقل لـ %d برنامج بالخلفية عشان اللعبة تاخذ المعالج أول"), n)
	}
}

func (c *Controller) restoreBackground() {
	for pid := range c.lowered {
		proc.RestoreIfLowered(pid)
	}
	c.lowered = map[uint32]bool{}
}

func (c *Controller) boostPriority() {
	if !c.store.Get().GamePriorityHigh {
		return
	}
	for pid := range c.games {
		if !c.boosted[pid] && proc.SetHighPriority(pid) == nil {
			c.boosted[pid] = true
		}
	}
}

// Activate turns game mode on.
func (c *Controller) Activate(games map[uint32]string, manual bool) State {
	c.mu.Lock()
	st, changed := c.activateLocked(games, manual, nil)
	c.mu.Unlock()
	if changed {
		c.emit(st)
	}
	return st
}

func (c *Controller) activateLocked(games map[uint32]string, manual bool, snap proc.Snapshot) (State, bool) {
	if c.active {
		if manual {
			c.manual = true
		}
		return c.stateLocked(), false
	}
	s := c.store.Get()
	c.active, c.manual = true, manual
	c.games = map[uint32]string{}
	for pid, n := range games {
		c.games[pid] = n
	}
	c.miss = 0
	c.since = time.Now()
	c.freedMB, c.failed, c.resumed = 0, nil, 0
	label := i18n.T("يدوي")
	if len(games) > 0 {
		set := map[string]bool{}
		for _, n := range games {
			set[n] = true
		}
		names := make([]string, 0, len(set))
		for n := range set {
			names = append(names, n)
		}
		sort.Strings(names)
		label = strings.Join(names, i18n.T("، "))
	}
	config.Logf(i18n.T("▶ تفعيل وضع اللعب (%s)"), label)
	if snap == nil {
		snap = proc.List()
	}
	count, failed := c.suspendSelected(snap)
	c.failed = failed
	if count > 0 {
		config.Logf(i18n.T("تم إيقاف %d عملية مؤقتاً"), count)
	}
	if len(failed) > 0 {
		config.Logf(i18n.T("تعذر إيقاف: %s"), strings.Join(failed, i18n.T("، ")))
	}
	if s.PurgeStandbyOnStart && c.plat.FreeMemory != nil {
		r := c.plat.FreeMemory(c.exclusions(snap), s.TrimBackgroundOnStart)
		c.freedMB = r.FreedMB
		c.lastPurge = time.Now()
	}
	if s.PowerPlanSwitch && c.plat.PowerActive != nil {
		c.prevScheme = c.plat.PowerActive()
		hp := c.plat.PowerEnsureHigh(s.HPSchemeGUID)
		if hp != "" && hp != c.plat.HighPerfGUID && hp != s.HPSchemeGUID {
			c.store.Update(func(x *config.Settings) { x.HPSchemeGUID = hp })
		}
		if hp != "" && hp != c.prevScheme && c.plat.PowerSet(hp) {
			config.Logf("%s", i18n.T("خطة الطاقة: أداء عالي (بترجع بعد اللعب)"))
		} else {
			c.prevScheme = ""
		}
	}
	c.boostPriority()
	c.lowerBackground(snap)
	return c.stateLocked(), true
}

// Deactivate turns game mode off and resumes everything.
func (c *Controller) Deactivate() State {
	c.mu.Lock()
	st, changed := c.deactivateLocked()
	c.mu.Unlock()
	if changed {
		c.emit(st)
	}
	return st
}

func (c *Controller) deactivateLocked() (State, bool) {
	if !c.active {
		return c.stateLocked(), false
	}
	resumed := c.Suspender.ResumeAll()
	c.restoreBackground()
	if c.prevScheme != "" && c.plat.PowerSet != nil {
		c.plat.PowerSet(c.prevScheme)
		config.Logf("%s", i18n.T("خطة الطاقة رجعت مثل ما كانت"))
		c.prevScheme = ""
	}
	mins := time.Since(c.since).Minutes()
	config.Logf(i18n.T("■ إيقاف وضع اللعب — رجعت %d عملية | مدة اللعب %.0f دقيقة"), resumed, mins)
	c.active, c.manual = false, false
	c.games = map[uint32]string{}
	c.boosted = map[uint32]bool{}
	c.resumed = resumed
	c.failed = nil
	return c.stateLocked(), true
}

// Toggle switches game mode on (manually) or off.
func (c *Controller) Toggle() State {
	c.mu.Lock()
	var st State
	var changed bool
	if c.active {
		st, changed = c.deactivateLocked()
	} else {
		snap := proc.List()
		st, changed = c.activateLocked(c.Detect(snap), true, snap)
	}
	c.mu.Unlock()
	if changed {
		c.emit(st)
	}
	return st
}

// SetSuspendChoice is called when the user ticks/unticks an app. It applies at once.
func (c *Controller) SetSuspendChoice(name string, on bool) {
	name = proc.Norm(name)
	c.store.SetName("suspend", name, on)
	c.mu.Lock()
	if !c.active {
		c.mu.Unlock()
		return
	}
	if on {
		isGame := false
		for _, g := range c.games {
			if g == name {
				isGame = true
			}
		}
		if !isGame {
			snap := proc.List()
			c.Suspender.SuspendNames(map[string]bool{name: true}, c.exclusions(snap), snap)
		}
	} else {
		c.Suspender.ResumeNames(map[string]bool{name: true})
	}
	st := c.stateLocked()
	c.mu.Unlock()
	c.emit(st)
}

// Tick is called every few seconds by the watcher.
func (c *Controller) Tick() {
	c.mu.Lock()
	s := c.store.Get()
	snap := proc.List()
	var games map[uint32]string
	if s.AutoBoost || c.active {
		games = c.Detect(snap)
	}
	var st State
	changed := false
	switch {
	case len(games) > 0 && !c.active && s.AutoBoost:
		st, changed = c.activateLocked(games, false, snap)
	case c.active:
		if len(games) > 0 {
			c.miss = 0
			if !samePIDs(games, c.games) {
				c.games = games
				changed = true
			}
		} else if !c.manual {
			c.miss++
			if c.miss >= s.DeactivateGraceTicks {
				st, changed = c.deactivateLocked()
				c.mu.Unlock()
				if changed {
					c.emit(st)
				}
				return
			}
		}
		// apps that started (or re-spawned) after the game started
		if n, _ := c.suspendSelected(snap); n > 0 {
			changed = true
		}
		c.Suspender.ForgetDead()
		c.boostPriority()
		// ISLC-style automatic standby purge while playing
		if s.AutoPurgeEnabled && c.plat.ShouldAutoPurge != nil &&
			time.Since(c.lastPurge).Seconds() > s.AutoPurgeCooldownSec &&
			c.plat.ShouldAutoPurge(s.AutoPurgeStandbyMB, s.AutoPurgeFreeMB) {
			_, msg := c.plat.PurgeStandby()
			c.lastPurge = time.Now()
			config.Logf(i18n.T("تفضية تلقائية للـ Standby: %s"), msg)
		}
		st = c.stateLocked()
	}
	c.mu.Unlock()
	if changed {
		c.emit(st)
	}
}

// Shutdown always resumes everything (called on exit).
func (c *Controller) Shutdown() {
	c.Deactivate()
	c.Suspender.ResumeAll()
}

func samePIDs(a, b map[uint32]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

// Watch runs Tick until stop is closed.
func (c *Controller) Watch(stop <-chan struct{}) {
	for {
		func() {
			defer func() { _ = recover() }()
			c.Tick()
		}()
		interval := time.Duration(c.store.Get().PollIntervalSec * float64(time.Second))
		if interval < time.Second {
			interval = time.Second
		}
		select {
		case <-stop:
			return
		case <-time.After(interval):
		}
	}
}
