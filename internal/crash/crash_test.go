package crash

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test runs itself again as a program that closes in different ways.
func TestMain(m *testing.M) {
	dir := os.Getenv("CRASH_DIR")
	if dir == "" {
		os.Exit(m.Run())
	}
	Begin(dir, os.Getenv("CRASH_KIND"), "3.1.0", time.Now(), 1000)
	switch os.Getenv("CRASH_HOW") {
	case "panic":
		go func() { panic("boom") }() // not a bad address: with the big registers of new processors Windows has no room on a small stack, and Go words that crash differently
		time.Sleep(5 * time.Second)
	case "caught":
		func() {
			defer func() { Note("panic: caught " + recover().(string)) }()
			panic("here")
		}()
		os.Exit(1)
	case "gone":
		os.Exit(3)
	case "end":
		End()
	}
	os.Exit(0)
}

func TestCrashes(t *testing.T) {
	dir := t.TempDir()
	run := func(kind, how string) {
		c := exec.Command(os.Args[0])
		c.Env = append(os.Environ(), "CRASH_DIR="+dir, "CRASH_KIND="+kind, "CRASH_HOW="+how)
		_ = c.Run()
	}
	pc := PC{Alive: func(uint32, int64) bool { return false }, Version: "3.1.0", Boot: 1010}
	look := func(p PC) []Crash { return Collect(dir, p, time.Now()) }

	run("app", "end")
	if l := look(pc); len(l) != 0 {
		t.Fatalf("a normal close: %+v", l)
	}
	run("studio", "panic")
	l := look(pc)
	if len(l) != 1 || l[0].Kind != "studio" || !strings.Contains(l[0].Text, "panic: boom") || !strings.Contains(l[0].Text, "TestMain") {
		t.Fatalf("%+v", l)
	}
	first := l[0]
	run("studio", "panic")
	if l = look(pc); len(l) != 1 || l[0].Sig != first.Sig {
		t.Fatal("the same problem looks like another")
	}
	if Ignored(dir, first) {
		t.Fatal("not ignored yet")
	}
	Ignore(dir, first)
	if !Ignored(dir, first) || Ignored(dir, Crash{Sig: first.Sig, Version: "3.2.0"}) || Ignored(dir, Crash{Sig: "x", Version: "3.1.0"}) {
		t.Fatal("ignore")
	}
	run("app", "caught")
	if l = look(pc); len(l) != 1 || l[0].Text != "panic: caught here" || l[0].Sig == first.Sig {
		t.Fatalf("%+v", l)
	}
	run("app", "gone")
	if l = look(pc); len(l) != 1 || l[0].Text != "" {
		t.Fatalf("%+v", l)
	}
	other := pc
	other.Boot = 99999
	run("app", "gone")
	if l = look(other); len(l) != 0 {
		t.Fatal("the PC was restarted")
	}
	other = pc
	other.Version = "3.2.0"
	run("app", "gone")
	if l = look(other); len(l) != 0 {
		t.Fatal("it was updated")
	}
	run("studio", "gone")
	if l = look(pc); len(l) != 0 {
		t.Fatal("nobody was watching")
	}
	pc.Watched = true
	run("studio", "gone")
	if l = look(pc); len(l) != 1 {
		t.Fatal("it was watched")
	}
	run("app", "gone")
	alive := pc
	alive.Alive = func(uint32, int64) bool { return true }
	if l = look(alive); len(l) != 0 {
		t.Fatal("still running")
	}
	Forget(dir)
	if l = look(pc); len(l) != 0 {
		t.Fatal("forgotten")
	}
	if f, _ := filepath.Glob(filepath.Join(dir, "crash", "*-*")); len(f) != 0 {
		t.Fatal("files stayed", f)
	}
}
