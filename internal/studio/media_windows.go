//go:build windows

package studio

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gamebooster/internal/config"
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

// mediaLook is for another video what prepare is for the opened clip: a
// picture for the project files, a strip for the timeline and its waves.
// Everything is made once and kept.
func (a *app) mediaLook(file string, streams int) {
	h := sha1.Sum([]byte(strings.ToLower(file)))
	key := hex.EncodeToString(h[:6])
	ctx := context.Background()
	n, _ := a.mediaLen(file)
	thumb := filepath.Join(a.cache, "vthumb-"+key+".jpg")
	if !fileOK(thumb) {
		_, _ = a.ffmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-y", "-ss", f3(math.Min(n*0.1, 3)), "-i", file, "-map", "0:v:0",
			"-vf", "scale=320:180:force_original_aspect_ratio=increase,crop=320:180", "-frames:v", "1", "-q:v", "4", thumb}, 0, nil)
	}
	if fileOK(thumb) {
		a.emit("st_mlook", map[string]any{"file": file, "thumb": a.srv.Add("vt-"+key, thumb)})
	}
	count := int(math.Min(120, math.Max(12, n/2)))
	strip := filepath.Join(a.cache, fmt.Sprintf("vstrip-%s-%d.jpg", key, count))
	if !fileOK(strip) && n > 0 {
		_, _ = a.ffmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-y", "-hwaccel", "auto", "-i", file, "-map", "0:v:0",
			"-vf", fmt.Sprintf("fps=%s,scale=160:90:force_original_aspect_ratio=increase,crop=160:90,tile=%dx1", f3(float64(count)/math.Max(n, 1)), count),
			"-frames:v", "1", "-q:v", "5", strip}, 0, nil)
	}
	if fileOK(strip) {
		a.emit("st_mlook", map[string]any{"file": file, "strip": a.srv.Add(fmt.Sprintf("vs-%s-%d", key, count), strip), "count": count, "len": n})
	}
	for k := 0; k < streams && k < 8; k++ {
		if w := a.waveOf(file, k, filepath.Join(a.cache, fmt.Sprintf("vw-%s-%d.raw", key, k))); w != "" {
			a.emit("st_mlook", map[string]any{"file": file, "stream": k, "wave": w})
		}
	}
}

// detachAudio makes a sound file of one piece: from in to out of a video's
// sound track, played at the piece's speed. It goes in the studio's folder.
func (a *app) detachAudio(file string, stream int, in, out, speed float64) map[string]any {
	if file == "" {
		file = a.info.File
	}
	if speed <= 0 {
		speed = 1
	}
	if !fileOK(file) || stream < 0 || out-in < 0.05 {
		return map[string]any{"ok": false}
	}
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%.3f|%.3f|%.3f", strings.ToLower(file), stream, in, out, speed)))
	dst := filepath.Join(a.assetsDir(), "detached-"+hex.EncodeToString(h[:6])+".m4a")
	if !fileOK(dst) {
		_ = os.MkdirAll(a.assetsDir(), 0o755)
		tmp := strings.TrimSuffix(dst, ".m4a") + ".part.m4a"
		args := []string{"-hide_banner", "-loglevel", "error", "-y", "-ss", f3(in), "-t", f3(out - in), "-i", file,
			"-map", fmt.Sprintf("0:a:%d", stream), "-vn"}
		if t := atempo(speed); t != "" {
			args = append(args, "-af", t)
		}
		args = append(args, "-ac", "2", "-ar", "48000", "-c:a", "aac", "-b:a", "192k", tmp)
		if _, err := a.ffmpeg(context.Background(), args, 0, nil); err != nil {
			_ = os.Remove(tmp)
			return map[string]any{"ok": false, "error": err.Error()}
		}
		if err := os.Rename(tmp, dst); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
	}
	return map[string]any{"ok": true, "file": dst, "url": a.urlFor(dst), "len": math.Round((out-in)/speed*1000) / 1000}
}

// stillEncoder is the H.264 encoder for files the studio makes itself (every
// window plays H.264).
func stillEncoder(fps, h int) []string {
	enc, _, err := recorder.PickEncoder("h264")
	if err != nil {
		enc = "h264_mf"
	}
	return recorder.VideoArgs(enc, "high", fps, h, true)
}

