package play

import (
	"path/filepath"
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

func many(n int, s Sample) []Sample {
	out := make([]Sample, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func TestJudge(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cases := []struct {
		name string
		s    []Sample
		want string
	}{
		{"graphics card full", many(40, Sample{CPU: f(40), Core: f(70), GPU: f(98), FPS: f(144)}), "gpu"},
		{"one thread full", many(40, Sample{CPU: f(35), Core: f(97), GPU: f(62), FPS: f(110)}), "cpu"},
		{"frame limit", many(40, Sample{CPU: f(25), Core: f(55), GPU: f(50), FPS: f(60)}), "cap"},
		{"too short", many(5, Sample{GPU: f(99)}), ""},
		{"no graphics reading", many(40, Sample{CPU: f(99)}), ""},
	}
	for _, c := range cases {
		if got := Judge(c.s, now).Label; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// half and half: nothing held it most of the time
	mix := append(many(15, Sample{GPU: f(99)}), many(15, Sample{GPU: f(50), Core: f(95)})...)
	v := Judge(mix, now)
	if v.Label != "mixed" || v.Share["gpu"] != 50 || v.Share["cpu"] != 50 {
		t.Fatalf("mix: %+v", v)
	}
	if v.GPU != 74.5 {
		t.Fatalf("average gpu %v", v.GPU)
	}
}

func TestTracker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "play.json")
	tr := Open(path)
	var ended []Game
	tr.OnEnd = func(g Game, _ time.Duration) { ended = append(ended, g) }
	t0 := time.Unix(1_800_000_000, 0)
	s := &Sample{CPU: f(30), Core: f(60), GPU: f(97), FPS: f(140)}
	for i := 0; i <= 120; i++ { // two minutes of Tarkov, a reading a second
		tr.Update(t0.Add(time.Duration(i)*time.Second), []string{"EscapeFromTarkov.exe"}, s)
	}
	if l := tr.List(t0.Add(120 * time.Second)); len(l) != 1 || l[0].Total != 120 {
		t.Fatalf("live list: %+v", l)
	}
	tr.Update(t0.Add(121*time.Second), nil, nil) // the game closed
	if len(ended) != 1 || ended[0].Exe != "escapefromtarkov.exe" || ended[0].Total != 121 || ended[0].Check == nil || ended[0].Check.Label != "gpu" {
		t.Fatalf("ended: %+v", ended)
	}
	// a 20-second start doesn't count
	tr.Update(t0.Add(200*time.Second), []string{"dayz_x64.exe"}, s)
	tr.Update(t0.Add(220*time.Second), nil, s)
	again := Open(path)
	l := again.List(t0.Add(300 * time.Second))
	if len(l) != 1 || l[0].Sessions != 1 || l[0].Total != 121 || l[0].Check.Label != "gpu" {
		t.Fatalf("saved: %+v", l)
	}
}

// Today's play is counted by the clock's own day, also past midnight and
// while playing; hours typed by the user are added to, not replaced.
func TestTodayAndOwnHours(t *testing.T) {
	path := filepath.Join(t.TempDir(), "play.json")
	tr := Open(path)
	late := time.Date(2026, 12, 24, 23, 30, 0, 0, time.Local)
	tr.Update(late, []string{"game.exe"}, nil)
	tr.Update(late.Add(75*time.Minute), nil, nil) // 30 minutes yesterday, 45 today
	now := late.Add(2 * time.Hour)
	if g := tr.List(now)[0]; g.Total != 75*60 || g.Today != 45*60 {
		t.Fatalf("%+v", g)
	}
	tr.Update(now, []string{"game.exe"}, nil)
	if g := tr.List(now.Add(10 * time.Minute))[0]; g.Today != 55*60 || g.Total != 85*60 {
		t.Fatalf("playing now: %+v", g)
	}
	tr.Update(now.Add(10*time.Minute), nil, nil)
	tr.SetTotal("Game.exe", 500*3600)
	tr.SetTotal("other.exe", 3600)
	tr = Open(path)
	tr.Update(now.Add(24*time.Hour), []string{"game.exe"}, nil)
	tr.Update(now.Add(25*time.Hour), nil, nil)
	for _, g := range tr.List(now.Add(26 * time.Hour)) {
		if g.Exe == "game.exe" && (g.Total != 501*3600 || g.Today != 3600) {
			t.Fatalf("after own hours: %+v", g)
		}
		if g.Exe == "other.exe" && (g.Total != 3600 || g.Today != 0 || g.Last != 0) {
			t.Fatalf("never seen running: %+v", g)
		}
	}
}
