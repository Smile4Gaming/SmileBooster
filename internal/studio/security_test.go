package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readWeb(t *testing.T, name string) string {
	b, err := os.ReadFile(filepath.Join("web", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every button action is written in full in the page's files, so the page's
// rule can name it (one put together while running would be refused).
func TestNoMadeUpHandlers(t *testing.T) {
	files, _ := filepath.Glob("web/*.js")
	n := 0
	for _, f := range append(files, "web/studio.html") {
		for _, m := range handlerRx.FindAllStringSubmatch(readWeb(t, filepath.Base(f)), -1) {
			n++
			if strings.Contains(m[1], "${") {
				t.Errorf("%s: %s", f, m[0])
			}
		}
	}
	if n < 20 {
		t.Fatal("no handlers found", n)
	}
	p := lockPage(readWeb(t, "studio.html"), readWeb(t, "studio.js"))
	if !strings.Contains(p, "Content-Security-Policy") || !strings.Contains(p, "<script nonce=") || strings.Contains(p, "<script>") {
		t.Fatal("page not locked")
	}
}

func TestProjectFromAnyone(t *testing.T) {
	file := filepath.Join(t.TempDir(), "x.sbproj")
	write := func(source, media, id string) {
		_ = os.WriteFile(file, []byte(`{"kind":"project","version":1,"project":{"version":1,"source":"`+source+`","duration":10,
		 "segments":[{"id":"`+id+`","in":0,"out":10,"speed":1}],
		 "media":[{"id":"`+id+`","kind":"video","file":"`+media+`","len":3}],
		 "audio":[{"id":"a1","kind":"music","file":"C:/m.mp3","start":0,"len":2,"link":"`+id+`"}]}}`), 0o644)
	}
	write("C:/clips/a.mp4", "D:/b.mp4", `s\"><img src=x onerror=alert(1)>`)
	f, err := ReadProjectFile(file)
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.ForClip(Info{File: "C:/clips/a.mp4", Duration: 10})
	if err != nil {
		t.Fatal(err)
	}
	id := p.Segments[0].ID
	if !idRx.MatchString(id) || p.Media[0].ID != id || p.Audio[0].Link != id {
		t.Fatalf("ids %q %q %q", id, p.Media[0].ID, p.Audio[0].Link)
	}
	if len(f.Project.NetHosts()) != 0 {
		t.Fatal("local files", f.Project.NetHosts())
	}
	write(`\\\\Evil\\s\\a.mp4`, `//other/s/b.mp4`, "s1")
	if f, err = ReadProjectFile(file); err != nil {
		t.Fatal(err)
	}
	if h := f.Project.NetHosts(); len(h) != 2 || h[0] != "evil" || h[1] != "other" {
		t.Fatal(h)
	}
	write("C:/a.mp4", "http://evil.example/a.mp4", "s1")
	if f, err = ReadProjectFile(file); err != nil || f.Project.Media[0].File != "" {
		t.Fatal(err, "a web address is not a file")
	}
	for _, bad := range []string{"http://x/a.mp4", "concat:C:/a|C:/b", `\\\\.\\pipe\\x`, "pipe:0"} {
		write(bad, "C:/b.mp4", "s1")
		if _, err := ReadProjectFile(file); err == nil {
			t.Error("accepted", bad)
		}
	}
}
