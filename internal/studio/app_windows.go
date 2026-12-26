//go:build windows

package studio

import (
	"cmp"
	"context"
	"crypto/sha1"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gamebooster/internal/theme"
	"golang.org/x/sys/windows"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	webview2 "github.com/jchv/go-webview2"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/projlist"
	"gamebooster/internal/recorder"
	"gamebooster/internal/ui"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

var (
	//go:embed web/studio.html
	pageHTML string
	//go:embed web/studio.css
	pageCSS string
	//go:embed web/studio.js
	pageJS string
	//go:embed web/packs.js
	packsJS string
	//go:embed web/stickers2.js
	stickers2JS string
	//go:embed web/bumpers.js
	bumpersJS string
	//go:embed web/bumpers2.js
	bumpers2JS string
	//go:embed web/part9.js
	part9JS string
	//go:embed web/part10.js
	part10JS string
	//go:embed web/part11.js
	part11JS string
	//go:embed web/part12.js
	part12JS string
	//go:embed web/part8.js
	part8JS string
	//go:embed web/stickers.js
	stickersJS string
	//go:embed web/logo.png
	logoPNG []byte
	//go:embed web/fonts/*.woff2
	textFonts embed.FS
	//go:embed web/tektur.ttf
	fontTTF []byte
)

// app is one studio window (its own process, so a heavy export never slows the
// main program and a crash here can't take it down).
type app struct {
	wv       webview2.WebView
	srv      *Server
	dataDir  string
	store    *config.Store
	lib      *recorder.Library
	clip     recorder.Clip
	info     Info
	probe    Probe
	cache    string
	draft    string
	trimMode bool
	trail    *Trail

	mu       sync.Mutex
	watch    *watch
	proj     *Project
	projPath string            // the project file being edited ("" = only the automatic draft)
	lastVer  time.Time         // when the editing was last kept as a version
	jobs     map[string]string // job -> folder
	cancel   context.CancelFunc
	testStop context.CancelFunc // the size test that is running
	busy     atomic.Bool
	frameMu  sync.Mutex
	fxMu     sync.Mutex
	revMu    sync.Mutex        // one reverse at a time
	saved    map[string]string // files saved while this window is open
	beatMu   sync.Mutex
	fxN      int // "Hear before and after" pieces made so far
	voiceMu  sync.Mutex
	voiceF   *os.File // the voiceover being recorded (pieces from the page)
	quit     atomic.Bool
	lightMu  sync.Mutex // one light copy at a time
	sheetMu  sync.Mutex // one sheet of timeline pictures at a time
	empty    bool       // opened with nothing in it; the first videos added start the project
	fresh    bool       // started empty: its draft is its own, not a clip's
	edits    int        // how many times the page saved changes
}

// Run opens the studio for a clip and returns when its window is closed.
func Run(file string, trim bool) { runStudio(file, trim, "") }

// RunSmart opens the studio for a clip on the smart edit's page.
func RunSmart(file string) {
	openSmart = true
	runStudio(file, false, "")
}

var openSmart bool

// RunEmpty opens the studio with nothing in it, every time: the user adds
// videos from anywhere on the PC, or opens a saved project.
func RunEmpty() { runStudio("", false, "") }

// OpenProject opens a saved project file in the studio (SmileBooster.exe --project <file>).
func OpenProject(path string) {
	f, err := ReadProjectFile(path)
	if err != nil {
		i18n.SetLang(config.Open(filepath.Join(config.Dir(), "settings.json"), config.Defaults(false)).Get().Lang)
		w32.MessageBox(0, i18n.T("هذا الملف مو مشروع Smile Booster، أو خربان."), config.AppTitle, w32.MB_OK|w32.MB_ICONWARNING)
		return
	}
	if !askNet(f) {
		return
	}
	runStudio(f.Project.Source, false, path)
}

// askNet asks before a project that uses files on another computer is opened.
func askNet(f *ProjectFile) bool {
	hosts := f.Project.NetHosts()
	if len(hosts) == 0 {
		return true
	}
	return w32.MessageBox(0, i18n.T("هذا المشروع يستخدم ملفات من جهاز ثاني على الشبكة:")+"\n\n"+strings.Join(hosts, "\n")+"\n\n"+
		i18n.T("إذا الجهاز مو لك أو المشروع من شخص ما تعرفه، لا تفتحه. تبي تكمل؟"),
		config.AppTitle, w32.MB_YESNO|w32.MB_ICONWARNING) == w32.IDYES
}

func runStudio(file string, trim bool, projectPath string) {
	a := &app{dataDir: config.Dir(), trimMode: trim, jobs: map[string]string{}, saved: map[string]string{}}
	a.store = config.Open(filepath.Join(a.dataDir, "settings.json"), config.Defaults(false))
	if err := SetupRNNModel(filepath.Join(a.dataDir, "models")); err != nil { // the AI noise removal's model
		config.Logf("%s %v", i18n.T("ما قدرنا نجهز نموذج تنظيف الصوت الذكي:"), err)
	}
	i18n.SetLang(studioLang(a.store.Get()))
	a.lib = recorder.NewLibrary(a.dataDir)
	if file == "" {
		if !recorder.EngineReady() {
			w32.MessageBox(0, i18n.T("محرّك الفيديو ناقص. ثبّت البرنامج من جديد عشان ينزل معاه."), config.AppTitle, w32.MB_OK|w32.MB_ICONWARNING)
			return
		}
		a.startEmpty()
	} else if !a.loadClip(file, projectPath) {
		return
	}
	srv, err := NewServer()
	if err != nil {
		w32.MessageBox(0, i18n.T("ما قدرنا نشغّل الاستوديو."), config.AppTitle, w32.MB_OK|w32.MB_ICONERROR)
		return
	}
	a.srv = srv
	a.serveFonts()
	defer srv.Close()
	srv.Page = a.page
	srv.UpDir = func(job string) string { a.mu.Lock(); defer a.mu.Unlock(); return a.jobs[job] }
	srv.Frame = a.frame
	srv.Media = a.keepDropped
	if file != "" {
		srv.Add("src", file)
	}

	scale := 1.0
	if p := w32.User32.NewProc("GetDpiForSystem"); p.Find() == nil {
		if d, _, _ := p.Call(); d > 0 {
			scale = float64(d) / 96
		}
	}
	sw, _, _ := w32.GetSystemMetrics.Call(0)
	sh, _, _ := w32.GetSystemMetrics.Call(1)
	title := i18n.T("الاستوديو") + " — " + a.clip.Title
	if trim {
		title = i18n.T("قص سريع") + " — " + a.clip.Title
	}
	a.wv = webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  filepath.Join(localAppData(), config.AppName, "WebView2-Studio"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: title, Width: uint(min(int(1480*scale), int(float64(sw)*0.95))),
			Height: uint(min(int(920*scale), int(float64(sh)*0.92))), IconId: 2, Center: true,
		},
	})
	if a.wv == nil {
		w32.MessageBox(0, i18n.T("تعذر تشغيل واجهة البرنامج (WebView2)."), config.AppTitle, w32.MB_OK|w32.MB_ICONERROR)
		return
	}
	a.wv.SetSize(min(int(1100*scale), int(float64(sw)*0.95)), min(int(700*scale), int(float64(sh)*0.92)), webview2.HintMin)
	a.bind()
	if z := a.store.Get().UIScale; z != 1 {
		a.wv.SetZoom(z)
	}
	a.watchStart()
	a.wv.Navigate(srv.Base())
	a.wv.Run()
	a.quit.Store(true)
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.mu.Unlock()
	a.keepUnsaved()
}

