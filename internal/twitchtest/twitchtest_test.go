package twitchtest

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestParseLatest(t *testing.T) {
	page := `<p>Download: <a href="/assets/twitchtest/twitchtest-2.0.zip">twitchtest-2.0.zip</a> (56 KiB).</p>
	<p>Old: <a href="https://r1ch.net/assets/twitchtest/twitchtest-1.52.zip">1.52</a></p>`
	v, u, ok := ParseLatest(page)
	if !ok || v != "2.0" || u != "https://r1ch.net/assets/twitchtest/twitchtest-2.0.zip" {
		t.Fatalf("%v %q %q", ok, v, u)
	}
	if _, _, ok := ParseLatest("<html>nothing</html>"); ok {
		t.Fatal("no link")
	}
	if !Newer("2.0", "1.52") || Newer("1.52", "2.0") || !Newer("1.52", "1.5") || Newer("2.0", "2") {
		t.Fatal("compare")
	}
}

func TestUnpackAndInstalled(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{"TwitchTest.exe": "MZ...", "readme.txt": "hi", "../../evil.exe": "no", "sub/": ""} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	zw.Close()
	root := t.TempDir()
	exe, err := Unpack(buf.Bytes(), filepath.Join(root, "2.0"))
	if err != nil || filepath.Base(exe) != "TwitchTest.exe" {
		t.Fatalf("%v %q", err, exe)
	}
	if _, err := os.Stat(filepath.Join(root, "evil.exe")); err == nil {
		t.Fatal("a path from the zip must not leave the folder")
	}
	_ = os.MkdirAll(filepath.Join(root, "1.52"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "1.52", "TwitchTest.exe"), []byte("old"), 0o644)
	if v, x := Installed(root); v != "2.0" || filepath.Base(x) != "TwitchTest.exe" {
		t.Fatalf("installed %q %q", v, x)
	}
	if _, err := Unpack([]byte("not a zip"), filepath.Join(root, "x")); err == nil {
		t.Fatal("bad zip")
	}
}
