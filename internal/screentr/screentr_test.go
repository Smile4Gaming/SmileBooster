package screentr

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseLines(t *testing.T) {
	l, err := ParseLines([]byte("\ufeff{\"lines\":[{\"t\":\"Find the exit\",\"x\":10.5,\"y\":2,\"w\":100,\"h\":12}]}\r\n"))
	if err != nil || len(l) != 1 || l[0].Text != "Find the exit" || l[0].X != 10.5 {
		t.Fatalf("%v %v", l, err)
	}
	if _, err := ParseLines([]byte(`{"error":"lang"}`)); !errors.Is(err, ErrNoEnglish) {
		t.Fatal(err)
	}
	for _, s := range []string{"", "broken", "{nope"} {
		if _, err := ParseLines([]byte(s)); err == nil {
			t.Fatalf("%q passed", s)
		}
	}
}

// a model that is not Mozilla's own is refused, and nothing of it stays
func TestWrongModel(t *testing.T) {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, n := range []string{"package/model.enar.intgemm.alphas.bin.1", "package/lex.50.50.enar.s2t.bin", "package/vocab.enar.spm", "package/../../evil"} {
		_ = w.WriteHeader(&tar.Header{Name: n, Size: 3, Mode: 0o644})
		_, _ = w.Write([]byte("abc"))
	}
	_ = w.Close()
	dir := t.TempDir()
	if err := unpack(tar.NewReader(&b), dir); err == nil {
		t.Fatal("taken")
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 0 || Ready(dir) {
		t.Fatalf("left behind: %v", left)
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "evil")); err == nil {
		t.Fatal("wrote outside")
	}
}
