//go:build windows

package studio

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/winsys"
)

func randRead(b []byte) (int, error) { return rand.Read(b) }

// Captions are written by Whisper (whisper.cpp, MIT licence), which runs on
// this PC: the program and its language model are downloaded the first time
// (from whisper.cpp's GitHub releases and its Hugging Face page), then
// everything works offline.

const (
	whisperModel = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin"
	modelName    = "ggml-large-v3-turbo-q5_0.bin"
	// The same model trained on Arabic dialects, Gulf among them
	// (oddadmix/whisper-large-v3-turbo-arabic-dialectal, Apache-2.0), in
	// whisper.cpp's format. Downloaded the first time it is picked.
	gulfModelURL  = "https://huggingface.co/linkstar612/polyvox-whisper-ggml/resolve/main/ggml-oddadmix-ar-turbo-q8_0.bin"
	gulfModelName = "ggml-oddadmix-ar-turbo-q8_0.bin"

	// the exact files these addresses gave when they were chosen: anything
	// else is thrown away
	whisperModelSHA = "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2"
	gulfModelSHA    = "e6d57cd0897b7bd1b84c4e4172ba551b181bac8c4e3489cb488ff4ed4594dd9f"
)

func gulfPath(dataDir string) string {
	return filepath.Join(whisperDir(dataDir), "models", gulfModelName)
}

// whisperHelp is what the Whisper program says it can do (its -h text), so
// newer options are passed only to builds that know them.
var whisperHelp struct {
	mu   sync.Mutex
	exe  string
	text string
}

func whisperKnows(exe, flag string) bool {
	whisperHelp.mu.Lock()
	defer whisperHelp.mu.Unlock()
	if whisperHelp.exe != exe {
		c := exec.Command(exe, "-h")
		c.Dir = filepath.Dir(exe)
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		out, _ := c.CombinedOutput()
		whisperHelp.exe, whisperHelp.text = exe, string(out)
	}
	return strings.Contains(whisperHelp.text, flag)
}

func whisperDir(dataDir string) string { return filepath.Join(dataDir, "whisper") }

// whisperExe finds whisper-cli.exe in the downloaded program (GPU build first).
func whisperExe(dataDir string) (string, bool) {
	for _, sub := range []string{"gpu", "cpu"} {
		var found string
		_ = filepath.WalkDir(filepath.Join(whisperDir(dataDir), sub), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), "whisper-cli.exe") {
				found = p
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found, sub == "gpu"
		}
	}
	return "", false
}

func modelPath(dataDir string) string { return filepath.Join(whisperDir(dataDir), "models", modelName) }

// hasNVIDIA says the GPU build of Whisper can be used: any NVIDIA card counts,
// even when the processor's own graphics are listed after it.
func hasNVIDIA() bool {
	for _, n := range winsys.DisplayAdapters() {
		if strings.Contains(strings.ToUpper(n), "NVIDIA") {
			return true
		}
	}
	return false
}

func whisperState(dataDir string) map[string]any {
	exe, gpu := whisperExe(dataDir)
	return map[string]any{"ready": exe != "" && fileOK(modelPath(dataDir)), "gpu": gpu, "nvidia": hasNVIDIA(),
		"program": exe != "", "model": fileOK(modelPath(dataDir)), "gulf": fileOK(gulfPath(dataDir))}
}

var whisperJob struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func whisperCancel() {
	whisperJob.mu.Lock()
	if whisperJob.cancel != nil {
		whisperJob.cancel()
	}
	whisperJob.mu.Unlock()
}

// download saves url to dst, reporting progress; size and sha256 are checked
// when known.
func download(ctx context.Context, url, dst string, size int64, sum string, progress func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", config.AppName+"/"+config.Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	total := resp.ContentLength
	if size > 0 && total > 0 && total != size {
		return errors.New("download: unexpected size")
	}
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 1<<20)
	last := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			h.Write(buf[:n])
			done += int64(n)
			if time.Since(last) > 250*time.Millisecond {
				progress(done, total)
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			_ = os.Remove(tmp)
			return rerr
		}
	}
	f.Close()
	if total > 0 && done != total {
		_ = os.Remove(tmp)
		return errors.New("download: incomplete")
	}
	if sum != "" && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sum) {
		_ = os.Remove(tmp)
		return errors.New("download: the file doesn't match its checksum")
	}
	return os.Rename(tmp, dst)
}

