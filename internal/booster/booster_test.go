//go:build linux

package booster

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/proc"
)

type child struct{ pid int }

// sleeper is a tiny program built once for the tests, so they don't depend on
// how the system's sleep command is made (newer Ubuntu ships a multi-call
// coreutils binary that can't simply be copied under another name).
var sleeper string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sleeper")
	if err != nil {
		panic(err)
	}
	src := filepath.Join(dir, "main.go")
	_ = os.WriteFile(src, []byte("package main\n\nimport \"time\"\n\nfunc main() { time.Sleep(300 * time.Second) }\n"), 0o644)
	sleeper = filepath.Join(dir, "sleeper")
	cmd := exec.Command("go", "build", "-o", sleeper, src)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GO111MODULE=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(fmt.Sprintf("building the test sleeper: %v\n%s", err, out))
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// spawn starts a detached copy of the sleeper named `name` (not our child
// process, like a real app started by the user).
func spawn(t *testing.T, dir, name string) *child {
	t.Helper()
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err != nil {
		src, _ := os.Open(sleeper)
		dst, _ := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o755)
		_, _ = io.Copy(dst, src)
		src.Close()
		dst.Close()
	}
	out, err := exec.Command("sh", "-c", `"$0" >/dev/null 2>&1 & echo $!`, path).Output()
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	c := &child{pid: pid}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGCONT); _ = syscall.Kill(pid, syscall.SIGKILL) })
	time.Sleep(150 * time.Millisecond)
	if comm, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm"); err != nil {
		t.Fatalf("the test program %s did not stay running: %v", name, err)
	} else if got := strings.TrimSpace(string(comm)); got != name && !strings.HasPrefix(name, got) {
		t.Fatalf("the test program runs as %q, not %q", got, name)
	}
	return c
}

func (c *child) kill() { _ = syscall.Kill(c.pid, syscall.SIGKILL); time.Sleep(100 * time.Millisecond) }

func stopped(c *child) bool { return proc.State(uint32(c.pid)) == "T" }

func TestSuspenderAndRecovery(t *testing.T) {
	dir := t.TempDir()
	a, b := spawn(t, dir, "bgapp.exe"), spawn(t, dir, "bgapp.exe")
	other := spawn(t, dir, "other.exe")
	state := filepath.Join(dir, "s.json")
	s := NewSuspender(state)
	n, failed := s.SuspendNames(map[string]bool{"BGAPP.EXE": true}, nil, nil)
	time.Sleep(100 * time.Millisecond)
	if n != 2 || len(failed) != 0 || !stopped(a) || !stopped(b) {
		t.Fatalf("suspend: n=%d failed=%v", n, failed)
	}
	if stopped(other) {
		t.Fatal("other app was frozen")
	}
	if n2, _ := s.SuspendNames(map[string]bool{"bgapp.exe": true}, nil, nil); n2 != 0 {
		t.Fatal("double suspend")
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatal("state file missing")
	}
	// crash recovery: a fresh Suspender resumes from the file
	rec := NewSuspender(state).Recover()
	time.Sleep(100 * time.Millisecond)
	if rec != 2 || stopped(a) || stopped(b) {
		t.Fatalf("recover=%d", rec)
	}
	if _, err := os.Stat(state); err == nil {
		t.Fatal("state file should be removed")
	}
	// exclusions and protected names
	s = NewSuspender(state)
	n, _ = s.SuspendNames(map[string]bool{"bgapp.exe": true}, map[uint32]bool{uint32(a.pid): true}, nil)
	if n != 1 || stopped(a) {
		t.Fatal("excluded pid was frozen")
	}
	s.ResumeAll()
	if n, _ := s.SuspendNames(map[string]bool{"svchost.exe": true, "vgc.exe": true}, nil, nil); n != 0 {
		t.Fatal("protected frozen")
	}
	// re-used PID must not be resumed
	pid := uint32(other.pid)
	s.frozen[pid] = frozen{Name: "other.exe", CreateTime: 1}
	_ = proc.Suspend(pid)
	s.ResumeAll()
	time.Sleep(50 * time.Millisecond)
	if !stopped(other) {
		t.Fatal("re-used pid was resumed")
	}
	_ = proc.Resume(pid)
}

