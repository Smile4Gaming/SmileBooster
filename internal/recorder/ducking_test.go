package recorder

import (
	"testing"
	"time"

	"gamebooster/internal/config"
)

func TestDucking(t *testing.T) {
	tracks := []config.RecTrack{{Name: "Game", Kind: "allbut", Target: "discord.exe"}, {Name: "Mic", Kind: "input"}, {Name: "Discord", Kind: "app", Target: "discord.exe"}}
	mic, duck := Roles(tracks)
	if !mic[1] || mic[0] || !duck[0] || duck[2] || duck[1] {
		t.Fatalf("roles: mic %v duck %v", mic, duck)
	}
	if NewChains(tracks, 0)[0].duck != nil {
		t.Fatal("0% = off")
	}
	cs := NewChains(tracks, 30)
	now := time.Unix(1000, 0)
	loud := func() []float32 {
		f := make([]float32, 960) // 10 ms stereo
		for i := range f {
			f[i] = 0.5
		}
		return f
	}
	// nobody talks: the game stays as it is
	g := loud()
	cs[0].Process(g, now)
	if g[len(g)-1] != 0.5 {
		t.Fatalf("no talking, no ducking: %v", g[len(g)-1])
	}
	// the mic talks: the game goes down toward 70 % and Discord stays
	cs[1].Process(loud(), now)
	var last float32
	for i := 0; i < 40; i++ { // 0.4 s of game audio, inside the hold
		g = loud()
		cs[0].Process(g, now.Add(time.Duration(i)*10*time.Millisecond))
		last = g[len(g)-1]
	}
	if last > 0.36 || last < 0.34 {
		t.Errorf("ducked game should settle near 0.35: %v", last)
	}
	d := loud()
	cs[2].Process(d, now)
	if d[0] != 0.5 {
		t.Errorf("Discord is never ducked: %v", d[0])
	}
	// silence on the mic: after the hold the game comes back up
	for i := 0; i < 200; i++ {
		g = loud()
		cs[0].Process(g, now.Add(2*time.Second+time.Duration(i)*10*time.Millisecond))
	}
	if g[len(g)-1] < 0.49 {
		t.Errorf("released: %v", g[len(g)-1])
	}
}