// loadClip reads the clip the studio works on, and its editing. It says
// false (after telling the user) when the clip can't be opened.
func (a *app) loadClip(file, projectPath string) bool {
	if c, ok := a.lib.Get(file); ok {
		a.clip = c
	} else {
		a.clip = recorder.Clip{File: file, Title: strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))}
	}
	if _, err := os.Stat(file); err != nil || !recorder.EngineReady() {
		w32.MessageBox(0, i18n.T("ما قدرنا نفتح المقطع. يمكن انحذف أو انتقل، أو محرّك الفيديو ناقص."), config.AppTitle, w32.MB_OK|w32.MB_ICONWARNING)
		return false
	}
	log, _ := recorder.RunFFmpeg(context.Background(), []string{"-hide_banner", "-i", file}, nil)
	a.probe = ParseProbe(log)
	a.info = Info{File: file, Duration: a.probe.Duration, Width: a.probe.Width, Height: a.probe.Height, FPS: a.probe.FPS}
	if a.info.Duration <= 0 {
		a.info.Duration = a.clip.Duration
	}
	if a.clip.FPS > 0 {
		a.info.FPS = a.clip.FPS
	}
	for i, t := range a.probe.Audio {
		t = plainTitle(t)
		switch {
		case i < len(a.clip.Tracks) && len(a.clip.Tracks) == len(a.probe.Audio):
			t = a.clip.Tracks[i]
		case t == "" && len(a.probe.Audio) == 1:
			t = i18n.T("صوت الفيديو")
		case t == "":
			t = fmt.Sprintf(i18n.T("تراك %d"), i+1)
		}
		a.info.Tracks = append(a.info.Tracks, t)
	}
	if len(a.clip.Kinds) == len(a.info.Tracks) {
		a.info.Kinds = a.clip.Kinds
	}
	if c := a.clip.Cam; c != nil {
		a.info.Cam = &Rect{X: c.X, Y: c.Y, W: c.W, H: c.H}
	}
	a.loadTrail()
	a.cache = cacheDir(a.dataDir, file)
	_ = os.MkdirAll(a.cache, 0o755)
	go cleanCaches(filepath.Dir(a.cache), a.cache)
	if a.fresh { // it starts from nothing: what was done before with this video is left alone
		a.draft = filepath.Join(a.dataDir, "studio", "drafts", "new-"+strconv.FormatInt(time.Now().UnixNano(), 36)+".json")
		a.proj = New(a.info)
		return true
	}
	if projectPath != "" { // a project has its own draft, apart from its clip's
		f, err := ReadProjectFile(projectPath)
		var p *Project
		if err == nil {
			p, err = f.ForClip(a.info)
		}
		if err == nil {
			a.proj, a.projPath, a.draft = p, projectPath, DraftPath(a.dataDir, projectPath)
			_ = p.Save(a.draft)
			projlist.Add(a.dataDir, projlist.Recent{Path: projectPath, Title: f.Title, Source: file, At: time.Now().Unix()})
			return true
		}
		w32.MessageBox(0, i18n.T("المشروع ما يناسب هالمقطع (يمكن المقطع تغيّر بعد ما انحفظ المشروع). بيفتح المقطع بدون المشروع."), config.AppTitle, w32.MB_OK|w32.MB_ICONWARNING)
	}
	a.draft = DraftPath(a.dataDir, file)
	if p, err := Load(a.draft, a.info); err == nil {
		a.proj = p
	} else {
		a.proj = New(a.info)
	}
	return true
}

func localAppData() string {
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return v
	}
	return config.Dir()
}

func cacheDir(dataDir, file string) string {
	key := strings.ToLower(file)
	if st, err := os.Stat(file); err == nil {
		key += fmt.Sprintf("|%d|%d", st.Size(), st.ModTime().Unix())
	}
	h := sha1.Sum([]byte(key))
	return filepath.Join(dataDir, "studio", "cache", hex.EncodeToString(h[:8]))
}

// cleanCaches removes work files of clips not opened for two weeks.
func cleanCaches(root, keep string) {
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		p := filepath.Join(root, e.Name())
		if info, err := e.Info(); err == nil && p != keep && time.Since(info.ModTime()) > 14*24*time.Hour {
			_ = os.RemoveAll(p)
		}
	}
}

// loadTrail reads where the mouse was, in video pixels.
func (a *app) loadTrail() {
	if a.clip.Cursor == "" {
		return
	}
	c, err := recorder.LoadCursor(a.clip.Cursor)
	if err != nil || c.W <= 0 || c.H <= 0 {
		return
	}
	sx, sy := float64(a.info.Width)/float64(c.W), float64(a.info.Height)/float64(c.H)
	tr := &Trail{W: a.info.Width, H: a.info.Height, T: c.T}
	for i := range c.T {
		x, y := c.X[i], c.Y[i]
		if x >= 0 {
			x, y = int16(float64(x)*sx), int16(float64(y)*sy)
		}
		tr.X, tr.Y = append(tr.X, x), append(tr.Y, y)
	}
	a.trail = tr
}

// studioLang is the studio's own language when one was picked in it,
// otherwise the program's.
func studioLang(s config.Settings) string {
	if s.StudioLang == "ar" || s.StudioLang == "en" {
		return s.StudioLang
	}
	return s.Lang
}

// page is the studio page in the chosen language.
func (a *app) page() []byte {
	html := strings.Replace(pageHTML, "/*LOGO*/", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(logoPNG), 1)
	css := strings.Replace(pageCSS, "/*FONT*/", "data:font/ttf;base64,"+base64.StdEncoding.EncodeToString(fontTTF), 1)
	html = strings.Replace(html, "/*CSS*/", css, 1)
	js := "window.THEME = " + strconv.Quote(a.store.Get().Theme) + ";\n" + theme.JS + "\n" + packsJS + "\n" + stickersJS + "\n" + stickers2JS + "\n" + bumpersJS + "\n" + bumpers2JS + "\n" + part8JS + "\n" + part9JS + "\n" + part10JS + "\n" + part11JS + "\n" + part12JS + "\n" + pageJS
	if i18n.English() {
		html = strings.Replace(html, `<html lang="ar" dir="rtl">`, `<html lang="en" dir="ltr">`, 1)
		dict := strings.ReplaceAll(string(i18n.DictJSON()), "</", `<\/`)
		js = "window.I18N = " + dict + ";\n" + js
	}
	return []byte(strings.Replace(lockPage(html, js), "/*JS*/", js, 1))
}