func unzip(src, dir string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		p := filepath.Join(dir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(filepath.Clean(p), filepath.Clean(dir)+string(os.PathSeparator)) {
			continue // a path that leaves the folder
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(p, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		r, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(p)
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(w, r)
		r.Close()
		w.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// whisperDownload gets the Whisper program (GPU build on NVIDIA cards) and
// the language model.
func (a *app) whisperDownload(gpu bool) {
	ctx, cancel := context.WithCancel(context.Background())
	whisperJob.mu.Lock()
	if whisperJob.cancel != nil {
		whisperJob.mu.Unlock()
		cancel()
		return
	}
	whisperJob.cancel = cancel
	whisperJob.mu.Unlock()
	defer func() {
		whisperJob.mu.Lock()
		whisperJob.cancel = nil
		whisperJob.mu.Unlock()
		cancel()
	}()
	fail := func(err error) {
		if errors.Is(err, context.Canceled) {
			a.emit("st_whisper", map[string]any{"cancelled": true, "state": whisperState(a.dataDir)})
			return
		}
		config.Logf("%s %v", i18n.T("تحميل أداة الترجمة ما كمل:"), err)
		msg := i18n.T("ما قدرنا ننزّل أداة الكتابة. التفاصيل بالسجل.")
		if netProblem(err) {
			msg = i18n.T("التحميل ما كمل. تأكد من الإنترنت وجرّب مرة ثانية.")
		}
		a.emit("st_whisper", map[string]any{"error": msg, "state": whisperState(a.dataDir)})
	}
	dir := whisperDir(a.dataDir)
	if exe, _ := whisperExe(a.dataDir); exe == "" {
		a.emit("st_whisper", map[string]any{"step": "program"})
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, whisperReleases, nil)
		req.Header.Set("User-Agent", config.AppName+"/"+config.Version)
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			fail(err)
			return
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			fail(fmt.Errorf("GitHub: %s", resp.Status))
			return
		}
		var rels []ghRelease
		err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&rels)
		resp.Body.Close()
		if err != nil {
			fail(err)
			return
		}
		asset, gotGPU := pickWhisper(rels, gpu)
		if asset == nil {
			fail(errors.New("no Windows build in the recent whisper.cpp releases"))
			return
		}
		if gpu && !gotGPU {
			config.Logf("%s", i18n.T("نسخة كرت الشاشة من أداة الكتابة مو موجودة، بننزّل نسخة المعالج."))
		}
		sub := "cpu"
		if gotGPU {
			sub = "gpu"
		}
		if !strings.HasPrefix(asset.Digest, "sha256:") || !strings.HasPrefix(asset.URL, "https://github.com/ggml-org/whisper.cpp/releases/download/") {
			fail(errors.New("the Whisper download has no checksum on GitHub"))
			return
		}
		zipPath := filepath.Join(dir, filepath.Base(asset.Name))
		err = download(ctx, asset.URL, zipPath, asset.Size, strings.TrimPrefix(asset.Digest, "sha256:"), func(d, t int64) {
			a.emit("st_whisper", map[string]any{"step": "program", "done": d, "total": t})
		})
		if err != nil {
			fail(err)
			return
		}
		a.emit("st_whisper", map[string]any{"step": "unpack"})
		_ = os.RemoveAll(filepath.Join(dir, sub))
		err = unzip(zipPath, filepath.Join(dir, sub))
		_ = os.Remove(zipPath)
		if err != nil {
			fail(err)
			return
		}
	}
	if !fileOK(modelPath(a.dataDir)) {
		a.emit("st_whisper", map[string]any{"step": "model"})
		err := download(ctx, whisperModel, modelPath(a.dataDir), 0, whisperModelSHA, func(d, t int64) {
			a.emit("st_whisper", map[string]any{"step": "model", "done": d, "total": t})
		})
		if err == nil {
			err = checkModel(modelPath(a.dataDir))
		}
		if err != nil {
			_ = os.Remove(modelPath(a.dataDir))
			fail(err)
			return
		}
	}
	config.Logf("%s", i18n.T("أداة الترجمة جاهزة"))
	a.emit("st_whisper", map[string]any{"ready": true, "state": whisperState(a.dataDir)})
}

// getGulf downloads the dialect model (about 870 MB) once.
func (a *app) getGulf(ctx context.Context) error {
	gp := gulfPath(a.dataDir)
	a.emit("st_captions", map[string]any{"step": "gulf"})
	err := download(ctx, gulfModelURL, gp, 0, gulfModelSHA, func(d, t int64) {
		a.emit("st_captions", map[string]any{"step": "gulf", "got": d, "total": t})
	})
	if err == nil {
		if st, e := os.Stat(gp); e != nil || st.Size() < 300<<20 {
			err = errors.New("dialect model: file too small")
		} else {
			err = checkModel(gp)
		}
	}
	if err != nil {
		_ = os.Remove(gp)
	}
	return err
}

// netProblem says the download failed on the way (no connection, cut off),
// as opposed to GitHub having nothing usable.
func netProblem(err error) bool {
	var ue *url.Error
	var ne net.Error
	return errors.As(err, &ue) || errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) ||
		strings.Contains(err.Error(), "download: incomplete")
}