func (a *app) freeze(file string, at float64) map[string]any {
	if file == "" {
		file = a.info.File
	}
	if !fileOK(file) || MediaKind(file) != "video" {
		return map[string]any{"ok": false}
	}
	h := sha1.Sum([]byte(fmt.Sprintf("freeze|%s|%.3f", strings.ToLower(file), at)))
	dst := filepath.Join(a.assetsDir(), "freeze-"+hex.EncodeToString(h[:6])+".mp4")
	if !fileOK(dst) {
		_ = os.MkdirAll(a.assetsDir(), 0o755)
		tmp := strings.TrimSuffix(dst, ".mp4") + ".part.mp4"
		if _, err := a.ffmpeg(context.Background(), FreezeArgs(file, tmp, at, stillEncoder(10, a.info.Height)), 0, nil); err != nil {
			_ = os.Remove(tmp)
			return map[string]any{"ok": false}
		}
		if err := os.Rename(tmp, dst); err != nil {
			return map[string]any{"ok": false}
		}
	}
	e := a.mediaEntry(dst, filepath.Base(dst))
	if e == nil {
		return map[string]any{"ok": false}
	}
	e["ok"] = true
	return e
}

func (a *app) reverse(id, file string, in, out float64) {
	fail := func(err error) {
		if err != nil {
			config.Logf("reverse: %v", err)
		}
		a.emit("st_reverse", map[string]any{"id": id, "error": true})
	}
	a.revMu.Lock() // one at a time
	defer a.revMu.Unlock()
	if file == "" {
		file = a.info.File
	}
	log, _ := recorder.RunFFmpeg(context.Background(), []string{"-hide_banner", "-i", file}, nil)
	pr := ParseProbe(log)
	if !fileOK(file) || pr.Width <= 0 {
		fail(nil)
		return
	}
	h := sha1.Sum([]byte(fmt.Sprintf("reverse|%s|%.3f|%.3f", strings.ToLower(file), in, out)))
	dst := filepath.Join(a.assetsDir(), "reverse-"+hex.EncodeToString(h[:6])+".mp4")
	if !fileOK(dst) {
		_ = os.MkdirAll(a.assetsDir(), 0o755)
		tmpDir, err := os.MkdirTemp(a.cache, "rev")
		if err != nil {
			fail(err)
			return
		}
		defer os.RemoveAll(tmpDir)
		fps := int(math.Round(float64(pr.FPS)))
		if fps <= 0 {
			fps = a.info.FPS
		}
		tmp := filepath.Join(tmpDir, "out.mp4")
		j := ReverseJob{Src: file, Dst: tmp, Tmp: tmpDir, In: in, Out: out, FPS: fps, W: pr.Width, H: pr.Height,
			Audio: len(pr.Audio), Enc: stillEncoder(fps, pr.Height), HWDecode: true}
		err = j.Run(func(args []string) error {
			_, err := a.ffmpeg(context.Background(), args, 0, nil)
			return err
		}, func(f float64) { a.emit("st_reverse", map[string]any{"id": id, "pct": f}) })
		if err == nil {
			if err = os.Rename(tmp, dst); err != nil { // the cache can be on another drive
				err = copyFile(tmp, dst)
			}
		}
		if err != nil {
			fail(err)
			return
		}
	}
	e := a.mediaEntry(dst, filepath.Base(dst))
	if e == nil {
		fail(nil)
		return
	}
	a.emit("st_reverse", map[string]any{"id": id, "media": e})
}