func (a *app) emit(name string, data any) {
	if a.wv == nil || a.quit.Load() {
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	n, _ := json.Marshal(name)
	a.wv.Dispatch(func() { a.wv.Eval("window.stEvent && window.stEvent(" + string(n) + "," + string(b) + ")") })
}

// ffmpeg runs the engine for a job, reporting progress (0..1) from its
// -progress output against the expected length.
func (a *app) ffmpeg(ctx context.Context, args []string, length float64, progress func(float64)) (string, error) {
	return recorder.RunFFmpeg(ctx, args, func(line string) {
		if progress == nil || length <= 0 {
			return
		}
		if v, ok := strings.CutPrefix(line, "out_time_us="); ok {
			if us, err := strconv.ParseFloat(v, 64); err == nil {
				progress(math.Min(us/1e6/length, 1))
			}
		}
	})
}

// ---------------------------------------------------------------- media

// prepare makes what the timeline shows: each sound track as its own file
// (for the preview), its waveform, and a strip of pictures.
func (a *app) prepare() {
	a.mu.Lock()
	tracks := append([]Track(nil), a.proj.Tracks...)
	a.mu.Unlock()
	ctx := context.Background()
	go func() { // the pictures, while the sounds are made ready
		if sheet, count, cols := a.sheet(a.info.File, a.info.Duration); sheet != "" {
			a.emit("st_media", map[string]any{"kind": "strip", "url": a.srv.Add("sheet-"+cacheKey(a.info.File)+strconv.Itoa(cols), sheet), "count": count, "cols": cols})
		}
	}()
	for k, t := range tracks {
		out := filepath.Join(a.cache, fmt.Sprintf("a%d.m4a", t.Stream))
		if !fileOK(out) {
			tmp := out + ".part.m4a"
			args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", a.info.File, "-map", fmt.Sprintf("0:a:%d", t.Stream), "-vn"}
			_, err := a.ffmpeg(ctx, append(args[:len(args):len(args)], "-c", "copy", tmp), 0, nil)
			if err != nil { // a kind of sound this file can't hold as it is (videos from elsewhere)
				_, err = a.ffmpeg(ctx, append(args[:len(args):len(args)], "-c:a", "aac", "-b:a", "192k", tmp), 0, nil)
			}
			if err == nil {
				_ = os.Rename(tmp, out)
			}
		}
		if fileOK(out) {
			a.emit("st_media", map[string]any{"kind": "audio", "track": k, "url": a.srv.Add(fmt.Sprintf("a%d", t.Stream), out)})
			// the wave comes from the small sound file, not from the whole video
			if w := a.waveOf(out, 0, filepath.Join(a.cache, fmt.Sprintf("w%d.raw", t.Stream))); w != "" {
				a.emit("st_wave", map[string]any{"track": k, "rate": 50, "data": w})
			}
		}
	}
}

// sheet is a video's pictures for the timeline ("" when they can't be made).
func (a *app) sheet(file string, seconds float64) (path string, count, cols int) {
	a.sheetMu.Lock()
	defer a.sheetMu.Unlock()
	count, cols = sheetCount(seconds), sheetCols
	if a.trimMode { // quick trim shows them all in one row
		count, cols = min(count, 60), 60
	}
	path = filepath.Join(a.cache, fmt.Sprintf("sheet-%s-%dx%d.jpg", cacheKey(file), count, cols))
	for _, all := range []bool{false, true} {
		if fileOK(path) {
			break
		}
		if _, err := a.ffmpeg(context.Background(), sheetArgs(file, path, seconds, count, cols, all), 0, nil); err != nil {
			_ = os.Remove(path)
			config.Logf("studio: timeline pictures: %v", err)
		}
	}
	if !fileOK(path) {
		return "", 0, 0
	}
	return path, count, cols
}

func fileOK(p string) bool { st, err := os.Stat(p); return err == nil && st.Size() > 0 }

// waveOf is a sound's loudness 50 times a second (0..255), as base64
// (raw keeps the decoded sound).
func (a *app) waveOf(file string, stream int, raw string) string {
	if !fileOK(raw) {
		if _, err := a.ffmpeg(context.Background(), []string{"-hide_banner", "-loglevel", "error", "-y", "-i", file,
			"-map", fmt.Sprintf("0:a:%d", stream), "-ac", "1", "-ar", "2000", "-f", "s16le", raw}, 0, nil); err != nil {
			return ""
		}
	}
	b, err := os.ReadFile(raw)
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(loudness(b))
}

// fxPreview makes two 10-second pieces of a sound from the same moment,
// without and with its filters, for "Hear before and after". file "" is the
// clip itself (stream picks its sound track); otherwise a placed sound.
func (a *app) fxPreview(file string, stream int, at float64, fx AudioFx) map[string]any {
	a.fxMu.Lock()
	defer a.fxMu.Unlock()
	if file == "" {
		file = a.info.File
	}
	if !fileOK(file) || stream < 0 {
		return map[string]any{"ok": false}
	}
	chain := FxChain(fx.normalize())
	if chain == "" {
		chain = "anull"
	}
	// new names each time (the page may still be playing the last pair); the
	// pair before that is removed
	a.fxN++
	n := a.fxN
	name := func(k int, s string) string { return filepath.Join(a.cache, fmt.Sprintf("fx-%d-%s.wav", k, s)) }
	_ = os.Remove(name(n-2, "b"))
	_ = os.Remove(name(n-2, "a"))
	for _, old := range []string{"fx-before.wav", "fx-after.wav"} { // older versions' names
		_ = os.Remove(filepath.Join(a.cache, old))
	}
	before, after := name(n, "b"), name(n, "a")
	graph := fmt.Sprintf("[0:a:%d]aformat=sample_rates=48000:channel_layouts=stereo,asplit=2[b][a0];[a0]%s[a]", stream, chain)
	_, err := a.ffmpeg(context.Background(), []string{"-hide_banner", "-loglevel", "error", "-y",
		"-ss", f3(math.Max(at, 0)), "-t", "10", "-i", file, "-filter_complex", graph,
		"-map", "[b]", "-t", "10", before, "-map", "[a]", "-t", "10", after}, 0, nil)
	if err != nil || !fileOK(before) || !fileOK(after) {
		return map[string]any{"ok": false}
	}
	return map[string]any{"ok": true, "before": a.srv.Add(fmt.Sprintf("fx%db", n), before), "after": a.srv.Add(fmt.Sprintf("fx%da", n), after)}
}

// voiceSave turns a recorded voiceover into an .m4a among the project's files.
func (a *app) voiceSave(src string) map[string]any {
	defer os.Remove(src)
	_ = os.MkdirAll(a.assetsDir(), 0o755)
	dst := filepath.Join(a.assetsDir(), "voice-"+time.Now().Format("20060102-150405")+".m4a")
	_, err := a.ffmpeg(context.Background(), []string{"-hide_banner", "-loglevel", "error", "-y", "-i", src,
		"-vn", "-ac", "1", "-ar", "48000", "-c:a", "aac", "-b:a", "160k", dst}, 0, nil)
	if err != nil || !fileOK(dst) {
		return map[string]any{"ok": false}
	}
	return map[string]any{"ok": true, "file": dst, "url": a.urlFor(dst)}
}

// frame is a full-size picture of the clip at t (for the cover maker).
func (a *app) frame(t float64) (string, error) {
	a.frameMu.Lock()
	defer a.frameMu.Unlock()
	out := filepath.Join(a.cache, "frame.jpg")
	_, err := a.ffmpeg(context.Background(), []string{"-hide_banner", "-loglevel", "error", "-y", "-ss", f3(math.Max(t, 0)), "-i", a.info.File,
		"-frames:v", "1", "-q:v", "2", out}, 0, nil)
	return out, err
}

// proxy makes the opened clip's light copy (see light.go).
func (a *app) proxy() {
	out := filepath.Join(a.cache, "light.mp4")
	err := a.light(a.info.File, out, a.info.Duration, false, func(p float64) { a.emit("st_proxy", map[string]any{"pct": p}) })
	if err != nil {
		a.emit("st_proxy", map[string]any{"error": err.Error()})
		return
	}
	a.emit("st_proxy", map[string]any{"url": a.srv.Add("light", out)})
}

var errNoRoom = errors.New("room")

// light makes one light copy at a time, at a low priority: a game or a stream
// that is running comes first.
func (a *app) light(in, out string, dur float64, sound bool, progress func(float64)) error {
	a.lightMu.Lock()
	defer a.lightMu.Unlock()
	if fileOK(out) {
		return nil
	}
	if a.quit.Load() {
		return context.Canceled
	}
	if p, err := windows.UTF16PtrFromString(a.cache); err == nil {
		var free, all, allFree uint64
		if windows.GetDiskFreeSpaceEx(p, &free, &all, &allFree) == nil && !LightRoom(free, dur) {
			return errNoRoom
		}
	}
	enc, _, err := recorder.PickEncoder("h264")
	if err != nil {
		enc = "h264_mf"
	}
	tmp := strings.TrimSuffix(out, ".mp4") + ".part.mp4"
	run := func(gpu bool) error {
		last := time.Time{}
		_, err := recorder.RunFFmpegLow(context.Background(), LightArgs(in, tmp, enc, sound, gpu), func(line string) {
			if v, ok := strings.CutPrefix(line, "out_time_us="); ok && dur > 0 && time.Since(last) > 400*time.Millisecond {
				if us, err := strconv.ParseFloat(v, 64); err == nil {
					last = time.Now()
					progress(math.Min(math.Max(us/1e6/dur, 0), 1))
				}
			}
		})
		if err == nil && !fileOK(tmp) {
			err = errors.New("empty")
		}
		return err
	}
	began := time.Now()
	gpu := strings.HasSuffix(enc, "_nvenc")
	err = run(gpu)
	if err != nil && gpu {
		config.Logf("studio: light copy on the card alone: %v", err)
		gpu = false
		err = run(false)
	}
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		_ = os.Remove(tmp)
		config.Logf("studio: light copy: %v", err)
		return err
	}
	config.Logf("studio: light copy of %.0f s made in %.1f s (%s, card only: %v)", dur, time.Since(began).Seconds(), enc, gpu)
	return nil
}

