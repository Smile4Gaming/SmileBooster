package main

import (
	"strings"
	"testing"
)

func TestSummary(t *testing.T) {
	real := "Smile Booster 3.1.0 | app\n\n=== closed by itself (app, version 3.1.0, 2026-01-01 10:00) ===\nno details were left\n\n=== PC ===\nWindows\n" +
		"المعالج: AMD Ryzen 5 1234X 6-Core Processor\nكرت الشاشة: Some Virtual Display Adapter\nكرت الشاشة: NVIDIA GeForce RTX 1234\nكرت الشاشة: AMD Radeon(TM) Graphics\n" +
		"الرام (الذاكرة): DDR5 16 GB — A\nالرام (الذاكرة): DDR5 16 GB — A\n\n=== log ===\nx\n"
	s := summarize(reportIn{Kind: "app", Text: real})
	if s.pc != "AMD Ryzen 5 1234X · NVIDIA GeForce RTX 1234 · 32 GB" || !strings.Contains(s.cause, "مدير المهام") || s.sig == "" {
		t.Errorf("%+v", s)
	}
	boom := strings.Replace(real, "no details were left", "panic: runtime error: invalid memory address or nil pointer dereference\n\ngoroutine 7 [running]:\nmain.save(0x1)\n\t…/a.go:12", 1)
	p := summarize(reportIn{Kind: "studio", Text: boom})
	if !strings.Contains(p.cause, "مو موجود") || !strings.HasPrefix(p.real, "إي") || p.sig == s.sig {
		t.Errorf("%+v", p)
	}
	if q := summarize(reportIn{Kind: "studio", Text: strings.Replace(boom, "goroutine 7", "goroutine 99", 1)}); q.sig != p.sig {
		t.Error("the same problem counts as another")
	}
	if u := summarize(reportIn{Kind: "user", Text: "=== PC ===\nCPU: Intel(R) Core(TM) i5-12400F\nGraphics card: @everyone **x** <http://a>\n"}); u.sig != "" || strings.ContainsAny(u.pc, "@*<") || !strings.Contains(u.pc, "i5-12400F") {
		t.Errorf("%+v", u)
	}
	for _, c := range []struct {
		s    seen
		want string
	}{{seen{N: 1}, "أول مرة"}, {seen{N: 2, Who: []string{"a", "b"}}, "مرتين، من شخصين"}, {seen{N: 12, Who: make([]string, 3)}, "12 مرة، من 3 أشخاص"}} {
		if got := times(c.s); got != c.want {
			t.Error(got)
		}
	}
	title, rows := s.lines(reportIn{Kind: "app"}, seen{N: 1})
	t.Log(title, rows)
	if rows[0][1] != "ما كتب شي" {
		t.Error(rows[0])
	}
}
