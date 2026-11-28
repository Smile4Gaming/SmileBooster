package updater

import (
	"bytes"
	"testing"
	"unicode/utf16"
)

func TestParseUpgradeList(t *testing.T) {
	// A realistic winget table, with a spinner before it and a summary after.
	sample := "" +
		"   -\n" +
		"   \\\n" +
		"Name  Id  Version  Available  Source\n" +
		"-----------------------------------------------\n" +
		"Mozilla Firefox  Mozilla.Firefox  142.0  143.0  winget\n" +
		"Visual Studio Code  Microsoft.VisualStudioCode  1.95.0  1.96.2  winget\n" +
		"7-Zip  7zip.7zip  23.01  24.09  winget\n" +
		"Zoom Workplace  Zoom.Zoom  6.1.0  6.2.5  msstore\n" +
		"4 upgrades available.\n"

	got := parseUpgradeList(sample)
	if len(got) != 4 {
		t.Fatalf("got %d rows, want 4: %+v", len(got), got)
	}
	want := []Upd{
		{"Mozilla Firefox", "Mozilla.Firefox", "142.0", "143.0", "winget"},
		{"Visual Studio Code", "Microsoft.VisualStudioCode", "1.95.0", "1.96.2", "winget"},
		{"7-Zip", "7zip.7zip", "23.01", "24.09", "winget"},
		{"Zoom Workplace", "Zoom.Zoom", "6.1.0", "6.2.5", "msstore"},
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("row %d = %+v, want %+v", i, got[i], w)
		}
	}
}

func TestParseUpgradeListLocalizedHeader(t *testing.T) {
	// Arabic Windows: header words differ, but we key off the dashes line.
	sample := "" +
		"الاسم  المعرّف  الإصدار  متوفر  المصدر\n" +
		"----------------------------------------\n" +
		"Google Chrome  Google.Chrome  128.0  129.0  winget\n" +
		"\n"
	got := parseUpgradeList(sample)
	if len(got) != 1 || got[0].ID != "Google.Chrome" || got[0].Available != "129.0" {
		t.Fatalf("localized parse failed: %+v", got)
	}
}

func TestParseUpgradeListEmpty(t *testing.T) {
	if got := parseUpgradeList("No installed package found matching input criteria.\n"); len(got) != 0 {
		t.Errorf("want empty, got %+v", got)
	}
}

func TestDecodeConsoleUTF16(t *testing.T) {
	s := "Firefox 143.0 ✓"
	u := utf16.Encode([]rune(s))
	buf := []byte{0xFF, 0xFE} // BOM
	for _, c := range u {
		buf = append(buf, byte(c), byte(c>>8))
	}
	if got := decodeConsole(buf); got != s {
		t.Errorf("UTF-16 decode = %q, want %q", got, s)
	}
	// plain UTF-8 passes through
	if got := decodeConsole([]byte(s)); got != s {
		t.Errorf("UTF-8 passthrough = %q, want %q", got, s)
	}
	// UTF-16LE without BOM (ASCII-heavy) is detected
	u2 := utf16.Encode([]rune("Mozilla.Firefox 143.0"))
	var b2 bytes.Buffer
	for _, c := range u2 {
		b2.WriteByte(byte(c))
		b2.WriteByte(byte(c >> 8))
	}
	if got := decodeConsole(b2.Bytes()); got != "Mozilla.Firefox 143.0" {
		t.Errorf("UTF-16LE no-BOM decode = %q", got)
	}
}
