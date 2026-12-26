//go:build windows

package screentr

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	webview2 "github.com/jchv/go-webview2"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/w32"
)

// Title names the window, so the program can find it to close it.
const Title = "Smile Booster Translation"

var (
	//go:embed web/tr.html
	page string
	//go:embed web/translator-worker.js.gz
	workerJS []byte
	//go:embed web/bergamot-translator-worker.js.gz
	bergamotJS []byte
	//go:embed web/bergamot-translator-worker.wasm.gz
	bergamotWASM []byte
)

// onShow is told what the window shows (tests).
var onShow func(text string, quit func())

// Read reads the text of a picture.
func Read(pic string) ([]Line, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", ocrScript)
	cmd.Env = append(os.Environ(), "SB_TR_PIC="+pic)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var out, bad bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &bad
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	t := time.AfterFunc(30*time.Second, func() { _ = cmd.Process.Kill() })
	err := cmd.Wait()
	t.Stop()
	if out.Len() == 0 && (err != nil || bad.Len() > 0) {
		s := strings.TrimSpace(bad.String())
		if len(s) > 400 {
			s = s[:400]
		}
		config.Logf("text reader: %v %s", err, s)
	}
	return ParseLines(out.Bytes())
}

// Find gives the translation's window when one is open.
func Find() uintptr {
	h, _, _ := w32.User32.NewProc("FindWindowW").Call(0, w32.StrPtr(Title))
	return h
}

// Close closes an open translation. It says whether there was one.
func Close() bool {
	h := Find()
	if h != 0 {
		w32.PostMessageW.Call(h, 0x0010, 0, 0) // WM_CLOSE
	}
	return h != 0
}

// Run shows the picture with its text in Arabic over the screen it was taken
// from (SmileBooster.exe --screen-tr <picture> x,y,w,h). The window never takes
// the keyboard from the game.
func Run(pic, place string) {
	defer os.Remove(pic)
	dataDir := config.Dir()
	st := config.Open(filepath.Join(dataDir, "settings.json"), config.Defaults(false))
	i18n.SetLang(st.Get().Lang)
	var at [4]int
	for i, s := range strings.Split(place, ",") {
		if i < 4 {
			at[i], _ = strconv.Atoi(s)
		}
	}
	type answer struct {
		Lines []Line `json:"lines"`
		Error string `json:"error"`
	}
	got := make(chan answer, 1)
	go func() {
		l, err := Read(pic)
		a := answer{Lines: l}
		if err == ErrNoEnglish {
			a.Error = "lang"
		} else if err != nil {
			config.Logf("%s %v", i18n.T("قراءة نص الشاشة ما كملت:"), err)
			a.Error = "read"
		}
		got <- a
	}()
	base, stop, err := serve(pic, Dir(dataDir))
	if err != nil {
		config.Logf("screen translation: %v", err)
		return
	}
	defer stop()
	home := os.Getenv("LOCALAPPDATA")
	if home == "" {
		home = dataDir
	}
	wv := webview2.NewWithOptions(webview2.WebViewOptions{DataPath: filepath.Join(home, config.AppName, "WebView2-Studio"),
		WindowOptions: webview2.WindowOptions{Title: Title, Width: uint(max(at[2], 320)), Height: uint(max(at[3], 200)), X: at[0], Y: at[1], Over: true, IconId: 2}})
	if wv == nil {
		return
	}
	hwnd := uintptr(wv.Window())
	quit := func() { wv.Dispatch(wv.Terminate) }
	_ = wv.Bind("trReady", func() { // the page is up: hand it the text when it is read
		go func() {
			a := <-got
			b, _ := json.Marshal(a)
			wv.Dispatch(func() { wv.Eval("trText(" + strings.ReplaceAll(string(b), "</", `<\/`) + ")") })
		}()
	})
	_ = wv.Bind("trShow", func(text string) {
		if onShow != nil {
			defer onShow(text, quit)
		}
		wv.Dispatch(func() {
			w32.SetWindowPos.Call(hwnd, w32.HWND_TOPMOST, uintptr(int32(at[0])), uintptr(int32(at[1])), uintptr(at[2]), uintptr(at[3]), w32.SWP_NOACTIVATE|0x0040) // SWP_SHOWWINDOW
		})
	})
	_ = wv.Bind("trLog", func(s string) { config.Logf("screen translation: %.300s", s) })
	_ = wv.Bind("trClose", quit)
	time.AfterFunc(3*time.Minute, quit) // never left behind
	wv.Navigate(base)
	wv.Run()
}

// serve gives the window its page, the picture and the model from 127.0.0.1,
// behind a random address, like the program's other windows.
func serve(pic, model string) (string, func(), error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	k := make([]byte, 16)
	_, _ = rand.Read(k)
	key := "/" + hex.EncodeToString(k) + "/"
	packed := map[string][]byte{"translator-worker.js": workerJS, "bergamot-translator-worker.js": bergamotJS, "bergamot-translator-worker.wasm": bergamotWASM}
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, key)
		if !ok || r.Host != ln.Addr().String() || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; worker-src 'self'; style-src 'unsafe-inline'; img-src 'self'; connect-src 'self'; base-uri 'none'")
		switch {
		case rest == "":
			html := page
			if i18n.English() {
				html = strings.Replace(html, `<html lang="ar" dir="rtl">`, `<html lang="en" dir="ltr">`, 1)
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, html)
		case rest == "pic":
			http.ServeFile(w, r, pic)
		case rest == "model.bin" || rest == "lex.bin" || rest == "vocab.spm":
			http.ServeFile(w, r, filepath.Join(model, rest))
		case packed[rest] != nil:
			ct := "text/javascript"
			if strings.HasSuffix(rest, ".wasm") {
				ct = "application/wasm"
			}
			w.Header().Set("Content-Type", ct)
			z, err := gzip.NewReader(bytes.NewReader(packed[rest]))
			if err == nil {
				_, _ = io.Copy(w, z)
			}
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	return "http://" + ln.Addr().String() + key, func() { _ = srv.Close() }, nil
}
