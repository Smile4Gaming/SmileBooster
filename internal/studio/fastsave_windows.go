//go:build windows

package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/config"
	"gamebooster/internal/recorder"
)

// streamStarts asks when the streams of the project's videos begin, so saving
// can start reading right where it is needed.
func (a *app) streamStarts(ctx context.Context, p *Project) map[string]float64 {
	starts, asked := map[string]float64{}, map[string]bool{}
	for _, s := range p.Segments {
		f := s.Src
		if f == "" {
			f = p.Source
		}
		if k := strings.ToLower(f); asked[k] {
			continue
		} else {
			asked[k] = true
		}
		var b strings.Builder
		if _, err := recorder.RunFFmpeg(ctx, StartArgs(f), func(l string) { b.WriteString(l + "\n") }); err == nil {
			ParseStarts(f, b.String(), starts)
		}
	}
	return starts
}

// streaming says OBS or another streaming program is open: saving then keeps
// to one part, so the stream is not disturbed.
func streaming() bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		switch strings.ToLower(windows.UTF16ToString(e.ExeFile[:])) {
		case "obs64.exe", "obs32.exe", "streamlabs obs.exe", "streamlabs desktop.exe", "twitchstudio.exe":
			return true
		}
	}
	return false
}

func freeIn(dir string) uint64 {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0
	}
	var free, all, allFree uint64
	if windows.GetDiskFreeSpaceEx(p, &free, &all, &allFree) != nil {
		return 0
	}
	return free
}

// fastSave makes the video in parts at once when that can be done, else (or
// when it fails here) as one. How fast each way was is kept, so the next saves
// use what is fastest on this PC.
func (a *app) fastSave(ctx context.Context, p *Project, o ExportOpts, zoom []ZoomPart, job, folder string, progress func(float64)) error {
	p.Normalize()
	dur, start := p.OutDuration(), time.Now()
	run := func(ctx context.Context, args []string, told func(float64, int)) error {
		frames := 0
		_, err := recorder.RunFFmpeg(ctx, args, func(line string) {
			if v, ok := strings.CutPrefix(line, "frame="); ok {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					frames = n
				}
			} else if v, ok := strings.CutPrefix(line, "out_time_us="); ok && told != nil {
				if us, err := strconv.ParseFloat(v, 64); err == nil {
					told(us/1e6, frames)
				}
			}
		})
		return err
	}
	size := fmt.Sprintf("%dx%d -> %dx%d %d fps, %s", p.Width, p.Height, o.OW, o.OH, o.FPS, o.Encoder)
	told := func(way string, frames int) {
		t := time.Since(start).Seconds()
		config.Logf("studio: saved %.0f s of video in %.1f s (%.0f frames a second; %s; %s)", dur, t, float64(frames)/t, way, size)
	}
	file := filepath.Join(a.dataDir, "save-speed.json")
	speeds := Speeds{}
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &speeds)
	}
	if strings.HasSuffix(o.Encoder, "_nvenc") && CanPart(o) && dur >= 120 && !streaming() {
		o.Pace = a.pace(ctx, p, o, size, filepath.Join(job, "pace"))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		start = time.Now()
		progress(0)
	}
	card := CardFits(p, o, zoom)
	kind := size
	if card {
		kind += ", cuts"
	}
	if o.Pace.Preset != "" {
		kind += ", " + o.Pace.String()
		size += ", step " + o.Pace.String()
	}
	for try := 0; try < 2 && CanPart(o) && dur >= 40 && runtime.NumCPU() >= 6 && !streaming(); try++ {
		way := speeds.NextWay(kind, card)
		if v, known := speeds[kind][way.key()]; known && v == 0 {
			break // no way of these works here
		}
		// the parts go where there is room for them twice over
		need := uint64(dur*float64(maxMbps(o.OH))/8*1e6) + 3e9
		dir := filepath.Join(job, "parts")
		if freeIn(job) < need {
			if freeIn(folder) < 2*need {
				break
			}
			dir = o.Out + ".parts"
		}
		if os.MkdirAll(dir, 0o755) != nil {
			break
		}
		q := *p
		po := o
		po.Card = way.Card
		start = time.Now()
		res, err := ExportParts(ctx, &q, po, zoom, min(2*way.N, int(dur/15)), way.N, dir, run, progress)
		_ = os.RemoveAll(dir)
		if err == nil {
			w := fmt.Sprintf("%d parts, %d at once, joined in %.1f s", res.Parts, way.N, res.Join.Seconds())
			if way.Card {
				w += ", on the card only"
			}
			told(w, res.Frames)
			if dur >= 60 {
				speeds.Note(kind, way, float64(res.Frames)/time.Since(start).Seconds())
				a.keepSpeeds(file, speeds)
			}
			return nil
		}
		_ = os.Remove(o.Out)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, ErrOnePart) {
			break
		}
		config.Logf("studio: saving %d parts at once (card only: %v) did not work, another way is used: %v", way.N, way.Card, err)
		speeds.Note(kind, way, 0)
		a.keepSpeeds(file, speeds)
	}
	start = time.Now()
	args, err := BuildExport(p, o, zoom)
	if err != nil {
		return err
	}
	frames := 0
	err = run(ctx, args, func(sec float64, n int) {
		frames = n
		progress(min(sec/max(dur, 0.1), 1))
	})
	if err == nil {
		told("as one", frames)
	}
	return err
}