// checkModel makes sure the file is a whisper.cpp model ("ggml" magic).
func checkModel(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	b := make([]byte, 4)
	if _, err := io.ReadFull(f, b); err != nil || string(b) != "lmgg" {
		return errors.New("not a whisper model")
	}
	return nil
}

var reProgress = regexp.MustCompile(`progress\s*=\s*(\d+)%`)

// captions writes what was said on one track (whole clip), then places the
// lines on the final video.
func (a *app) captions(p *Project, track int, lang string, opt CapOpts) {
	exe, gpu := whisperExe(a.dataDir)
	if exe == "" || !fileOK(modelPath(a.dataDir)) {
		a.emit("st_captions", map[string]any{"need": true, "state": whisperState(a.dataDir)})
		return
	}
	if track < 0 || track >= len(p.Tracks) {
		track = max(p.MicTrack(), 0)
	}
	if len(p.Tracks) == 0 {
		a.emit("st_captions", map[string]any{"error": i18n.T("المقطع ما فيه صوت.")})
		return
	}
	ctx, ok := a.begin()
	if !ok {
		return
	}
	defer a.end()
	wav := filepath.Join(a.cache, fmt.Sprintf("speech%d.wav", p.Tracks[track].Stream))
	a.emit("st_captions", map[string]any{"step": "audio"})
	if !fileOK(wav) {
		if _, err := a.ffmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-y", "-i", a.info.File, "-map", fmt.Sprintf("0:a:%d", p.Tracks[track].Stream),
			"-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wav}, 0, nil); err != nil {
			a.emit("st_captions", map[string]any{"error": err.Error()})
			return
		}
	}
	if lang != "en" && lang != "auto" {
		lang = "ar"
	}
	model, gulf, note := modelPath(a.dataDir), false, ""
	if lang == "ar" && opt.Model != "normal" {
		if gp := gulfPath(a.dataDir); fileOK(gp) {
			model, gulf = gp, true
		} else if err := a.getGulf(ctx); err == nil {
			model, gulf = gp, true
		} else if ctx.Err() != nil {
			a.emit("st_captions", map[string]any{"cancelled": true})
			return
		} else {
			config.Logf("%s %v", i18n.T("تنزيل نموذج اللهجة ما كمل:"), err)
			note = i18n.T("ما قدرنا ننزّل نموذج اللهجة، فكتبناها بالنموذج العادي. جرّب مرة ثانية بعدين.")
		}
	}
	// the other model listens too, and only what both heard is written
	other := ""
	if lang == "ar" && !opt.All {
		if gulf {
			other = modelPath(a.dataDir)
		} else if gp := gulfPath(a.dataDir); fileOK(gp) {
			other = gp
		}
	}
	part := 1.0
	if other != "" {
		part = 0.5
	}
	lines, prompt, err := a.listen(ctx, exe, &gpu, model, wav, lang, gulf, opt.Words, 0, part)
	var second []Caption
	if err == nil && other != "" {
		var err2 error
		if second, _, err2 = a.listen(ctx, exe, &gpu, other, wav, lang, !gulf, opt.Words, part, part); err2 != nil {
			if ctx.Err() != nil {
				err = err2
			} else {
				config.Logf("%s %v", i18n.T("النموذج الثاني ما كمل، فكتبنا الكلام من واحد:"), err2)
			}
		}
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			a.emit("st_captions", map[string]any{"cancelled": true})
			return
		}
		config.Logf("%s %v", i18n.T("الترجمة ما كملت:"), err)
		a.emit("st_captions", map[string]any{"error": i18n.T("الترجمة ما كملت. التفاصيل بالسجل.")})
		return
	}
	level, done := wavLevel(wav)
	src, left := cleanCaptions(lines, prompt, level), 0
	if !opt.All {
		src, left = dropUnsure(src, second, opt.Words)
	}
	done()
	a.emit("st_captions", map[string]any{"done": true, "source": src, "lines": p.CaptionsToOutput(src), "note": note, "gulf": gulf, "left": left})
}

