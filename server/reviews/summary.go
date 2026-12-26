package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// A report is written for whoever fixes the program. This makes the few lines
// its owner reads: what happened, what the user wrote, on which PC, how often.

var (
	closedRx = regexp.MustCompile(`(?s)=== closed by itself \(.*?\) ===\n(.*?)\n=== PC ===`)
	pcRx     = regexp.MustCompile(`(?s)=== PC ===\n(.*?)(?:\n===|$)`)
	gbRx     = regexp.MustCompile(`(\d+)(?:\.\d+)? GB`)
	callRx   = regexp.MustCompile(`(?m)^([\w./*()\[\]-]+)\(.*\)$`)
	numRx    = regexp.MustCompile(`0x[0-9a-fA-F]+|\d+`)
	marksRx  = regexp.MustCompile("[`*_~|<>@#\\[\\]]+")
	byWho    = regexp.MustCompile(`(?i)with radeon.*|\d+-core processor|processor|\((?:r|tm)\)`)
	notCard  = regexp.MustCompile(`(?i)virtual|basic (?:display|render)|parsec|remote|idd`)
	inCPU    = regexp.MustCompile(`(?i)^amd radeon(?:\(tm\))? graphics$|uhd graphics|iris|^intel\(r\) graphics`)
)

type brief struct {
	crash string // what the program left when it closed by itself
	cause string
	real  string
	pc    string
	sig   string // the same for the same problem ("" = nothing to count)
}

// plainText takes out what Discord would read as formatting.
func plainText(s string, n int) string {
	s = strings.Join(strings.Fields(marksRx.ReplaceAllString(s, " ")), " ")
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n]) + "…"
	}
	return s
}

func summarize(in reportIn) brief {
	b := brief{pc: pcLine(in.Text)}
	if in.Kind == "user" {
		return b
	}
	if m := closedRx.FindStringSubmatch(in.Text); m != nil {
		b.crash = strings.TrimSpace(m[1])
	}
	if b.crash == "" || b.crash == "no details were left" {
		b.cause = "انقفل فجأة بدون خطأ مسجّل. ممكن انسكر من مدير المهام، أو سكره برنامج ثاني."
		b.real = "على الأغلب لا. إذا تكررت مع أكثر من شخص، شوفها."
		b.crash = ""
	} else {
		low := strings.ToLower(b.crash)
		b.real = "إي، خطأ داخل البرنامج ويحتاج تصليح. ارسل الملف للمبرمج."
		switch {
		case strings.Contains(low, "out of memory") || strings.Contains(low, "cannot allocate"):
			b.cause = "الرام خلصت على جهاز المستخدم."
			b.real = "ممكن. إذا تكررت، البرنامج ياخذ رام أكثر من اللازم."
		case strings.Contains(low, "concurrent map") || strings.Contains(low, "deadlock"):
			b.cause = "شغلتين داخل البرنامج تعارضوا مع بعض."
		case strings.Contains(low, "nil pointer"):
			b.cause = "البرنامج حاول يستخدم شي مو موجود."
		case strings.Contains(low, "index out of range") || strings.Contains(low, "slice bounds"):
			b.cause = "البرنامج طلب شي برا القائمة."
		case strings.Contains(low, "exception 0x") || strings.Contains(low, "access violation") || strings.Contains(low, "0xc0000005"):
			b.cause = "خطأ من ويندوز أو تعريف أو مكتبة يستخدمها البرنامج."
		default:
			b.cause = "خطأ داخل البرنامج."
		}
	}
	h := fnv.New64a()
	first, _, _ := strings.Cut(b.crash, "\n")
	fmt.Fprintln(h, in.Kind, numRx.ReplaceAllString(first, "#"))
	n := 0
	for _, m := range callRx.FindAllStringSubmatch(b.crash, -1) {
		if strings.HasPrefix(m[1], "runtime.") || strings.HasPrefix(m[1], "panic") {
			continue
		}
		fmt.Fprintln(h, m[1])
		if n++; n == 4 {
			break
		}
	}
	b.sig = fmt.Sprintf("%016x", h.Sum64())
	return b
}

// pcLine is the processor, the graphics card and the memory in one line.
func pcLine(text string) string {
	m := pcRx.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	var cpu, card, small string
	ram := 0
	for _, l := range strings.Split(m[1], "\n") {
		k, v, ok := strings.Cut(l, ": ")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "المعالج", "CPU":
			cpu = byWho.ReplaceAllString(v, " ")
		case "كرت الشاشة", "Graphics card":
			switch {
			case notCard.MatchString(v):
			case inCPU.MatchString(strings.TrimSpace(v)):
				small = v
			case card == "":
				card = v
			}
		case "الرام (الذاكرة)", "RAM (memory)":
			if g := gbRx.FindStringSubmatch(v); g != nil {
				n, _ := strconv.Atoi(g[1])
				ram += n
			}
		}
	}
	if card == "" {
		card = small
	}
	var out []string
	for _, s := range []string{cpu, card} {
		if s = plainText(s, 60); s != "" {
			out = append(out, s)
		}
	}
	if ram > 0 && ram < 4096 {
		out = append(out, fmt.Sprintf("%d GB", ram))
	}
	return strings.Join(out, " · ")
}

// seen counts each problem: how many times, and from how many people.
type seen struct {
	N    int      `json:"n"`
	Who  []string `json:"who"`
	Last int64    `json:"last"`
}

func (r *reports) count(sig, who string, now time.Time) seen {
	p := filepath.Join(r.dir, "seen.db")
	all := map[string]seen{}
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &all)
	}
	s := all[sig]
	s.N++
	s.Last = now.Unix()
	known := false
	for _, w := range s.Who {
		known = known || w == who
	}
	if !known && len(s.Who) < 500 {
		s.Who = append(s.Who, who)
	}
	all[sig] = s
	for k, v := range all {
		if now.Unix()-v.Last > 180*86400 {
			delete(all, k)
		}
	}
	if b, err := json.Marshal(all); err == nil && os.WriteFile(p+".tmp", b, 0o600) == nil {
		_ = os.Rename(p+".tmp", p)
	}
	return s
}

func times(s seen) string {
	if s.N <= 1 {
		return "أول مرة"
	}
	n := fmt.Sprintf("%d مرات", s.N)
	if s.N == 2 {
		n = "مرتين"
	} else if s.N > 10 {
		n = fmt.Sprintf("%d مرة", s.N)
	}
	switch p := len(s.Who); {
	case p <= 1:
		return n + "، من نفس الشخص"
	case p == 2:
		return n + "، من شخصين"
	case p > 10:
		return fmt.Sprintf("%s، من %d شخص", n, p)
	default:
		return fmt.Sprintf("%s، من %d أشخاص", n, p)
	}
}

// lines are the summary: a heading and its answers.
func (b brief) lines(in reportIn, s seen) (title string, rows [][2]string) {
	title = map[string]string{"app": "🔴 البرنامج انقفل بروحه", "studio": "🔴 الاستوديو انقفل بروحه", "user": "💬 بلاغ من مستخدم"}[in.Kind]
	note := in.Note
	if note == "" {
		note = "ما كتب شي"
	}
	rows = append(rows, [2]string{"المستخدم كتب", note})
	if in.Kind != "user" {
		rows = append(rows, [2]string{"السبب", b.cause}, [2]string{"هل هي مشكلة؟", b.real})
	}
	if b.pc != "" {
		rows = append(rows, [2]string{"الجهاز", b.pc})
	}
	if b.sig != "" {
		rows = append(rows, [2]string{"تكررت", times(s)})
	}
	return title, rows
}
