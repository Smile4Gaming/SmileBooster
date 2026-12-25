package report

import (
	"strings"
	"testing"
)

func TestScrub(t *testing.T) {
	in := `2026-12-26 00:15:57  انحفظ المونتاج: F:\Some Folder\Another One\مجلد خاص\Private Work (4).mp4
2026-12-26 00:16:00  open C:\Users\Salem\AppData\Roaming\SmileBooster\settings.json: denied
2026-12-26 00:47:01  وصل الملف للتلفون: my secret video.mp4
\\HOME-BOX\backup x me@mail.com 192.168.1.20 3.1.0 AA:BB:CC:DD:EE:FF
https://discord.com/api/webhooks/1/abc live_123456789_abcdefghijklmnopqrstuvwx SALEM-PC salem
studio: saved 455 s (386 frames a second; h264_nvenc)`
	out := Scrub(in, "Salem", "SALEM-PC", "x")
	for _, bad := range []string{"Some Folder", "Private Work", "Salem", "salem", "SALEM", "secret video", "HOME-BOX", "mail.com", "192.168", "AA:BB", "webhooks", "abcdefghijkl"} {
		if strings.Contains(out, bad) {
			t.Errorf("%s stayed in:\n%s", bad, out)
		}
	}
	for _, good := range []string{"انحفظ المونتاج: ", "settings.json: denied", "3.1.0", "386 frames", "2026-12-26 00:47:01  وصل الملف للتلفون: <file>.mp4", "h264_nvenc"} {
		if !strings.Contains(out, good) {
			t.Errorf("%s is gone from:\n%s", good, out)
		}
	}
	if Tail("a\r\nb\nc\n", 2) != "b\nc" {
		t.Error("tail")
	}
}
