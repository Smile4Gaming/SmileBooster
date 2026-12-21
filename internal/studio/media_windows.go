//go:build windows

package studio

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"gamebooster/internal/i18n"
	"gamebooster/internal/recorder"
	"gamebooster/internal/winsys"
)

// errVideoLater: a video dropped from Explorer would be sent through the page
// whole; videos come in with the "Add files" button, which keeps them where they are.
var errVideoLater = errors.New("video")

// mediaEntry is what the page gets for a file brought into the project.
func (a *app) mediaEntry(dst, name string) map[string]any {
	e := map[string]any{"file": dst, "url": a.urlFor(dst), "name": strings.TrimSuffix(name, filepath.Ext(name)), "kind": MediaKind(dst)}
	if e["kind"] == "video" { // what the page and the saving need to know about it
		log, _ := recorder.RunFFmpeg(context.Background(), []string{"-hide_banner", "-i", dst}, nil)
		pr := ParseProbe(log)
		if pr.Duration <= 0 || pr.Width <= 0 {
			return nil
		}
		e["len"], e["w"], e["h"], e["fps"], e["audio"], e["codec"] = math.Round(pr.Duration*1000)/1000, pr.Width, pr.Height, pr.FPS, len(pr.Audio), pr.VCodec
	}
	return e
}

// mediaProxy makes a light H.264 copy of a project video for the preview when
// the window can't play its own format (HEVC without Windows' codec).
func (a *app) mediaProxy(file string) {
	h := sha1.Sum([]byte(strings.ToLower(file)))
	out := filepath.Join(a.cache, "vproxy-"+hex.EncodeToString(h[:6])+".mp4")
	done := func() {
		a.emit("st_mproxy", map[string]any{"file": file, "url": a.srv.Add("vp-"+hex.EncodeToString(h[:6]), out)})
	}
	if fileOK(out) {
		done()
		return
	}
	enc, _, err := recorder.PickEncoder("h264")
	if err != nil {
		enc = "h264_mf"
	}
	tmp := strings.TrimSuffix(out, ".mp4") + ".part.mp4"
	args := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y", "-hwaccel", "auto", "-i", file,
		"-map", "0:v:0", "-map", "0:a:0?", "-vf", "scale=-2:'min(720,ih)'", "-c:v", enc, "-c:a", "aac", "-b:a", "128k"}
	if strings.HasSuffix(enc, "_nvenc") {
		args = append(args, "-preset", "p1", "-rc", "vbr", "-cq", "30", "-b:v", "0")
	}
	args = append(args, "-g", "15", "-bf", "0", "-movflags", "+faststart", tmp)
	dur := 0.0
	if m, ok := a.mediaLen(file); ok {
		dur = m
	}
	_, err = a.ffmpeg(context.Background(), args, dur, func(p float64) { a.emit("st_mproxy", map[string]any{"file": file, "pct": p}) })
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		a.emit("st_mproxy", map[string]any{"file": file, "error": err.Error()})
		return
	}
	done()
}

// mediaLen is a video's length (for the progress bar).
func (a *app) mediaLen(file string) (float64, bool) {
	log, _ := recorder.RunFFmpeg(context.Background(), []string{"-hide_banner", "-i", file}, nil)
	pr := ParseProbe(log)
	return pr.Duration, pr.Duration > 0
}

// keepDropped keeps a file dropped on the studio from Explorer (its contents
// come from the page) in the studio's own folder.
func (a *app) keepDropped(name string, body io.Reader) (map[string]any, error) {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	switch MediaKind(name) {
	case "image", "audio":
	case "video":
		return nil, errVideoLater
	default:
		return nil, errors.New("not a picture or a sound")
	}
	k := make([]byte, 6)
	_, _ = rand.Read(k)
	dst := filepath.Join(a.assetsDir(), hex.EncodeToString(k)+"-"+safeFile(name))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return nil, err
	}
	out, err := os.Create(dst)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(out, body)
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(dst)
		return nil, err
	}
	return a.mediaEntry(dst, name), nil
}

func (a *app) bindMedia(b func(string, any)) {
	// stURLs makes links for the pictures and sounds of a project that was
	// opened or brought back, so the page can show and play them.
	b("stURLs", func(files []string) map[string]string {
		out := map[string]string{}
		for _, f := range files {
			if len(out) >= 500 {
				break
			}
			if k := MediaKind(f); k != "image" && k != "audio" && k != "video" {
				continue
			}
			if st, err := os.Stat(f); err != nil || st.IsDir() {
				continue
			}
			out[f] = a.urlFor(f)
		}
		return out
	})
	// stMediaAdd asks for pictures and sounds (several at once) and copies them
	// into the studio's folder, so the project keeps working if they move.
	b("stMediaProxy", func(file string) {
		if MediaKind(file) == "video" {
			go a.mediaProxy(file)
		}
	})
	b("stMediaAdd", func() []map[string]any {
		files, ok := winsys.PickOpenFiles(i18n.T("أضف ملفات للمشروع"), i18n.T("فيديوهات وصور وأصوات"),
			"*.mp4;*.mkv;*.mov;*.webm;*.avi;*.m4v;*.png;*.gif;*.jpg;*.jpeg;*.webp;*.mp3;*.wav;*.m4a;*.ogg;*.flac;*.aac;*.opus", winsys.DesktopDir())
		if !ok {
			return nil
		}
		var out []map[string]any
		for _, src := range files {
			k := MediaKind(src)
			if k == "video" { // big: used from where it is, not copied
				if e := a.mediaEntry(src, filepath.Base(src)); e != nil {
					out = append(out, e)
				}
				continue
			}
			if k != "image" && k != "audio" {
				continue
			}
			h := sha1.Sum([]byte(strings.ToLower(src)))
			dst := filepath.Join(a.assetsDir(), hex.EncodeToString(h[:6])+"-"+safeFile(filepath.Base(src)))
			if err := copyFile(src, dst); err != nil {
				continue
			}
			out = append(out, a.mediaEntry(dst, filepath.Base(src)))
		}
		return out
	})
}