// beats reads a song and finds its beat.
func (a *app) beats(file string) {
	fail := func() { a.emit("st_beats", map[string]any{"file": file, "error": true}) }
	if !a.serveable(file) || MediaKind(file) != "audio" || !fileOK(file) {
		fail()
		return
	}
	a.beatMu.Lock() // one song at a time
	defer a.beatMu.Unlock()
	raw := filepath.Join(a.cache, "beat.raw")
	defer os.Remove(raw)
	if _, err := a.ffmpeg(context.Background(), []string{"-hide_banner", "-loglevel", "error", "-y", "-t", "900", "-i", file,
		"-map", "0:a:0", "-ac", "1", "-ar", strconv.Itoa(BeatRate), "-f", "s16le", raw}, 0, nil); err != nil {
		config.Logf("beats: %v", err)
		fail()
		return
	}
	b, err := os.ReadFile(raw)
	if err != nil {
		fail()
		return
	}
	x := make([]float32, len(b)/2)
	for i := range x {
		x[i] = float32(int16(binary.LittleEndian.Uint16(b[i*2:]))) / 32768
	}
	a.emit("st_beats", map[string]any{"file": file, "info": FindBeats(x)})
}

// bumper makes the intro or outro whose pictures the page put in the job's
// folder; st_bumper says how far it is and then the new file.
func (a *app) bumper(job string, bp Bumper) {
	defer a.endJob(job)
	fail := func(err error) {
		if err != nil {
			config.Logf("bumper: %v", err)
		}
		a.emit("st_bumper", map[string]any{"job": job, "error": true})
	}
	dir := a.jobDir(job)
	if dir == "" || !bp.Check() {
		fail(nil)
		return
	}
	var keep []BumperSound
	for _, s := range bp.Sounds {
		if a.serveable(s.File) && MediaKind(s.File) == "audio" && fileOK(s.File) {
			keep = append(keep, s)
		}
	}
	bp.Sounds = keep
	_ = os.MkdirAll(a.assetsDir(), 0o755)
	dst := filepath.Join(a.assetsDir(), bp.Kind+"-"+job+".mp4")
	tmp := filepath.Join(a.assetsDir(), bp.Kind+"-"+job+".part.mp4")
	_, err := a.ffmpeg(context.Background(), bp.Args(dir, tmp, stillEncoder(bp.FPS, bp.H)), bp.Len(), func(p float64) { a.emit("st_bumper", map[string]any{"job": job, "pct": p}) })
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
		fail(err)
		return
	}
	e := a.mediaEntry(dst, filepath.Base(dst))
	if e == nil {
		fail(nil)
		return
	}
	a.emit("st_bumper", map[string]any{"job": job, "media": e})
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
	// stMediaLook makes what the timeline and the files show for another
	// video: a picture of it, a strip of pictures and the wave of each sound
	b("stMediaLook", func(file string, streams int) {
		if MediaKind(file) == "video" && fileOK(file) {
			go a.mediaLook(file, streams)
		}
	})
	// the owner's own stickers and fonts, kept in the studio's folder for every
	// project; hiding one leaves its file, for the projects that use it
	b("stMineAdd", func(kind string) []map[string]string {
		title, pat := i18n.T("أضف ملصقات"), "*.png;*.gif;*.webp;*.jpg;*.jpeg"
		if kind == "font" {
			title, pat = i18n.T("أضف خطوط"), "*.ttf;*.otf;*.woff2;*.woff"
		}
		if kind == "icon" { // a platform's logo for intros and outros
			title, pat = i18n.T("اختار شعار PNG بدون خلفية"), "*.png"
		}
		files, ok := winsys.PickOpenFiles(title, i18n.T("ملفات"), pat, winsys.DesktopDir())
		if !ok {
			return nil
		}
		var out []map[string]string
		_ = os.MkdirAll(a.assetsDir(), 0o755)
		for _, src := range files {
			ext := strings.ToLower(filepath.Ext(src))
			if !strings.Contains(";"+pat+";", ";*"+ext+";") {
				continue
			}
			h := sha1.Sum([]byte(strings.ToLower(src)))
			name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
			dst := filepath.Join(a.assetsDir(), minePrefix(kind)+hex.EncodeToString(h[:6])+"-"+name+ext)
			if err := copyFile(src, dst); err != nil {
				continue
			}
			_ = os.Remove(dst + ".hidden")
			out = append(out, map[string]string{"file": dst, "name": name, "url": a.urlFor(dst)})
		}
		return out
	})
	b("stMineList", func(kind string) []map[string]string {
		out := []map[string]string{}
		files, _ := filepath.Glob(filepath.Join(a.assetsDir(), minePrefix(kind)+"*"))
		for _, f := range files {
			p := strings.SplitN(strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)), "-", 3)
			if filepath.Ext(f) == ".hidden" || fileThere(f+".hidden") || len(p) != 3 {
				continue
			}
			out = append(out, map[string]string{"file": f, "name": p[2], "url": a.urlFor(f)})
		}
		return out
	})
	b("stMineHide", func(file string) {
		if a.serveable(file) && fileOK(file) {
			_ = os.WriteFile(file+".hidden", nil, 0o644)
		}
	})
	// stFreeze makes a still video of one frame of a video ("" = the opened clip)
	b("stFreeze", func(file string, at float64) map[string]any { return a.freeze(file, at) })
	// stReverse makes a backwards copy of a stretch of a video; it says how far
	// it is, and the new file, with st_reverse
	b("stReverse", func(id, file string, in, out float64) { go a.reverse(id, file, in, out) })
	// stBeats finds the beat of a song on the timeline; st_beats brings it
	b("stBeats", func(file string) { go a.beats(file) })
	b("stBumper", func(job string, bp Bumper) { go a.bumper(job, bp) })
	// stLutPick asks for a colour LUT file and keeps a copy; stLutLoad reads a kept one
	b("stLutPick", func() map[string]any {
		src, ok := winsys.PickOpenFile(i18n.T("ملف ألوان (LUT)"), i18n.T("ملفات الألوان"), "*.cube")
		if !ok {
			return nil
		}
		data, err := ReadCube(src)
		if err != nil {
			return map[string]any{"ok": false}
		}
		h := sha1.Sum(data)
		name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		dst := filepath.Join(a.assetsDir(), "lut-"+hex.EncodeToString(h[:6])+"-"+name+".cube") // the name shows in the list
		_ = os.MkdirAll(a.assetsDir(), 0o755)
		if !fileOK(dst) {
			if err := copyFile(src, dst); err != nil {
				return map[string]any{"ok": false}
			}
		}
		return map[string]any{"ok": true, "file": dst, "name": name, "data": base64.StdEncoding.EncodeToString(data)}
	})
	b("stLutList", func() []map[string]string {
		files, _ := filepath.Glob(filepath.Join(a.assetsDir(), "lut-*.cube"))
		out := []map[string]string{}
		for _, f := range files {
			n := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
			if p := strings.SplitN(n, "-", 3); len(p) == 3 {
				out = append(out, map[string]string{"file": f, "name": p[2]})
			}
		}
		return out
	})
	b("stLutLoad", func(file string) string {
		if !a.serveable(file) || !strings.EqualFold(filepath.Ext(file), ".cube") {
			return ""
		}
		data, err := ReadCube(file)
		if err != nil {
			return ""
		}
		return base64.StdEncoding.EncodeToString(data)
	})
	// stDetachAudio takes the sound of a piece out as its own file (file ""
	// is the opened clip; stream is its sound track), at the piece's speed
	b("stDetachAudio", func(file string, stream int, in, out, speed float64) map[string]any {
		return a.detachAudio(file, stream, in, out, speed)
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

func minePrefix(kind string) string {
	switch kind {
	case "font":
		return "myfont-"
	case "icon":
		return "myicon-"
	}
	return "mysticker-"
}

func fileThere(p string) bool { _, err := os.Stat(p); return err == nil }

// serveFonts puts the text fonts where the page reads them (f/font-<name>).
func (a *app) serveFonts() {
	dir := filepath.Join(a.dataDir, "textfonts") // one copy for every clip
	_ = os.MkdirAll(dir, 0o755)
	list, _ := textFonts.ReadDir("web/fonts")
	for _, e := range list {
		b, err := textFonts.ReadFile("web/fonts/" + e.Name())
		if err != nil {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if st, err := os.Stat(p); err != nil || st.Size() != int64(len(b)) {
			if err := os.WriteFile(p, b, 0o644); err != nil {
				config.Logf("font %s: %v", e.Name(), err)
			}
		}
		a.srv.Add("font-"+strings.TrimSuffix(e.Name(), ".woff2"), p)
	}
}