// listen writes what is said in the sound with one model: the lines with the
// time of each word, and the lead-in the model was given.
func (a *app) listen(ctx context.Context, exe string, gpu *bool, model, wav, lang string, gulf bool, words string, from, part float64) ([]Caption, string, error) {
	base := filepath.Join(a.cache, "captions")
	_ = os.Remove(base + ".srt")
	_ = os.Remove(base + ".json")
	args := []string{"-m", model, "-f", wav, "-l", lang, "-osrt", "-of", base, "-pp", "-ml", "42", "-sow",
		"-t", strconv.Itoa(max(2, min(8, runtime.NumCPU()-1)))}
	if !*gpu {
		args = append(args, "-ng")
	}
	prompt := capPrompt(lang, gulf, words)
	if prompt != "" {
		if arg, ok := ansiArg(prompt); ok {
			args = append(args, "--prompt", arg)
			if !gulf && lang == "ar" && whisperKnows(exe, "--carry-initial-prompt") {
				args = append(args, "--carry-initial-prompt")
			}
		} else {
			config.Logf("%s", i18n.T("لغة النظام ما تسمح نعطي أداة الكتابة كلماتك، فكتبناها بدونها."))
			prompt = ""
		}
	}
	if whisperKnows(exe, "--output-json-full") { // when each word is said
		args = append(args, "-ojf")
	}
	if whisperKnows(exe, "--suppress-nst") {
		args = append(args, "-sns")
	}
	a.emit("st_captions", map[string]any{"step": "words", "pct": from})
	err := runTool(ctx, exe, args, func(line string) {
		if m := reProgress.FindStringSubmatch(line); m != nil {
			v, _ := strconv.Atoi(m[1])
			a.emit("st_captions", map[string]any{"step": "words", "pct": from + part*float64(v)/100})
		}
	})
	if err != nil && *gpu && ctx.Err() == nil { // the GPU build failed on this card: try on the processor
		*gpu = false
		err = runTool(ctx, exe, append(args, "-ng"), nil)
	}
	if err != nil {
		return nil, "", err
	}
	b, err := os.ReadFile(base + ".srt")
	if err != nil {
		return nil, "", err
	}
	lines := ParseSRT(string(b))
	if j, err := os.ReadFile(base + ".json"); err == nil {
		AddWords(lines, ParseWordTimes(j))
	}
	return lines, prompt, nil
}

// runTool runs a helper program hidden; onLine gets each line it prints.
func runTool(ctx context.Context, exe string, args []string, onLine func(string)) error {
	c := exec.CommandContext(ctx, exe, args...)
	c.Dir = filepath.Dir(exe) // its DLLs sit next to it
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	pr, pw := io.Pipe()
	c.Stdout, c.Stderr = pw, pw
	var tail []string
	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Split(scanLinesCR)
		for sc.Scan() {
			l := sc.Text()
			if onLine != nil {
				onLine(l)
			}
			tail = append(tail, l)
			if len(tail) > 5 {
				tail = tail[1:]
			}
		}
		close(done)
	}()
	err := c.Run()
	pw.Close()
	<-done
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.Join(tail, " | "))
	}
	return nil
}

// scanLinesCR splits on \n or \r (progress lines often end with \r).
func scanLinesCR(data []byte, atEOF bool) (int, []byte, error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

var (
	k32         = syscall.NewLazyDLL("kernel32.dll")
	procGetACP  = k32.NewProc("GetACP")
	procMB2Wide = k32.NewProc("MultiByteToWideChar")
	procWide2MB = k32.NewProc("WideCharToMultiByte")
)

// ansiArg turns text into a command-line argument that whisper-cli receives
// as the exact UTF-8 bytes of s. whisper-cli reads its arguments in the
// system code page, so Arabic sent as-is would arrive broken; here each UTF-8
// byte is sent as the character the code page turns back into that byte. It
// checks the round trip and says false when this code page can't carry it.
func ansiArg(s string) (string, bool) {
	if s == "" {
		return "", true
	}
	acp, _, _ := procGetACP.Call()
	if acp == 65001 { // the system already works in UTF-8
		return s, true
	}
	b := []byte(s)
	n, _, _ := procMB2Wide.Call(acp, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
	if n == 0 {
		return "", false
	}
	w := make([]uint16, n)
	procMB2Wide.Call(acp, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&w[0])), n)
	m, _, _ := procWide2MB.Call(acp, 0, uintptr(unsafe.Pointer(&w[0])), n, 0, 0, 0, 0)
	if m == 0 {
		return "", false
	}
	back := make([]byte, m)
	procWide2MB.Call(acp, 0, uintptr(unsafe.Pointer(&w[0])), n, uintptr(unsafe.Pointer(&back[0])), m, 0, 0)
	if string(back) != s {
		return "", false
	}
	for _, c := range w {
		if c == 0 {
			return "", false
		}
	}
	return string(utf16.Decode(w)), true
}