// pace is the encoder's step for this video: what was measured for it before,
// or measured now (a few seconds, once for a video).
func (a *app) pace(ctx context.Context, p *Project, o ExportOpts, size, dir string) Pace {
	var kept struct {
		Last   map[string]Pace `json:"last"`   // by the kind of save: tried first for the next video
		Videos map[string]Pace `json:"videos"` // by the video and the kind of save
	}
	file := filepath.Join(a.dataDir, "save-pace.json")
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &kept)
	}
	size += ", " + o.Quality
	key := strings.ToLower(p.Source) + "|" + size
	if st, err := os.Stat(p.Source); err == nil {
		key += "|" + strconv.FormatInt(st.Size(), 10)
	}
	if c, ok := kept.Videos[key]; ok {
		return c
	}
	if freeIn(filepath.Dir(dir)) < 6e9 {
		return Pace{}
	}
	a.emit("st_export", map[string]any{"pct": 0, "step": "measure"})
	start := time.Now()
	best, note, err := FindPace(ctx, p, o, kept.Last[size], dir, func(ctx context.Context, args []string, line func(string)) error {
		_, err := recorder.RunFFmpeg(ctx, args, line)
		return err
	})
	if ctx.Err() != nil {
		return Pace{}
	}
	config.Logf("studio: encoder step for this video: %s, measured in %.1f s (%s)", best, time.Since(start).Seconds(), note)
	if err != nil {
		config.Logf("studio: measuring the encoder's steps did not work: %v", err)
		return Pace{}
	}
	if kept.Last == nil {
		kept.Last = map[string]Pace{}
	}
	if kept.Videos == nil || len(kept.Videos) > 200 {
		kept.Videos = map[string]Pace{}
	}
	kept.Videos[key] = best
	if best.Preset != "" {
		kept.Last[size] = best
	}
	if b, err := json.MarshalIndent(kept, "", " "); err == nil {
		_ = os.WriteFile(file, b, 0o644)
	}
	return best
}

func (a *app) keepSpeeds(file string, s Speeds) {
	if b, err := json.MarshalIndent(s, "", " "); err == nil {
		_ = os.WriteFile(file, b, 0o644)
	}
}

// maxMbps is the most the encoder is let to use at this height.
func maxMbps(h int) int {
	switch {
	case h >= 2000:
		return 120
	case h >= 1400:
		return 70
	}
	return 45
}