// ---------------------------------------------------------------- assets

func (a *app) assetsDir() string { return filepath.Join(a.dataDir, "studio", "assets") }
func (a *app) musicDir() string  { return filepath.Join(a.dataDir, "studio", "music") }
func (a *app) sfxDir() string    { return filepath.Join(a.dataDir, "studio", "sfx") }

var moods = []string{"hype", "calm", "tutorial", "action"}

// serveable says a file may be given to the page: only the clip's own files
// and the studio's folders.
func (a *app) serveable(path string) bool {
	p := strings.ToLower(filepath.Clean(path))
	for _, d := range []string{a.assetsDir(), a.musicDir(), a.sfxDir()} {
		if strings.HasPrefix(p, strings.ToLower(filepath.Clean(d))+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

func (a *app) urlFor(path string) string {
	// pictures and sounds live in the studio's folders; videos are used from
	// where they are on the PC (only video files, for the preview)
	if (!a.serveable(path) && MediaKind(path) != "video") || !fileOK(path) {
		return ""
	}
	h := sha1.Sum([]byte(strings.ToLower(path)))
	return a.srv.Add("as-"+hex.EncodeToString(h[:8])+strings.ToLower(filepath.Ext(path)), path)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	return err
}

var audioExt = map[string]bool{".mp3": true, ".wav": true, ".m4a": true, ".ogg": true, ".flac": true, ".aac": true, ".opus": true}

func (a *app) musicList() map[string][]map[string]string {
	out := map[string][]map[string]string{}
	for _, m := range moods {
		dir := filepath.Join(a.musicDir(), m)
		_ = os.MkdirAll(dir, 0o755)
		entries, _ := os.ReadDir(dir)
		var list []map[string]string
		for _, e := range entries {
			if e.IsDir() || !audioExt[strings.ToLower(filepath.Ext(e.Name()))] {
				continue
			}
			p := filepath.Join(dir, e.Name())
			list = append(list, map[string]string{"file": p, "name": strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), "url": a.urlFor(p)})
		}
		sort.Slice(list, func(i, j int) bool { return list[i]["name"] < list[j]["name"] })
		out[m] = list
	}
	return out
}

// ---------------------------------------------------------------- export

// preset is one way to save.
type preset struct {
	w, h, fps int
	codec     string
	quality   string
	targetMB  float64
	suffix    string
	f         *Format // the owner's own choice of file type and settings
}

func (a *app) presetFor(name string, vertical bool) (preset, bool) {
	srcFPS := max(a.info.FPS, 24)
	land := func(h int) (int, int) {
		w := even(float64(h) * float64(a.info.Width) / float64(max(a.info.Height, 1)))
		return w, h
	}
	var p preset
	if js, own := strings.CutPrefix(name, "fmt:"); own { // a format from the page
		f, ok := ParseFormat(js)
		if !ok {
			return p, false
		}
		p = preset{fps: f.FPS, codec: f.Hardware(), suffix: cmp.Or(fileName(f.Name), strings.ToUpper(f.Ext)), f: f}
		if p.fps == 0 {
			p.fps = max(min(a.info.FPS, 240), 24)
		}
		if f.W > 0 { // the owner's own size
			cw, ch := a.info.Width, a.info.Height
			if vertical {
				cw, ch = 1080, 1920
			}
			p.w, p.h = f.Inner(cw, ch)
			return p, true
		}
		h := f.Height
		if vertical {
			if h == 0 {
				h = 1080
			}
			p.w, p.h = even(float64(h)), even(float64(h)*16/9)
			return p, true
		}
		if h == 0 {
			p.w, p.h = even(float64(a.info.Width)), even(float64(a.info.Height))
		} else {
			p.w, p.h = land(even(float64(h)))
		}
		return p, true
	}
	switch name {
	case "yt1080":
		p = preset{fps: min(srcFPS, 60), codec: "h264", quality: "high", suffix: "YouTube"}
		p.w, p.h = land(1080)
		if vertical {
			p.w, p.h = 1080, 1920
		}
	case "yt4k":
		p = preset{fps: min(srcFPS, 60), codec: "hevc", quality: "high", suffix: "YouTube 4K"}
		p.w, p.h = land(2160)
		if vertical {
			p.w, p.h = 2160, 3840
		}
	case "light":
		p = preset{fps: 30, codec: "h264", quality: "small", targetMB: 9.5, suffix: "Discord"}
		p.w, p.h = land(720)
		if vertical {
			p.w, p.h = 720, 1280
		}
	case "social":
		p = preset{fps: min(srcFPS, 60), codec: "h264", quality: "balanced", suffix: "TikTok"}
		p.w, p.h = land(1080)
		if vertical {
			p.w, p.h = 1080, 1920
		}
	default:
		return p, false
	}
	return p, true
}

// known is a file the page may open or show: one in the library, or saved now.
func (a *app) known(file string) string {
	if c, ok := a.lib.Get(file); ok {
		return c.File
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.saved[strings.ToLower(file)]
}

func (a *app) outFolder() string {
	if f := a.store.Get().StudioFolder; f != "" {
		if st, err := os.Stat(f); err == nil && st.IsDir() { // a drive that was taken out: the usual folder
			return f
		}
	}
	if f := a.store.Get().Rec.Folder; f != "" {
		return f
	}
	return filepath.Dir(a.info.File)
}

// newJob makes a work folder that the page can put drawn pictures in.
func (a *app) newJob() (string, string) {
	b := make([]byte, 6)
	_, _ = io.ReadFull(cryptoRand{}, b)
	id := "j" + hex.EncodeToString(b)
	dir := filepath.Join(os.TempDir(), "SmileStudio", id)
	_ = os.MkdirAll(dir, 0o755)
	a.mu.Lock()
	a.jobs[id] = dir
	a.mu.Unlock()
	return id, dir
}

func (a *app) jobDir(id string) string { a.mu.Lock(); defer a.mu.Unlock(); return a.jobs[id] }

func (a *app) endJob(id string) {
	a.mu.Lock()
	dir := a.jobs[id]
	delete(a.jobs, id)
	a.mu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

// begin claims the one-job-at-a-time slot.
func (a *app) begin() (context.Context, bool) {
	if !a.busy.CompareAndSwap(false, true) {
		return nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	return ctx, true
}

func (a *app) end() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.mu.Unlock()
	a.busy.Store(false)
}

func (a *app) addClip(out string, dur float64, w, h int, codec string, tracks []string, edited bool, kinds []string, trail *recorder.CursorTrail) recorder.Clip {
	c := recorder.Clip{File: out, Title: strings.TrimSuffix(filepath.Base(out), ".mp4"), Game: a.clip.Game,
		Date: time.Now().Format("2006-01-02 15:04"), Duration: dur, Tracks: tracks, Codec: codec, Width: w, Height: h,
		Edited: edited, Kinds: kinds, Cam: a.clip.Cam, FPS: a.info.FPS}
	if st, err := os.Stat(out); err == nil {
		c.Size = st.Size()
	}
	if trail != nil && !trail.Empty() {
		if p := recorder.CursorFile(a.dataDir, out); trail.Save(p) == nil {
			c.Cursor = p
		}
	}
	a.lib.Add(c)
	ui.NotifyRunning("lib", "refresh")
	return c
}

func (a *app) export(job string, p *Project, presetName string, m ExportMedia) {
	ctx, ok := a.begin()
	if !ok {
		a.emit("st_export", map[string]any{"error": i18n.T("فيه شغل ثاني قاعد يشتغل، انتظره يخلص.")})
		return
	}
	defer a.end()
	defer a.endJob(job)
	a.mu.Lock()
	if a.testStop != nil {
		a.testStop()
	}
	a.mu.Unlock()
	dir := a.jobDir(job)
	p.Source = a.info.File
	p.Normalize()
	folder := a.outFolder()
	_ = os.MkdirAll(folder, 0o755)
	if presetName == "copy" {
		a.exportCopy(ctx, p, folder, m)
		return
	}
	pr, ok := a.presetFor(presetName, p.Vertical.On)
	if !ok || dir == "" {
		a.emit("st_export", map[string]any{"error": "bad preset"})
		return
	}
	if pr.f != nil && pr.f.Ext == "gif" && p.OutDuration() > GIFMax {
		a.emit("st_export", map[string]any{"error": i18n.T("الصورة المتحركة تكون دقيقة أو أقل. قصّر الفيديو أو اختار صيغة فيديو.")})
		return
	}
	var enc string
	var noB bool
	var err error
	if pr.codec != "" { // the graphics card's encoder
		enc, noB, err = recorder.PickEncoder(pr.codec)
		if err != nil {
			_, msg := encoderMessage(err)
			a.emit("st_export", map[string]any{"error": msg})
			return
		}
	}
	ext := "mp4"
	if pr.f != nil {
		ext = pr.f.Ext
	}
	o := ExportOpts{Format: pr.f, OW: pr.w, OH: pr.h, FPS: pr.fps, Encoder: enc, NoB: noB, Quality: pr.quality, TargetMB: pr.targetMB,
		HWDecode: true, GraphFile: filepath.Join(dir, "graph.txt"), GraphFlag: "-/filter_complex", VideoArgs: recorder.VideoArgs}
	for id, fl := range m.Overlays {
		list := filepath.Join(dir, "ov_"+safeFile(id)+".txt")
		if err := ConcatList(list, joinAll(dir, fl.Files), fl.Durs); err == nil && len(fl.Files) > 0 {
			o.Overlays = append(o.Overlays, OverlayMedia{ID: id, List: list, Files: joinAll(dir, fl.Files), Durs: fl.Durs})
		}
	}
	for _, ov := range p.Overlays { // pictures the owner added as moving GIFs
		if ov.Kind == "image" && strings.EqualFold(filepath.Ext(ov.Src), ".gif") && a.serveable(ov.Src) {
			o.Overlays = append(o.Overlays, OverlayMedia{ID: ov.ID, GIF: ov.Src})
		}
	}
	for id, pm := range m.Pips {
		om := OverlayMedia{ID: id}
		if pm.Mask != "" {
			om.Mask = filepath.Join(dir, safeFile(pm.Mask))
		}
		if pm.Frame != "" {
			om.Frame = filepath.Join(dir, safeFile(pm.Frame))
		}
		o.Overlays = append(o.Overlays, om)
	}
	o.Backs = map[string]string{}
	for id, f := range m.Backs {
		if q := filepath.Join(dir, safeFile(f)); fileOK(q) {
			o.Backs[id] = q
		}
	}
	o.Luts = map[string]string{}
	for id, key := range m.LutOf {
		path := filepath.Join(dir, "lut_"+safeFile(key)+".cube")
		if !fileOK(path) {
			if err := WriteCube(path, m.Luts[key]); err != nil {
				a.emit("st_export", map[string]any{"error": i18n.T("ما قدرنا نجهّز الألوان للحفظ.")})
				return
			}
		}
		o.Luts[id] = path
	}
	if len(m.Captions.Files) > 0 {
		list := filepath.Join(dir, "captions.txt")
		if ConcatList(list, joinAll(dir, m.Captions.Files), m.Captions.Durs) == nil {
			o.CaptionList, o.CaptionY = list, m.CapY
			o.CapFiles, o.CapDurs = joinAll(dir, m.Captions.Files), m.Captions.Durs
		}
	}
	for i := range p.Audio { // only the studio's own sound files
		if !a.serveable(p.Audio[i].File) {
			p.Audio[i].File = ""
		}
	}
	base := strings.TrimSuffix(filepath.Base(a.info.File), filepath.Ext(a.info.File))
	out := recorder.UniquePath(filepath.Join(folder, saveName(base, m, pr.suffix)+"."+ext))
	o.Out = out + ".saving." + ext
	zoom := ZoomPath(a.trail, p.Zoom.Regions, p.Zoom.Level, p.Width, p.Height, p.Duration)
	dur := p.OutDuration()
	start := time.Now()
	o.Starts = a.streamStarts(ctx, p)
	err = a.fastSave(ctx, p, o, zoom, dir, folder, func(f float64) {
		eta := 0.0
		if f > 0.02 {
			eta = time.Since(start).Seconds() * (1 - f) / f
		}
		a.emit("st_export", map[string]any{"pct": f, "eta": eta})
	})
	if err != nil {
		_ = os.Remove(o.Out)
		if errors.Is(err, context.Canceled) {
			a.emit("st_export", map[string]any{"cancelled": true})
			return
		}
		config.Logf("%s %v", i18n.T("التصدير ما كمل:"), err)
		a.emit("st_export", map[string]any{"error": i18n.T("التصدير ما كمل. التفاصيل بالسجل.")})
		return
	}
	if err := os.Rename(o.Out, out); err != nil {
		a.emit("st_export", map[string]any{"error": err.Error()})
		return
	}
	codec := "h264"
	if strings.HasPrefix(enc, "hevc") {
		codec = "hevc"
	}
	a.mu.Lock()
	a.saved[strings.ToLower(out)] = out
	a.mu.Unlock()
	var c recorder.Clip
	if pr.f != nil && (pr.f.AudioOnly() || ext == "gif") { // not a video: it stays out of the library
		c = recorder.Clip{File: out}
	} else {
		if pr.f != nil {
			codec = pr.f.VCodec
			if pr.codec != "" {
				codec = map[bool]string{true: "hevc", false: "h264"}[strings.HasPrefix(enc, "hevc")]
				if strings.Contains(enc, "av1") {
					codec = "av1"
				}
			}
		}
		w, h := pr.w, pr.h
		if pr.f != nil && pr.f.W > 0 {
			w, h = pr.f.W, pr.f.H
		}
		c = a.addClip(out, dur, w, h, codec, []string{"Mix"}, true, []string{"mix"}, nil)
	}
	config.Logf(i18n.T("انحفظ المونتاج: %s"), out)
	a.emit("st_export", map[string]any{"done": true, "clip": c, "secs": time.Since(start).Seconds(), "note": a.saveNote(out, m)})
}

// sizeTest tells the page how big the file will be, from parts of the video
// saved the same way. A new test, or saving, stops the one before.
func (a *app) sizeTest(key string, p *Project, name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	a.mu.Lock()
	if a.testStop != nil {
		a.testStop()
	}
	a.testStop = cancel
	a.mu.Unlock()
	fail := func() {
		if ctx.Err() != context.Canceled {
			a.emit("st_size", map[string]any{"key": key, "error": true})
		}
	}
	p.Source = a.info.File
	p.Normalize()
	pr, ok := a.presetFor(name, p.Vertical.On)
	if !ok || a.busy.Load() || (pr.f != nil && pr.f.AudioOnly()) {
		fail()
		return
	}
	var enc string
	var noB bool
	if pr.codec != "" {
		var err error
		if enc, noB, err = recorder.PickEncoder(pr.codec); err != nil {
			fail()
			return
		}
	}
	ext := "mp4"
	if pr.f != nil {
		ext = pr.f.Ext
	}
	tmp, err := os.CreateTemp(a.cache, "size-*."+ext)
	if err != nil {
		fail()
		return
	}
	out := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(out)
	args, length := BuildSizeTest(p, ExportOpts{Format: pr.f, OW: pr.w, OH: pr.h, FPS: pr.fps, Encoder: enc, NoB: noB, Quality: pr.quality, TargetMB: pr.targetMB,
		HWDecode: true, VideoArgs: recorder.VideoArgs, Out: out})
	if args == nil {
		fail()
		return
	}
	if _, err := a.ffmpeg(ctx, args, 0, nil); err != nil {
		fail()
		return
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() == 0 {
		fail()
		return
	}
	a.emit("st_size", map[string]any{"key": key, "mb": WholeMB(st.Size(), length, p, pr.f)})
}

// saveNote writes the text file next to a saved video and lets the page open it.
func (a *app) saveNote(video string, m ExportMedia) string {
	f, err := writeNote(video, m.Title, m.Note)
	if err != nil {
		config.Logf("%s %v", i18n.T("ما قدرنا نحفظ ملف النوتة:"), err)
		return ""
	}
	if f != "" {
		a.mu.Lock()
		a.saved[strings.ToLower(f)] = f
		a.mu.Unlock()
	}
	return f
}

// exportCopy saves the kept pieces without making the picture again.
func (a *app) exportCopy(ctx context.Context, p *Project, folder string, m ExportMedia) {
	if !p.OnlyCuts() {
		a.emit("st_export", map[string]any{"error": i18n.T("الحفظ بدون إعادة ضغط ينفع بس للقص. فيه تعديلات ثانية، اختار جودة ثانية.")})
		return
	}
	base := strings.TrimSuffix(filepath.Base(a.info.File), filepath.Ext(a.info.File))
	out := recorder.UniquePath(filepath.Join(folder, saveName(base, m, i18n.T("مونتاج"))+".mp4"))
	tmp := out + ".saving.mp4"
	list := filepath.Join(a.cache, "copy.txt")
	var b strings.Builder
	b.WriteString("ffconcat version 1.0\n")
	q := "'" + strings.ReplaceAll(a.info.File, "'", `'\''`) + "'"
	for _, s := range p.Segments {
		fmt.Fprintf(&b, "file %s\ninpoint %s\noutpoint %s\n", q, f3(s.In), f3(s.Out))
	}
	_ = os.WriteFile(list, []byte(b.String()), 0o644)
	args := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y", "-f", "concat", "-safe", "0", "-i", list,
		"-map", "0", "-c", "copy", "-avoid_negative_ts", "make_zero"}
	if a.probe.VCodec == "hevc" {
		args = append(args, "-tag:v", "hvc1")
	}
	args = append(args, "-movflags", "+faststart", tmp)
	dur := p.OutDuration()
	start := time.Now()
	_, err := a.ffmpeg(ctx, args, dur, func(f float64) { a.emit("st_export", map[string]any{"pct": f}) })
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		_ = os.Remove(tmp)
		if errors.Is(err, context.Canceled) {
			a.emit("st_export", map[string]any{"cancelled": true})
			return
		}
		config.Logf("%s %v", i18n.T("التصدير ما كمل:"), err)
		a.emit("st_export", map[string]any{"error": i18n.T("التصدير ما كمل. التفاصيل بالسجل.")})
		return
	}
	c := a.addClip(out, dur, a.info.Width, a.info.Height, a.clip.Codec, a.info.Tracks, true, a.info.Kinds, nil)
	a.emit("st_export", map[string]any{"done": true, "clip": c, "secs": time.Since(start).Seconds(), "note": a.saveNote(out, m)})
}

// trim is the quick trim: one stretch, kept with every track.
func (a *app) trim(in, out float64, exact bool) {
	ctx, ok := a.begin()
	if !ok {
		return
	}
	defer a.end()
	in, out = math.Max(0, in), math.Min(out, a.info.Duration)
	if out-in < 0.3 {
		a.emit("st_trim", map[string]any{"error": i18n.T("المقطع قصير جداً.")})
		return
	}
	folder := filepath.Dir(a.info.File)
	base := strings.TrimSuffix(filepath.Base(a.info.File), filepath.Ext(a.info.File))
	dst := recorder.UniquePath(filepath.Join(folder, base+" ("+i18n.T("قص")+").mp4"))
	tmp := dst + ".saving.mp4"
	args := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y"}
	if exact {
		args = append(args, "-hwaccel", "auto")
	}
	args = append(args, "-ss", f3(in), "-to", f3(out), "-i", a.info.File, "-map", "0")
	codec := a.probe.VCodec
	if exact {
		want := map[string]string{"hevc": "hevc", "av1": "av1"}[codec]
		if want == "" {
			want = "h264"
		}
		enc, noB, err := recorder.PickEncoder(want)
		if err != nil {
			_, msg := encoderMessage(err)
			a.emit("st_trim", map[string]any{"error": msg})
			return
		}
		args = append(args, recorder.VideoArgs(enc, "high", a.info.FPS, a.info.Height, noB)...)
		args = append(args, "-c:a", "aac", "-b:a", "192k")
		codec = map[bool]string{true: "hevc", false: codec}[strings.HasPrefix(enc, "hevc")]
	} else {
		args = append(args, "-c", "copy", "-avoid_negative_ts", "make_zero")
	}
	if codec == "hevc" {
		args = append(args, "-tag:v", "hvc1")
	}
	args = append(args, "-movflags", "+faststart", tmp)
	_, err := a.ffmpeg(ctx, args, out-in, func(f float64) { a.emit("st_trim", map[string]any{"pct": f}) })
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
		if errors.Is(err, context.Canceled) {
			a.emit("st_trim", map[string]any{"cancelled": true})
			return
		}
		config.Logf("%s %v", i18n.T("القص ما كمل:"), err)
		a.emit("st_trim", map[string]any{"error": i18n.T("القص ما كمل. التفاصيل بالسجل.")})
		return
	}
	var trail *recorder.CursorTrail
	if a.clip.Cursor != "" {
		if c, err := recorder.LoadCursor(a.clip.Cursor); err == nil {
			w := c.Window(in, out)
			trail = &w
		}
	}
	codecName := map[string]string{"hevc": "hevc", "av1": "av1"}[codec]
	if codecName == "" {
		codecName = "h264"
	}
	c := a.addClip(dst, out-in, a.info.Width, a.info.Height, codecName, a.info.Tracks, true, a.info.Kinds, trail)
	config.Logf(i18n.T("انحفظ المقطع المقصوص: %s"), dst)
	a.emit("st_trim", map[string]any{"done": true, "clip": c})
}

func encoderMessage(err error) (string, string) {
	if errors.Is(err, recorder.ErrNoEngine) {
		return "no_engine", i18n.T("محرّك الفيديو مب موجود. ثبّت البرنامج من جديد.")
	}
	return "no_encoder", i18n.T("ما قدرنا نشغّل الضغط على كرت الشاشة. حدّث تعريف الكرت وجرّب مرة ثانية.")
}

func joinAll(dir string, files []string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = filepath.Join(dir, safeFile(f))
	}
	return out
}

func safeFile(s string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			return r
		}
		return '_'
	}, s)
}

