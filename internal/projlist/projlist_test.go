package projlist

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecent(t *testing.T) {
	data := t.TempDir()
	a, b := filepath.Join(data, "a.sbproj"), filepath.Join(data, "b.sbproj")
	_ = os.WriteFile(a, []byte(`{"kind":"project","title":"A","project":{"source":"C:/c.mp4"}}`), 0o644)
	Add(data, Recent{Path: b, Title: "B", At: 10})
	Add(data, Recent{Path: a, Title: "A", At: 20})
	Add(data, Recent{Path: b, Title: "B again", At: 30})
	l := List(data)
	if len(l) != 2 || l[0].Title != "B again" || !l[0].Missing || l[1].Missing {
		t.Fatalf("recent: %+v", l)
	}
	if title, src, err := Header(a); err != nil || title != "A" || src != "C:/c.mp4" {
		t.Fatalf("header: %q %q %v", title, src, err)
	}
	_ = os.WriteFile(b, []byte(`{"x":1}`), 0o644)
	if _, _, err := Header(b); err != ErrNotProject {
		t.Fatalf("not a project: %v", err)
	}
}