func TestProtectionAndDetectionHelpers(t *testing.T) {
	for _, n := range []string{"EasyAntiCheat_EOS.exe", "BEService_x64.exe", "vgc.exe", "csrss.exe", "SmileBooster.exe", "GameBooster.exe"} {
		if !IsProtected(n) {
			t.Errorf("%s should be protected", n)
		}
	}
	if IsProtected("chrome.exe") {
		t.Error("chrome should not be protected")
	}
	if !InLibrary(`D:\SteamLibrary\steamapps\common\Elden Ring\eldenring.exe`) ||
		!InLibrary(`C:\Program Files\Epic Games\Fortnite\FortniteClient-Win64-Shipping.exe`) ||
		InLibrary(`C:\Program Files\Google\Chrome\chrome.exe`) {
		t.Error("library detection")
	}
	if !LooksLikeGameExe("VALORANT-Win64-Shipping.exe") {
		t.Error("valorant should look like a game")
	}
	for _, n := range []string{"RiotClientServices.exe", "UnityCrashHandler64.exe", "FortniteLauncher.exe", "setup.exe"} {
		if LooksLikeGameExe(n) {
			t.Errorf("%s is not a game", n)
		}
	}
}

func TestControllerEndToEnd(t *testing.T) {
	dir := t.TempDir()
	store := config.Open(filepath.Join(dir, "settings.json"), config.Defaults(true))
	store.Update(func(s *config.Settings) {
		s.Games = []string{"fakegame.exe"}
		s.SuspendList = []string{"bgapp.exe"}
		s.AutoBoost = true
		s.DeactivateGraceTicks = 2
	})
	freed := 0
	plat := Platform{
		FreeMemory: func(ex map[uint32]bool, trim bool) MemReport {
			freed++
			return MemReport{OK: true, FreedMB: 500}
		},
	}
	var events []State
	c := NewController(store, plat, dir)
	c.OnChange = func(s State) { events = append(events, s) }

	bg1, bg2 := spawn(t, dir, "bgapp.exe"), spawn(t, dir, "bgapp.exe")
	c.Tick()
	if c.State().Active {
		t.Fatal("active without game")
	}
	game := spawn(t, dir, "fakegame.exe")
	c.Tick()
	time.Sleep(100 * time.Millisecond)
	st := c.State()
	if !st.Active || len(st.GameNames) != 1 || st.GameNames[0] != "fakegame.exe" {
		t.Fatalf("not active: %+v", st)
	}
	if !stopped(bg1) || !stopped(bg2) || stopped(game) {
		t.Fatal("wrong freezing on activate")
	}
	if len(events) == 0 || events[len(events)-1].Suspended != 2 || freed != 1 || st.FreedMB != 500 {
		t.Fatalf("events/freed wrong: %+v freed=%d", events, freed)
	}
	bg3 := spawn(t, dir, "bgapp.exe")
	c.Tick()
	time.Sleep(80 * time.Millisecond)
	if !stopped(bg3) {
		t.Fatal("late app not frozen")
	}
	c.SetSuspendChoice("bgapp.exe", false)
	time.Sleep(80 * time.Millisecond)
	if stopped(bg1) || stopped(bg3) {
		t.Fatal("untick should resume now")
	}
	c.SetSuspendChoice("BgApp.exe", true)
	time.Sleep(80 * time.Millisecond)
	if !stopped(bg1) {
		t.Fatal("tick should freeze now")
	}
	game.kill()
	c.Tick()
	if !c.State().Active {
		t.Fatal("grace period broken")
	}
	c.Tick()
	time.Sleep(100 * time.Millisecond)
	if c.State().Active || stopped(bg1) || stopped(bg2) || stopped(bg3) {
		t.Fatal("not restored after game closed")
	}
	if c.State().Resumed != 3 {
		t.Fatalf("resumed=%d", c.State().Resumed)
	}
	// manual mode stays on
	c.Toggle()
	time.Sleep(80 * time.Millisecond)
	if !c.State().Active || !c.State().Manual || !stopped(bg1) {
		t.Fatal("manual on")
	}
	for i := 0; i < 4; i++ {
		c.Tick()
	}
	if !c.State().Active {
		t.Fatal("manual should stay on")
	}
	c.Shutdown()
	time.Sleep(80 * time.Millisecond)
	if c.State().Active || stopped(bg1) {
		t.Fatal("shutdown must resume")
	}
	// the running game is never frozen even if it is in the suspend list
	store.Update(func(s *config.Settings) { s.SuspendList = []string{"bgapp.exe", "fakegame.exe"} })
	game2 := spawn(t, dir, "fakegame.exe")
	c.Tick()
	time.Sleep(80 * time.Millisecond)
	if !c.State().Active || stopped(game2) {
		t.Fatal("game was frozen")
	}
	c.Shutdown()
}