// ---------------------------------------------------------------- analysis

// silence finds what the silence remover would cut, inside the kept pieces.
func (a *app) silence(p *Project, needStill bool, minLen float64) {
	ctx, ok := a.begin()
	if !ok {
		return
	}
	defer a.end()
	track := p.MicTrack()
	if track < 0 && len(p.Tracks) > 0 {
		track = 0
	}
	var quiet []Range
	if track >= 0 {
		a.emit("st_silence", map[string]any{"step": "audio"})
		log, err := a.ffmpeg(ctx, []string{"-hide_banner", "-nostats", "-i", a.info.File, "-map", fmt.Sprintf("0:a:%d", p.Tracks[track].Stream),
			"-af", fmt.Sprintf("silencedetect=noise=-38dB:d=%s", f3(minLen)), "-f", "null", "-"}, 0, nil)
		if err != nil {
			a.emit("st_silence", map[string]any{"error": err.Error()})
			return
		}
		quiet = ParseDetect(log, a.info.Duration, false)
	} else {
		quiet = []Range{{From: 0, To: a.info.Duration}}
	}
	var still []Range
	if needStill {
		a.emit("st_silence", map[string]any{"step": "video"})
		log, err := a.ffmpeg(ctx, []string{"-hide_banner", "-nostats", "-hwaccel", "auto", "-i", a.info.File, "-map", "0:v:0",
			"-vf", fmt.Sprintf("scale=320:-2,freezedetect=n=0.004:d=%s", f3(minLen)), "-f", "null", "-"}, a.info.Duration,
			func(f float64) { a.emit("st_silence", map[string]any{"step": "video", "pct": f}) })
		if err != nil {
			a.emit("st_silence", map[string]any{"error": err.Error()})
			return
		}
		still = ParseDetect(log, a.info.Duration, true)
	}
	var kept []Range
	for _, s := range p.Segments {
		if s.Src == "" { // dead time is found in the opened clip only
			kept = append(kept, Range{From: s.In, To: s.Out})
		}
	}
	cuts := intersect(DeadTime(quiet, still, needStill, minLen, 0.25, a.info.Duration), kept)
	total := 0.0
	for _, c := range cuts {
		total += c.To - c.From
	}
	a.emit("st_silence", map[string]any{"done": true, "cuts": cuts, "total": total})
}

