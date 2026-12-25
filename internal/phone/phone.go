// Package phone hands one file to a phone on the same home network: a small
// server with an address nobody can guess, for a few minutes, for that file only.
package phone

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Share is one file being offered.
type Share struct {
	URL  string
	Port int

	file, token string
	rtl         bool
	srv         *http.Server
	once        sync.Once
	done        chan struct{}
	onGet       func(bytes int64)
	idle        *time.Timer
}

// Life is how long a file is offered after the last time the phone asked for it.
const Life = 15 * time.Minute

// LocalIP is this PC's address on the home network (nothing is sent anywhere:
// the system is only asked which way it would go).
func LocalIP() (net.IP, error) {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil, err
	}
	defer c.Close()
	ip := c.LocalAddr().(*net.UDPAddr).IP
	if !ip.IsPrivate() {
		return nil, fmt.Errorf("not on a home network")
	}
	return ip, nil
}

// Offer starts offering a file at ip. onGet (may be nil) is told when the phone
// has taken the whole file. rtl is for a page in Arabic.
func Offer(ip net.IP, file string, rtl bool, onGet func(int64)) (*Share, error) {
	st, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("not a file")
	}
	key := make([]byte, 12)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		return nil, err
	}
	s := &Share{file: file, token: base64.RawURLEncoding.EncodeToString(key), rtl: rtl, done: make(chan struct{}), onGet: onGet}
	s.Port = l.Addr().(*net.TCPAddr).Port
	s.URL = fmt.Sprintf("http://%s/%s/", l.Addr(), s.token)
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	s.idle = time.AfterFunc(Life, s.Close)
	go func() { _ = s.srv.Serve(l) }()
	return s, nil
}

// Close stops offering it.
func (s *Share) Close() {
	s.once.Do(func() {
		s.idle.Stop()
		_ = s.srv.Close()
		close(s.done)
	})
}

// Done is closed when the file is not offered any more.
func (s *Share) Done() <-chan struct{} { return s.done }

// counter counts what was really sent.
type counter struct {
	http.ResponseWriter
	n    int64
	idle *time.Timer
}

func (c *counter) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	c.n += int64(n)
	c.idle.Reset(Life) // a big file on slow Wi-Fi can take longer than Life
	return n, err
}

func (s *Share) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	rest, ok := strings.CutPrefix(r.URL.Path, "/"+s.token+"/")
	if !ok || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	s.idle.Reset(Life)
	name := filepath.Base(s.file)
	kind, mime := kindOf(name)
	switch rest {
	case "":
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; media-src 'self'")
		_, _ = w.Write([]byte(s.page(name, kind)))
	case "view", "save":
		f, err := os.Open(s.file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h.Set("Content-Type", mime)
		if rest == "save" || kind == "" { // a file of another kind is only ever saved, never opened as a page
			h.Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
		}
		c := &counter{ResponseWriter: w, idle: s.idle}
		http.ServeContent(c, r, "", st.ModTime(), f)
		if rest == "save" && s.onGet != nil && r.Method == http.MethodGet && c.n > 0 && (c.n == st.Size() || strings.HasSuffix(h.Get("Content-Range"), fmt.Sprintf("-%d/%d", st.Size()-1, st.Size()))) {
			s.onGet(st.Size())
		}
	default:
		http.NotFound(w, r)
	}
}

// kindOf says how a file is shown on the phone (video, image, audio, or "" for
// one that is only saved) and what it is sent as.
func kindOf(name string) (kind, mime string) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".m4v":
		return "video", "video/mp4"
	case ".mov":
		return "video", "video/quicktime"
	case ".webm":
		return "video", "video/webm"
	case ".mkv":
		return "video", "video/x-matroska"
	case ".png":
		return "image", "image/png"
	case ".jpg", ".jpeg":
		return "image", "image/jpeg"
	case ".gif":
		return "image", "image/gif"
	case ".webp":
		return "image", "image/webp"
	case ".avif":
		return "image", "image/avif"
	case ".heic", ".heif":
		return "image", "image/heic"
	case ".mp3":
		return "audio", "audio/mpeg"
	case ".m4a", ".aac":
		return "audio", "audio/mp4"
	case ".wav":
		return "audio", "audio/wav"
	case ".ogg", ".opus":
		return "audio", "audio/ogg"
	case ".flac":
		return "audio", "audio/flac"
	}
	return "", "application/octet-stream"
}

func (s *Share) page(name, kind string) string {
	t := func(ar, en string) string {
		if s.rtl {
			return ar
		}
		return en
	}
	show, tip := "", t("على الآيفون: الملف ينحفظ بتطبيق «الملفات» داخل مجلد التنزيلات.", "On an iPhone: it is saved in the Files app, in Downloads.")
	switch kind {
	case "audio":
		show = `<audio src="view" controls preload="metadata"></audio>`
	case "image":
		show, tip = `<img src="view" alt="">`, t("على الآيفون: اضغط على الصورة مطوّل واختار «حفظ في الصور».", "On an iPhone: hold the picture and choose Save to Photos.")
	case "video":
		show = `<video src="view#t=0.5" controls playsinline preload="metadata"></video>`
		tip = t("على الآيفون: بعد التنزيل افتح الملف واضغط زر المشاركة، بعدها «حفظ الفيديو». إذا ما اشتغل الفيديو هني، نزّله وافتحه من الجهاز.", "On an iPhone: after the download open the file, press Share, then Save Video. If it does not play here, download it and open it from the phone.")
	}
	return fmt.Sprintf(`<!doctype html><html lang="%s" dir="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Smile Booster</title>
<style>body{margin:0;background:#0a0204;color:#fff;font:17px/1.7 system-ui,-apple-system,"Segoe UI",sans-serif;text-align:center}main{max-width:640px;margin:auto;padding:20px 16px 40px}
video,img{width:100%%;max-height:64vh;object-fit:contain;background:#000;border-radius:14px;border:1px solid #3a141b}h1{font-size:17px;font-weight:600;overflow-wrap:anywhere;unicode-bidi:plaintext;margin:14px 0 18px}
audio{width:100%%;margin-top:20px}a{display:block;padding:16px;border-radius:14px;background:#e11226;color:#fff;text-decoration:none;font-weight:700;font-size:19px}p{color:#c9b3b7;font-size:15px}</style></head>
<body><main>%s<h1>%s</h1><a href="save">%s</a><p>%s</p></main></body></html>`,
		t("ar", "en"), t("rtl", "ltr"), show, html.EscapeString(name), t("نزّله على التلفون", "Download to the phone"), tip)
}