func TestLibraryDetectionNeedsWindow(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "steamapps", "common", "Cool Game")
	_ = os.MkdirAll(lib, 0o755)
	store := config.Open(filepath.Join(dir, "s.json"), config.Defaults(true))
	windows := map[uint32]bool{}
	c := NewController(store, Platform{VisibleWindowPIDs: func() map[uint32]bool { return windows }}, dir)
	g := spawn(t, lib, "coolgame.exe")
	helper := spawn(t, lib, "unitycrashhandler64.exe")
	if len(c.Detect(proc.List())) != 0 {
		t.Fatal("detected without a window")
	}
	windows[uint32(g.pid)] = true
	windows[uint32(helper.pid)] = true
	got := c.Detect(proc.List())
	if len(got) != 1 || got[uint32(g.pid)] != "coolgame.exe" {
		t.Fatalf("detect=%v", got)
	}
}

func TestScanner(t *testing.T) {
	dir := t.TempDir()
	spawn(t, dir, "bgapp.exe")
	spawn(t, dir, "bgapp.exe")
	sc := NewScanner()
	sc.Scan(true, nil, nil, nil)
	time.Sleep(200 * time.Millisecond)
	groups := sc.Scan(true, nil, map[string]bool{"notrunning.exe": true}, map[uint32]bool{proc.Self(): true})
	var found, missing bool
	for _, g := range groups {
		if g.Key == "bgapp.exe" && g.Count == 2 {
			found = true
		}
		if g.Key == "notrunning.exe" && g.Selected && !g.Running {
			missing = true
		}
	}
	if !found || !missing {
		t.Fatalf("scanner groups wrong found=%v missing=%v", found, missing)
	}
}

func TestCleaner(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "Users", "me", "Temp")
	outside := filepath.Join(dir, "precious")
	_ = os.MkdirAll(filepath.Join(root, "sub", "deep"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "emptydir"), 0o755)
	_ = os.MkdirAll(outside, 0o755)
	old := time.Now().Add(-5 * time.Hour)
	write := func(p string, isOld bool) {
		_ = os.WriteFile(p, make([]byte, 1000), 0o444)
		if isOld {
			_ = os.Chtimes(p, old, old)
		}
	}
	write(filepath.Join(root, "old1.tmp"), true)
	write(filepath.Join(root, "sub", "old2.log"), true)
	write(filepath.Join(root, "sub", "deep", "old3.bin"), true)
	write(filepath.Join(root, "new.tmp"), false)
	write(filepath.Join(outside, "keep.txt"), true)
	_ = os.Symlink(outside, filepath.Join(root, "link"))

	tg := &CleanTarget{Key: "t", Title: "t", Paths: []string{root}}
	tg.Scan(1)
	if tg.Files != 3 || tg.Size != 3000 {
		t.Fatalf("scan files=%d size=%d", tg.Files, tg.Size)
	}
	r := tg.Clean(1, nil)
	if r.Deleted != 3 || r.Freed != 3000 {
		t.Fatalf("clean %+v", r)
	}
	if _, err := os.Stat(filepath.Join(root, "new.tmp")); err != nil {
		t.Fatal("new file deleted")
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.txt")); err != nil {
		t.Fatal("followed a link outside the folder")
	}
	if _, err := os.Stat(filepath.Join(root, "sub")); err == nil {
		t.Fatal("empty dirs not removed")
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal("root removed")
	}
	if safeRoot("/") || safeRoot("/usr") {
		t.Fatal("unsafe root accepted")
	}
	if len(BuildTargets()) < 9 {
		t.Fatal("targets")
	}
	if HumanSize(1536) != "2 KB" || HumanSize(5<<30) != "5.0 GB" {
		t.Fatal(HumanSize(1536), HumanSize(5<<30))
	}
}

func TestProcessTree(t *testing.T) {
	snap := proc.Snapshot{
		{PID: 1, PPID: 0, Name: "init", CreateTime: 1},
		{PID: 10, PPID: 1, Name: "steam.exe", CreateTime: 5},
		{PID: 20, PPID: 10, Name: "game.exe", CreateTime: 9},
		{PID: 30, PPID: 20, Name: "crashhandler.exe", CreateTime: 12},
		{PID: 40, PPID: 20, Name: "reused.exe", CreateTime: 3}, // started before its "parent": PID re-use
	}
	tree := snap.Tree([]uint32{20})
	for _, pid := range []uint32{1, 10, 20, 30} {
		if !tree[pid] {
			t.Errorf("pid %d missing from tree", pid)
		}
	}
	if tree[40] {
		t.Error("re-used pid treated as child")
	}
}
