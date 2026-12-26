package studio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveName(t *testing.T) {
	for _, c := range []struct {
		m    ExportMedia
		want string
	}{
		{ExportMedia{}, "cod - YouTube"},
		{ExportMedia{Name: "كيل"}, "cod - كيل"},
		{ExportMedia{Title: " أقوى/ كيل: "}, "أقوى كيل"},
		{ExportMedia{Title: "Best", Several: true}, "Best - YouTube"},
		{ExportMedia{Title: `..\..\x`}, `x`},
		{ExportMedia{Title: "con"}, "_con"},
	} {
		if got := saveName("cod", c.m, "YouTube"); got != c.want {
			t.Errorf("%+v: %q", c.m, got)
		}
	}
}

func TestWriteNote(t *testing.T) {
	v := filepath.Join(t.TempDir(), "clip - YouTube.mp4")
	a, err := writeNote(v, "عنوان: حلو?", "سطر\nثاني\n\n")
	b, _ := os.ReadFile(a)
	if err != nil || filepath.Base(a) != "عنوان حلو.txt" || string(b) != "\ufeffسطر\r\nثاني\r\n" {
		t.Fatalf("%q %q %v", a, b, err)
	}
	if again, _ := writeNote(v, "عنوان: حلو?", "x"); again == a || again == "" {
		t.Fatalf("written over: %q", again)
	}
	if c, _ := writeNote(v, "", "x"); filepath.Base(c) != "clip - YouTube.txt" {
		t.Fatal(c)
	}
	if c, _ := writeNote(v, "x", " \n"); c != "" {
		t.Fatal(c)
	}
}