// cryptoRand reads random bytes for job names.
type cryptoRand struct{}

func (cryptoRand) Read(b []byte) (int, error) { return randRead(b) }

// ---------------------------------------------------------------- bindings

func (a *app) bind() {
	b := func(name string, fn any) {
		if err := a.wv.Bind(name, fn); err != nil {
			config.Logf("bind %s: %v", name, err)
		}
	}
	b("stInit", func() map[string]any {
		a.mu.Lock()
		p := a.proj
		a.mu.Unlock()
		urls := map[string]string{}
		for _, o := range p.Overlays {
			if o.Kind == "image" {
				urls[o.Src] = a.urlFor(o.Src)
			}
		}
		for _, au := range p.Audio {
			urls[au.File] = a.urlFor(au.File)
		}
		for _, m := range p.Media {
			urls[m.File] = a.urlFor(m.File)
		}
		if !a.empty {
			go a.prepare()
		}
		cam := a.info.Cam
		return map[string]any{
			"project": p, "trim": a.trimMode, "smart": openSmart, "urls": urls, "empty": a.empty, "fresh": a.fresh,
			"clip": map[string]any{"file": a.info.File, "title": a.clip.Title, "game": a.clip.Game, "duration": a.info.Duration,
				"w": a.info.Width, "h": a.info.Height, "fps": a.info.FPS, "codec": a.probe.VCodec, "tracks": a.info.Tracks,
				"cam": cam, "markers": a.clip.Markers, "src": a.srv.Base() + "f/src"},
			"cursor": a.trail != nil, "folder": a.outFolder(), "whisper": whisperState(a.dataDir),
			"capOpt": CapOpts{Model: a.store.Get().CapModel, Words: a.store.Get().CapWords, Fixes: a.store.Get().CapFixes},
			"panels": a.store.Get().StudioPanels, "brand": a.store.Get().StudioBrand, "formats": a.store.Get().StudioFormats, "styles": a.store.Get().StudioStyles, "titles": a.store.Get().StudioTitles,
			"keys": a.store.Get().StudioKeys, "view": a.loadView(),
			"cpus": runtime.NumCPU(), "projectPath": a.projPath,
		}
	})
	b("stSave", func(p Project) bool {
		if a.empty {
			return true
		}
		p.Source = a.info.File
		p.Duration = a.info.Duration
		p.Normalize()
		a.mu.Lock()
		a.edits++
		path := a.projPath
		a.proj = &p
		keep := time.Since(a.lastVer) >= 10*time.Minute // an automatic version every ten minutes of editing
		if keep {
			a.lastVer = time.Now()
		}
		a.mu.Unlock()
		if keep {
			_ = AddVersion(a.dataDir, &p, "auto", time.Now())
		}
		if path != "" { // a saved project keeps itself up to date
			if err := WriteProjectFile(path, projTitle(path), &p, time.Now()); err != nil {
				config.Logf("studio: project file: %v", err)
			}
		}
		return p.Save(a.draft) == nil
	})
	b("stReset", func() *Project {
		a.mu.Lock()
		old := a.proj
		a.mu.Unlock()
		_ = AddVersion(a.dataDir, old, "reset", time.Now()) // the editing can still be brought back
		_ = os.Remove(a.draft)
		p := New(a.info)
		a.mu.Lock()
		a.proj = p
		a.mu.Unlock()
		return p
	})
	a.bindProjects(b)
	a.bindMedia(b)
	a.bindWatch(b)
	a.bindSaving(b)
	a.bindEmpty(b)
	b("stZoomPath", func(regions []Range, level float64) []ZoomPart {
		return ZoomPath(a.trail, regions, level, a.info.Width, a.info.Height, a.info.Duration)
	})
	b("stAutoZoom", func() []Range { return AutoZoomRegions(a.trail, a.info.Duration) })
	b("stProxy", func() { go a.proxy() })
	b("stSilence", func(p Project, needStill bool, minLen float64) {
		p.Source, p.Duration = a.info.File, a.info.Duration
		p.Normalize()
		go a.silence(&p, needStill, math.Min(math.Max(minLen, 0.1), 60))
	})
	b("stExportPlan", func(name string, vertical bool) map[string]any {
		if name == "copy" {
			id, _ := a.newJob()
			return map[string]any{"ok": true, "job": id, "w": a.info.Width, "h": a.info.Height, "fps": a.info.FPS}
		}
		pr, ok := a.presetFor(name, vertical)
		if !ok {
			return map[string]any{"ok": false}
		}
		id, _ := a.newJob()
		return map[string]any{"ok": true, "job": id, "w": pr.w, "h": pr.h, "fps": pr.fps}
	})
	b("stSizeTest", func(key string, p Project, name string) {
		p.Duration = a.info.Duration
		go a.sizeTest(key, &p, name)
	})
	b("stExportRun", func(job string, p Project, preset string, m ExportMedia) {
		p.Duration = a.info.Duration
		go a.export(job, &p, preset, m)
	})
	b("stCancel", func() {
		a.mu.Lock()
		if a.cancel != nil {
			a.cancel()
		}
		a.mu.Unlock()
	})
	b("stJobEnd", func(job string) { a.endJob(job) })
	b("stTrim", func(in, out float64, exact bool) { go a.trim(in, out, exact) })
	b("stOpen", func(file string) {
		if f := a.known(file); f != "" {
			winsys.OpenURL(f)
		}
	})
	b("stReveal", func(file string) {
		if f := a.known(file); f != "" {
			w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr("explorer.exe"), w32.StrPtr(`/select,"`+f+`"`), 0, w32.SW_SHOWNORMAL)
		}
	})
	b("stOpenURL", func(url string) {
		if strings.HasPrefix(url, "https://") {
			winsys.OpenURL(url)
		}
	})
	b("stCoverSave", func(job, name string) map[string]any {
		dir := a.jobDir(job)
		ext, what := ".png", i18n.T("غلاف")
		if fileOK(filepath.Join(dir, "cover.jpg")) {
			ext, what = ".jpg", i18n.T("صورة مصغرة")
		}
		src := filepath.Join(dir, "cover"+ext)
		if dir == "" || !fileOK(src) {
			return map[string]any{"ok": false}
		}
		base := strings.TrimSuffix(filepath.Base(a.info.File), filepath.Ext(a.info.File))
		out := recorder.UniquePath(filepath.Join(a.outFolder(), base+" - "+what+ext))
		err := copyFile(src, out)
		a.endJob(job)
		if err != nil {
			return map[string]any{"ok": false}
		}
		w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr("explorer.exe"), w32.StrPtr(`/select,"`+out+`"`), 0, w32.SW_SHOWNORMAL)
		return map[string]any{"ok": true, "file": out}
	})
	b("stImport", func(kind string) map[string]any {
		desc, pat := i18n.T("صور"), "*.png;*.gif;*.jpg;*.jpeg;*.webp"
		if kind == "audio" {
			desc, pat = i18n.T("ملفات صوت"), "*.mp3;*.wav;*.m4a;*.ogg;*.flac;*.aac;*.opus"
		}
		src, ok := winsys.PickOpenFile(i18n.T("اختار ملف"), desc, pat)
		if !ok {
			return map[string]any{"ok": false}
		}
		h := sha1.Sum([]byte(strings.ToLower(src)))
		dst := filepath.Join(a.assetsDir(), hex.EncodeToString(h[:6])+"-"+safeFile(filepath.Base(src)))
		if err := copyFile(src, dst); err != nil {
			return map[string]any{"ok": false}
		}
		return map[string]any{"ok": true, "file": dst, "name": strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)), "url": a.urlFor(dst)}
	})
	b("stMusic", func() map[string][]map[string]string { return a.musicList() })
	b("stMusicFolder", func(mood string) {
		for _, m := range moods {
			if m == mood {
				dir := filepath.Join(a.musicDir(), m)
				_ = os.MkdirAll(dir, 0o755)
				winsys.OpenURL(dir)
			}
		}
	})
	b("stMusicImport", func(mood string) map[string]any {
		ok := false
		for _, m := range moods {
			ok = ok || m == mood
		}
		if !ok {
			return map[string]any{"ok": false}
		}
		src, picked := winsys.PickOpenFile(i18n.T("اختار ملف"), i18n.T("ملفات صوت"), "*.mp3;*.wav;*.m4a;*.ogg;*.flac;*.aac;*.opus")
		if !picked {
			return map[string]any{"ok": false}
		}
		dst := filepath.Join(a.musicDir(), mood, filepath.Base(src))
		if err := copyFile(src, dst); err != nil {
			return map[string]any{"ok": false}
		}
		return map[string]any{"ok": true, "music": a.musicList()}
	})
	b("stSFX", func() []map[string]any {
		list, err := MakeSFX(a.sfxDir())
		if err != nil {
			return nil
		}
		for _, s := range list {
			s["url"] = a.urlFor(s["file"].(string))
		}
		return list
	})
	// the studio's own language (the program keeps its own); the page loads again
	b("stSetLang", func(lang string) bool {
		if lang != "ar" && lang != "en" {
			return false
		}
		a.store.Update(func(s *config.Settings) { s.StudioLang = lang })
		i18n.SetLang(lang)
		title := i18n.T("الاستوديو") + " — " + a.clip.Title
		if a.trimMode {
			title = i18n.T("قص سريع") + " — " + a.clip.Title
		}
		a.wv.SetTitle(title)
		return true
	})
	// voiceover: the page records the mic and sends the pieces as they come
	b("stVoiceStart", func() bool {
		a.voiceMu.Lock()
		defer a.voiceMu.Unlock()
		if a.voiceF != nil {
			a.voiceF.Close()
		}
		f, err := os.Create(filepath.Join(a.cache, "voice-rec.webm"))
		a.voiceF = f
		return err == nil
	})
	b("stVoiceChunk", func(b64 string) bool {
		data, err := base64.StdEncoding.DecodeString(b64)
		a.voiceMu.Lock()
		defer a.voiceMu.Unlock()
		if err != nil || a.voiceF == nil {
			return false
		}
		_, err = a.voiceF.Write(data)
		return err == nil
	})
	b("stVoiceDone", func(keep bool) {
		a.voiceMu.Lock()
		f := a.voiceF
		a.voiceF = nil
		a.voiceMu.Unlock()
		if f == nil {
			return
		}
		f.Close()
		src := f.Name()
		if !keep {
			_ = os.Remove(src)
			return
		}
		go func() { a.emit("st_voice", a.voiceSave(src)) }()
	})
	b("stFxPreview", func(file string, stream int, at float64, fx AudioFx) {
		go func() { a.emit("st_fxprev", a.fxPreview(file, stream, at, fx)) }()
	})
	b("stWhisperGet", func(gpu bool) { go a.whisperDownload(gpu) })
	b("stWhisperCancel", func() { whisperCancel() })
	b("stCaptions", func(p Project, track int, lang string, opt CapOpts) {
		p.Source, p.Duration = a.info.File, a.info.Duration
		p.Normalize()
		if opt.Model != "normal" {
			opt.Model = "gulf"
		}
		a.store.Update(func(s *config.Settings) { s.CapModel, s.CapWords = opt.Model, opt.Words })
		go a.captions(&p, track, lang, opt)
	})
	b("stCapWords", func(words string) {
		a.store.Update(func(s *config.Settings) { s.CapWords = words })
	})
	b("stPanels", func(p config.StudioPanels) {
		p.Nav = max(0, min(p.Nav, 600))
		if len(p.Open) > 40 {
			p.Open = ""
		}
		p.Rail, p.Insp, p.TL = max(0, min(p.Rail, 2000)), max(0, min(p.Insp, 2000)), max(0, min(p.TL, 3000))
		if len(p.Rows) > 100 {
			p.Rows = nil
		}
		a.store.Update(func(s *config.Settings) { s.StudioPanels = p })
	})
	// what the owner typed for intros and outros (the page's own JSON)
	b("stTheme", func(js string) {
		if len(js) < 200 && json.Valid([]byte(js)) {
			a.store.Update(func(s *config.Settings) { s.Theme = js })
			ui.NotifyRunning("theme", "")
		}
	})
	b("stThemeGet", func() string { a.store.Refresh(); return a.store.Get().Theme })
	b("stFormats", func(js string) {
		if len(js) < 256<<10 && json.Valid([]byte(js)) {
			a.store.Update(func(s *config.Settings) { s.StudioFormats = js })
		}
	})
	b("stSuggest", func(id int, qs []string) {
		go func() {
			ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
			defer stop()
			a.emit("st_suggest", map[string]any{"id": id, "lists": Suggest(ctx, suggestURL, qs)})
		}()
	})
	b("stTrends", func(id int, geo string) {
		go func() {
			ctx, stop := context.WithTimeout(context.Background(), 9*time.Second)
			defer stop()
			steam := make(chan []string, 1)
			go func() {
				l, err := SteamTop(ctx, steamTopURL)
				if err != nil {
					config.Logf("steam list: %v", err)
				}
				steam <- l
			}()
			l, err := TrendsNear(ctx, trendsURL, geo)
			if err != nil {
				config.Logf("trends: %v", err)
			}
			a.emit("st_trends", map[string]any{"id": id, "list": l, "steam": <-steam})
		}()
	})
	b("stSearches", func(id int, qs []string) { // what people search for about a kind of video
		go func() {
			ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
			defer stop()
			a.emit("st_searches", map[string]any{"id": id, "lists": Suggest(ctx, suggestURL, qs)})
		}()
	})
	b("stTitles", func(js string) {
		if len(js) < 128<<10 && json.Valid([]byte(js)) {
			a.store.Update(func(s *config.Settings) { s.StudioTitles = js })
		}
	})
	b("stStyles", func(js string) bool {
		if len(js) >= 512<<10 || !json.Valid([]byte(js)) {
			return false
		}
		a.store.Update(func(s *config.Settings) { s.StudioStyles = js })
		return true
	})
	b("stBrand", func(js string) {
		if len(js) < 64<<10 && json.Valid([]byte(js)) {
			a.store.Update(func(s *config.Settings) { s.StudioBrand = js })
		}
	})
	b("stCapFixes", func(fixes [][2]string) {
		if len(fixes) > 200 {
			fixes = fixes[len(fixes)-200:]
		}
		a.store.Update(func(s *config.Settings) { s.CapFixes = fixes })
	})
}
