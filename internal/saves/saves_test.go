package saves

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func put(t *testing.T, p, s string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
func has(p string) string { b, _ := os.ReadFile(p); return string(b) }

func TestFind(t *testing.T) {
	d := t.TempDir()
	r := Roots{Docs: d + "/docs", Saved: d + "/saved", Local: d + "/local", LocalLow: d + "/low", Roaming: d + "/roam", SteamUser: d + "/steam/1"}
	put(t, d+"/steam/1/1145350/remote/a.sav", "1")
	put(t, d+"/saved/Hades II/Profile1.sav", "22")
	put(t, d+"/local/SilentHill2/Saved/SaveGames/s.sav", "1")
	put(t, d+"/local/SilentHill2/Saved/Logs/huge.log", "1")
	put(t, d+"/local/Discord/x", "1")
	put(t, d+"/low/Dinosaur Polo Club/Mini Motorways/save.dat", "1")
	put(t, d+"/roam/.minecraft/saves/w/level.dat", "1")
	put(t, d+"/roam/.minecraft/mods/m.jar", "1")
	put(t, d+"/local/Chrome/data", "1")
	for _, c := range []struct {
		g     Game
		n     int
		guess bool
		first string
	}{
		{Game{Exe: "hades2.exe", Name: "Hades II", SteamID: "1145350"}, 2, false, "/steam/1/1145350/remote"},
		{Game{Exe: "SHProto-Win64-Shipping.exe", Name: "SILENT HILL 2", Dir: `X:\common\SILENT HILL 2`}, 1, true, "/local/SilentHill2/Saved/SaveGames"},
		{Game{Exe: "mini motorways.exe", Name: "Mini Motorways"}, 1, true, "/low/Dinosaur Polo Club/Mini Motorways"},
		{Game{Exe: "minecraftlauncher.exe", Name: "Minecraft"}, 1, false, "/roam/.minecraft/saves"},
		{Game{Exe: "chrome.exe", Name: "Chrome"}, 0, false, ""},
		{Game{Exe: "uno.exe", Name: "UNO"}, 0, false, ""},
	} {
		got := Find(c.g, r)
		if len(got) != c.n || (c.n > 0 && (got[0].Path != filepath.Clean(d+c.first) || got[0].Guess != c.guess || got[0].Files == 0)) {
			t.Errorf("%s: %+v", c.g.Name, got)
		}
	}
}

func TestBackupRestore(t *testing.T) {
	d := t.TempDir()
	a, b, out := d+"/game [x]/A", d+"/B", d+"/copies"
	put(t, a+"/slot1.sav", "one")
	put(t, a+"/deep/slot2.sav", "two")
	put(t, a+"/ShaderCache/big", "zzz")
	put(t, b+"/cfg.ini", "c")
	at := time.Date(2026, 12, 26, 1, 0, 0, 0, time.Local)
	places := []string{a, b, d + "/gone"}
	c, err := Backup(out, "g.exe", "G", places, "user", at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Backup(out, "g.exe", "G", places, "auto", at.Add(time.Minute)); !errors.Is(err, ErrSame) {
		t.Fatal(err)
	}
	put(t, a+"/slot1.sav", "changed!")
	put(t, a+"/new.sav", "new")
	_ = os.RemoveAll(a + "/deep")
	if err := Restore(out, "g.exe", c.File, at.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if has(a+"/slot1.sav") != "one" || has(a+"/deep/slot2.sav") != "two" || has(a+"/new.sav") != "new" {
		t.Error("not put back")
	}
	l := List(out, "g.exe")
	if len(l) != 2 || l[0].Why != "before" || l[1].Why != "user" {
		t.Fatalf("%+v", l)
	}
	if err := Restore(out, "g.exe", l[0].File, at.Add(3*time.Minute)); err != nil || has(a+"/slot1.sav") != "changed!" {
		t.Error("the copy made before putting back does not work", err)
	}
	for i := range 9 {
		put(t, b+"/cfg.ini", string(rune('a'+i))+"1234567"[:i%7])
		_ = os.Chtimes(b+"/cfg.ini", at, at.Add(time.Duration(i)*time.Hour))
		if _, err := Backup(out, "g.exe", "G", places, "auto", at.Add(time.Duration(i+4)*time.Minute)); err != nil {
			t.Fatal(i, err)
		}
	}
	n := map[string]int{}
	for _, c := range List(out, "g.exe") {
		n[c.Why]++
	}
	if n["auto"] != Keep || n["user"] != 1 {
		t.Errorf("%v", n)
	}
	if _, err := Backup(out, "h.exe", "H", []string{d + "/gone"}, "user", at); !errors.Is(err, ErrNone) {
		t.Error(err)
	}
	for _, f := range []string{"../x.zip", "x", "none.zip"} {
		if Restore(out, "g.exe", f, at) == nil {
			t.Error(f)
		}
	}
}
