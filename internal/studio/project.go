// Package studio is the clip editor: the project (what the owner changed),
// how it maps to the final video, and the FFmpeg command that makes it.
// The window itself lives in the Windows-only files.
package studio

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Project is everything changed in one clip. Times of pieces (segments) and
// zoom areas are in the source clip; everything placed on top (text,
// stickers, music, captions) is in the final video's time.
type Project struct {
	Version  int         `json:"version"`
	Source   string      `json:"source"`
	Duration float64     `json:"duration"`
	Width    int         `json:"width"`
	Height   int         `json:"height"`
	FPS      int         `json:"fps"`
	Segments []Segment   `json:"segments"`
	Tracks   []Track     `json:"tracks"`
	Overlays []Overlay   `json:"overlays"`
	Audio    []AudioClip `json:"audio"`
	Duck     int         `json:"duck"` // music goes down by this % while the mic talks
	Zoom     Zoom        `json:"zoom"`
	Captions Captions    `json:"captions"`
	Vertical Vertical    `json:"vertical"`
	// the mixer's music and sound-effects channels (every clip of that kind
	// together), and markers put on the final video's time
	Music   *Bus      `json:"music,omitempty"` // older projects only: moved to the tracks (see rowsFromBuses)
	SFX     *Bus      `json:"sfx,omitempty"`
	Markers []float64 `json:"markers,omitempty"`
	// sound tracks for placed sounds (at least one), and the project's files
	AudioTracks int `json:"audio_tracks"`
	// VTracks are the video tracks above the main one, lowest first
	VTracks []VTrack `json:"vtracks,omitempty"`
	// Rows are the mixer channels of the audio tracks (one per track, by index)
	Rows  []Bus       `json:"rows,omitempty"`
	Media []MediaItem `json:"media,omitempty"`
	// Loud evens the whole sound to a platform's loudness when saving:
	// youtube | tiktok | twitch ("" or "off" = left as it is)
	Loud string `json:"loud,omitempty"`
	// Fade brings the whole finished video (everything on it) in from black
	// at the start and out to black at the end
	Fade EdgeFade `json:"fade"`
	// Thumb is the video's thumbnail as the page's maker left it
	Thumb map[string]any `json:"thumb,omitempty"`
}

// EdgeFade is the whole video's fade at its start and end (seconds; 0 = none).
type EdgeFade struct {
	In        float64 `json:"in"`
	Out       float64 `json:"out"`
	NoPicture bool    `json:"no_picture,omitempty"` // only the sound fades
	NoSound   bool    `json:"no_sound,omitempty"`   // only the picture fades
}

// fades says the whole video fades at all.
func (f EdgeFade) fades() bool { return (f.In > 0 || f.Out > 0) && !(f.NoPicture && f.NoSound) }

// Bus is one mixer channel for a kind of placed sound.
type Bus struct {
	Volume int      `json:"volume"` // % 0..200
	Mute   bool     `json:"mute"`
	Fx     *AudioFx `json:"fx,omitempty"` // sound filters on the whole channel
}

// Gain is the channel's volume as a factor (0 when muted).
func (b *Bus) Gain() float64 {
	if b == nil {
		return 1
	}
	if b.Mute {
		return 0
	}
	return float64(b.Volume) / 100
}

// RowFor is the mixer channel of the audio track a placed sound is on.
func (p *Project) RowFor(a AudioClip) *Bus {
	if a.Track >= 0 && a.Track < len(p.Rows) {
		return &p.Rows[a.Track]
	}
	return nil
}

// rowsFromBuses: the mixer used to have one "music" and one "effects"
// channel; now every audio track has its own. What was set on the old two
// moves to the sounds (their volume) and to the tracks they are on (filters),
// so an older project sounds the same.
func (p *Project) rowsFromBuses() {
	for _, kb := range []struct {
		bus   **Bus
		music bool
	}{{&p.Music, true}, {&p.SFX, false}} {
		b := *kb.bus
		if b == nil {
			continue
		}
		g := b.Gain()
		for i := range p.Audio {
			a := &p.Audio[i]
			if (a.Kind == "music") != kb.music {
				continue
			}
			if g != 1 {
				a.Volume = int(math.Round(float64(a.Volume) * g))
			}
			if b.Fx != nil && a.Track >= 0 && a.Track < len(p.Rows) && p.Rows[a.Track].Fx == nil {
				fx := *b.Fx
				p.Rows[a.Track].Fx = &fx
			}
		}
		*kb.bus = nil
	}
}

// Segment is one kept piece of the source.
type Segment struct {
	ID    string      `json:"id"`
	In    float64     `json:"in"`
	Out   float64     `json:"out"`
	Speed float64     `json:"speed"`           // 0.25 .. 4
	Mute  []int       `json:"mute,omitempty"`  // tracks (index in Tracks) silent in this piece
	Trans *Transition `json:"trans,omitempty"` // how this piece comes in after the one before
	// Gap is empty time (black, no sound) before this piece. The pieces play in
	// their order in the list, which can differ from their order in the source.
	Gap float64 `json:"gap,omitempty"`
	// Src is another video from the project's files this piece comes from
	// ("" = the clip the studio opened); Look is how it sits in the frame
	Src  string `json:"src,omitempty"`
	Look *Look  `json:"look,omitempty"`
	// FadeIn/FadeOut: seconds at the start/end of the piece coming from black
	// and going to black, its recorded sound rising and falling with it
	FadeIn  float64 `json:"fade_in,omitempty"`
	FadeOut float64 `json:"fade_out,omitempty"`
	// Keys move the picture over time (size, place, turn); At is the time in
	// the piece's source, so the points stay on the same moment when it is trimmed
	Keys   []Key  `json:"keys,omitempty"`
	KeyLin bool   `json:"key_lin,omitempty"` // straight changes instead of smooth ones
	Color  *Color `json:"color,omitempty"`   // changed colours
	// Key: its background, of one colour, is taken away
	Key *BackKey `json:"key,omitempty"`
	// Rev: this piece plays backwards (Src is the turned file); it was made
	// from this stretch, so it can be turned back
	Rev *RevOf `json:"rev,omitempty"`
}

// BackKey says which colour of a piece goes, and what shows in its place. The
// page makes the table of what stays (see MatteID) and the picture behind.
type BackKey struct {
	C    string  `json:"c"`              // the colour, #rrggbb
	T    float64 `json:"t"`              // strength, 0..100
	S    float64 `json:"s"`              // softness of the edges, 0..100
	Keep bool    `json:"keep,omitempty"` // leave the colour's light on the edges
	BgC  string  `json:"bgc,omitempty"`  // the colour behind ("" = black)
	BgF  string  `json:"bgf,omitempty"`  // or a picture
}

// RevOf is what a backwards piece was made from.
type RevOf struct {
	Src string  `json:"src,omitempty"`
	In  float64 `json:"in"`
	Out float64 `json:"out"`
}

// Key is one point of a movement over time: at that moment the piece (or the
// overlay) has these values, and between two points they change gradually.
// For an overlay At is seconds from its start and Scale multiplies its size.
type Key struct {
	At    float64 `json:"at"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Scale float64 `json:"scale"`
	Rot   float64 `json:"rot"`
}

// normKeys sorts the points, keeps the values in range and drops repeats.
func normKeys(keys []Key, lo, hi, smax float64) []Key {
	var out []Key
	for _, k := range keys {
		if math.IsNaN(k.At+k.X+k.Y+k.Scale+k.Rot) || math.IsInf(k.At+k.X+k.Y+k.Scale+k.Rot, 0) {
			continue
		}
		if k.Scale == 0 {
			k.Scale = 1
		}
		k.At = math.Round(math.Max(0, k.At)*1000) / 1000
		k.X, k.Y = math.Round(clamp(k.X, lo, hi)*1000)/1000, math.Round(clamp(k.Y, lo, hi)*1000)/1000
		k.Scale = math.Round(clamp(k.Scale, 0.05, smax)*1000) / 1000
		k.Rot = math.Round(clamp(k.Rot, -3600, 3600)*10) / 10
		out = append(out, k)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	var keep []Key
	for _, k := range out {
		if n := len(keep); n > 0 && k.At-keep[n-1].At < 0.02 {
			keep[n-1] = k
			continue
		}
		keep = append(keep, k)
	}
	if len(keep) > 60 {
		keep = keep[:60]
	}
	return keep
}

// MaxVideoTracks is how many video tracks can sit above the main one.
const MaxVideoTracks = 4

// VTrack is one video track above the main one.
type VTrack struct {
	Mute bool `json:"mute,omitempty"`
	Hide bool `json:"hide,omitempty"`
}

// Transition joins a piece to the one before it.
type Transition struct {
	Type string  `json:"type"` // fade | fadeblack | whip | zoom | glitch | dissolve
	Dur  float64 `json:"dur"`
}

// Track is one recorded sound source.
type Track struct {
	Stream int      `json:"stream"` // audio stream number in the file
	Title  string   `json:"title"`
	Kind   string   `json:"kind"`   // mic | game | voice | other
	Volume int      `json:"volume"` // % 0..200
	Mute   bool     `json:"mute"`
	Fx     *AudioFx `json:"fx,omitempty"` // sound filters
}

// Overlay is text, a sticker, an emoji or a picture on top of the video. The
// page draws it; the export gets the drawn picture.
type Overlay struct {
	ID    string         `json:"id"`
	Kind  string         `json:"kind"` // text | sticker | emoji | image | video | cover
	Start float64        `json:"start"`
	End   float64        `json:"end"`
	X     float64        `json:"x"` // centre, 0..1 of the frame
	Y     float64        `json:"y"`
	W     float64        `json:"w"`           // width, 0..1 of the frame width
	H     float64        `json:"h,omitempty"` // kind "cover": height, 0..1 of the frame height
	Rot   float64        `json:"rot"`
	In    string         `json:"in"` // none | fade | pop | slide-up | slide-down | slide-left | slide-right
	Out   string         `json:"out"`
	Loop  string         `json:"loop,omitempty"` // moves all the time (the page draws it)
	Text  string         `json:"text,omitempty"`
	Src   string         `json:"src,omitempty"`
	Style map[string]any `json:"style,omitempty"`
	// Keys move it over time: place, size (Scale times its own) and turn
	Keys   []Key `json:"keys,omitempty"`
	KeyLin bool  `json:"key_lin,omitempty"`
	// kind "video", a video over the video: Src is one of the project's files,
	// From where in it this starts, Vol its sound (%); Style has its shape
	// VT is the video track it sits on (1 = just above the main one; 0 = on the
	// texts row, over everything); FadeIn/FadeOut fade its picture and sound
	From    float64 `json:"from,omitempty"`
	Speed   float64 `json:"speed,omitempty"` // 0 = normal
	VT      int     `json:"vt,omitempty"`
	FadeIn  float64 `json:"fade_in,omitempty"`
	FadeOut float64 `json:"fade_out,omitempty"`
	Vol     int     `json:"vol,omitempty"`
	Color   *Color  `json:"color,omitempty"`
}

// AudioClip is music or a sound effect placed on the final video.
type AudioClip struct {
	ID      string  `json:"id"`
	Kind    string  `json:"kind"` // music | sfx
	File    string  `json:"file"`
	Name    string  `json:"name"`
	Start   float64 `json:"start"` // when it starts in the final video
	In      float64 `json:"in"`    // where in the file it starts
	Len     float64 `json:"len"`   // how long it plays
	Volume  int     `json:"volume"`
	FadeIn  float64 `json:"fade_in"`
	FadeOut float64 `json:"fade_out"`
	Track   int     `json:"track"` // which sound track (row) it sits on
	// Link ties it to a video piece (its id): they move together. LinkAt is the
	// moment of that piece's video where the sound starts.
	Link   string  `json:"link,omitempty"`
	LinkAt float64 `json:"link_at,omitempty"`
	// Beat shows the song's beats and makes things stick to them: 1 = as found,
	// 2 = twice as many, 0.5 = half (0 = off)
	Beat float64 `json:"beat,omitempty"`
}

// MediaItem is a file brought into the project ("project media"), ready to
// be put on the timeline.
type MediaItem struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"` // image | audio | video
	File string  `json:"file"`
	Name string  `json:"name"`
	Len  float64 `json:"len,omitempty"` // seconds, for sounds and videos
	// videos: picture size, frame rate, how many sound tracks, picture format
	W     int    `json:"w,omitempty"`
	H     int    `json:"h,omitempty"`
	FPS   int    `json:"fps,omitempty"`
	Audio int    `json:"audio,omitempty"`
	Codec string `json:"codec,omitempty"`
}

// Look is how a video piece sits in the frame: fitted with black bars or
// filling it, made bigger or smaller, moved, turned. Nil = as recorded.
type Look struct {
	Fit   string  `json:"fit,omitempty"`   // "" = whole picture with black bars | "fill" = fills the frame
	Scale float64 `json:"scale,omitempty"` // 1 = as fitted (0.05 .. 5)
	X     float64 `json:"x,omitempty"`     // the centre moved by this part of the frame's width
	Y     float64 `json:"y,omitempty"`     // ... and height
	Rot   float64 `json:"rot,omitempty"`   // degrees, clockwise
}

// plain says the look changes nothing.
func (l *Look) plain() bool {
	return l == nil || (l.Fit == "" && (l.Scale == 0 || l.Scale == 1) && l.X == 0 && l.Y == 0 && math.Mod(l.Rot, 360) == 0)
}

// video finds a video in the project's files by its path.
func (p *Project) video(file string) (MediaItem, bool) {
	for _, m := range p.Media {
		if m.Kind == "video" && strings.EqualFold(m.File, file) {
			return m, true
		}
	}
	return MediaItem{}, false
}

// MediaKind tells a file's kind by its extension: image, audio, video or "".
func MediaKind(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".gif", ".jpg", ".jpeg", ".webp":
		return "image"
	case ".mp3", ".wav", ".m4a", ".ogg", ".flac", ".aac", ".opus":
		return "audio"
	case ".mp4", ".mkv", ".mov", ".webm", ".avi", ".wmv", ".flv", ".m4v", ".ts":
		return "video"
	}
	return ""
}

// MaxAudioTracks is the most sound tracks a project can have.
const MaxAudioTracks = 8

// Zoom follows the mouse inside the chosen areas.
type Zoom struct {
	Level   float64 `json:"level"`   // 1.2 .. 3
	Regions []Range `json:"regions"` // source time
}

// Range is a stretch of time.
type Range struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// Captions are the words said, written on the video.
type Captions struct {
	On    bool           `json:"on"`
	Track int            `json:"track"`
	Lang  string         `json:"lang"`
	Lines []Caption      `json:"lines"` // final video time
	Style map[string]any `json:"style,omitempty"`
}

// Caption is one line on screen.
type Caption struct {
	sure []float64 // how sure Whisper is of each word, while captions are made
	From float64   `json:"from"`
	To   float64   `json:"to"`
	Text string    `json:"text"`
	// Words is when each word starts, counted from the line's start (nil = not
	// known: the page spreads the words over the line)
	Words []float64 `json:"w,omitempty"`
}

// Vertical is the 9:16 version (TikTok, Reels, Shorts).
type Vertical struct {
	On     bool   `json:"on"`
	Layout string `json:"layout"` // split (camera on top) | crop | blur
	Cam    *Rect  `json:"cam,omitempty"`
	Game   *Rect  `json:"game,omitempty"` // the part of the game shown below / in the middle
}

// Rect is an area of the source picture in pixels.
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Info describes the clip a new project starts from.
type Info struct {
	File     string
	Duration float64
	Width    int
	Height   int
	FPS      int
	Tracks   []string // audio track titles in file order
	Kinds    []string // recorded source kinds, same order ("mix" first when there is one)
	Cam      *Rect
}

// New starts a project: the whole clip, every recorded source at 100 %.
func New(in Info) *Project {
	p := &Project{Version: 1, Source: in.File, Duration: in.Duration, Width: in.Width, Height: in.Height, FPS: in.FPS,
		Segments: []Segment{{ID: "s1", In: 0, Out: in.Duration, Speed: 1}},
		Zoom:     Zoom{Level: 1.8}, Duck: 70,
		Captions: Captions{Lang: "ar"},
		Vertical: Vertical{Layout: "split", Cam: in.Cam}}
	if p.Vertical.Cam == nil {
		p.Vertical.Layout = "blur"
	}
	mixFirst := len(in.Tracks) > 1 && (strings.EqualFold(in.Tracks[0], "mix") || (len(in.Kinds) > 0 && in.Kinds[0] == "mix"))
	for i, t := range in.Tracks {
		if i == 0 && mixFirst {
			continue
		}
		kind := ""
		if i < len(in.Kinds) {
			kind = in.Kinds[i]
		}
		p.Tracks = append(p.Tracks, Track{Stream: i, Title: t, Kind: trackKind(kind, t), Volume: 100})
	}
	p.Normalize()
	return p
}

// trackKind sorts a source by what it records: the mic (for ducking and
// captions), voice chat (never ducked), or the game.
func trackKind(kind, title string) string {
	t := strings.ToLower(title)
	switch {
	case kind == "input" || strings.Contains(t, "mic") || strings.Contains(t, "مايك"):
		return "mic"
	case strings.Contains(t, "discord") || strings.Contains(t, "دسكورد") || strings.Contains(t, "teamspeak"):
		return "voice"
	case kind == "allbut" || kind == "output" || strings.Contains(t, "game") || strings.Contains(t, "لعب"):
		return "game"
	}
	return "other"
}

// MicTrack is the index of the microphone track (-1 when there is none).
func (p *Project) MicTrack() int {
	for i, t := range p.Tracks {
		if t.Kind == "mic" {
			return i
		}
	}
	return -1
}

func clamp(v, lo, hi float64) float64 { return math.Min(math.Max(v, lo), hi) }

// Normalize keeps every value in range and the pieces in order.
func (p *Project) Normalize() {
	if p.FPS <= 0 {
		p.FPS = 60
	}
	p.cleanIDs()
	// empty lists go to the page as [] (null broke it after "back to the original clip")
	if p.Overlays == nil {
		p.Overlays = []Overlay{}
	}
	if p.Audio == nil {
		p.Audio = []AudioClip{}
	}
	if p.Zoom.Regions == nil {
		p.Zoom.Regions = []Range{}
	}
	if p.Captions.Lines == nil {
		p.Captions.Lines = []Caption{}
	}
	for k := range p.Tracks {
		p.Tracks[k].Fx = p.Tracks[k].Fx.normalize()
	}
	// one mixer channel per audio track
	n := p.AudioTracks
	for _, a := range p.Audio {
		if a.Track+1 > n {
			n = a.Track + 1
		}
	}
	if n < 1 {
		n = 1
	}
	for len(p.Rows) < n {
		p.Rows = append(p.Rows, Bus{Volume: 100})
	}
	p.Rows = p.Rows[:n]
	p.rowsFromBuses()
	for i := range p.Rows {
		if p.Rows[i].Volume < 0 || p.Rows[i].Volume > 200 {
			p.Rows[i].Volume = 100
		}
		p.Rows[i].Fx = p.Rows[i].Fx.normalize()
	}
	var segs []Segment
	for _, s := range p.Segments {
		dur := p.Duration
		if s.Src != "" { // a piece of another video: only while that video is in the project's files
			m, ok := p.video(s.Src)
			if !ok || m.Len <= 0 {
				continue
			}
			dur = m.Len
		}
		s.In = clamp(s.In, 0, dur)
		s.Out = clamp(s.Out, 0, dur)
		if s.Look != nil {
			l := *s.Look
			if l.Fit != "fill" {
				l.Fit = ""
			}
			if l.Scale == 0 {
				l.Scale = 1
			}
			l.Scale = math.Round(clamp(l.Scale, 0.05, 5)*1000) / 1000
			l.X, l.Y = math.Round(clamp(l.X, -1.5, 1.5)*1000)/1000, math.Round(clamp(l.Y, -1.5, 1.5)*1000)/1000
			l.Rot = math.Round(math.Mod(l.Rot, 360)*10) / 10
			s.Look = &l
			if l.plain() {
				s.Look = nil
			}
		}
		s.Keys = normKeys(s.Keys, -1.5, 1.5, 5)
		s.Color = s.Color.normalize()
		if s.Key != nil && !hexColor.MatchString(s.Key.C) {
			s.Key = nil
		}
		if s.Speed <= 0 {
			s.Speed = 1
		}
		s.Speed = clamp(s.Speed, 0.25, 4)
		if s.Out-s.In < 0.1 {
			continue
		}
		var mute []int
		for _, m := range s.Mute {
			if m >= 0 && m < len(p.Tracks) {
				mute = append(mute, m)
			}
		}
		s.Mute = mute
		segs = append(segs, s)
	}
	// the same moment may play in more than one piece (a copied piece repeats it)
	kept := segs[:0]
	for _, s := range segs {
		if s.Out-s.In >= 0.1 {
			kept = append(kept, s)
		}
	}
	segs = kept
	for i := range segs {
		segs[i].Gap = math.Round(clamp(segs[i].Gap, 0, 3600)*1000) / 1000
		d := segs[i].Dur()
		segs[i].FadeOut = math.Round(clamp(segs[i].FadeOut, 0, d)*100) / 100
		segs[i].FadeIn = math.Round(clamp(segs[i].FadeIn, 0, d-segs[i].FadeOut)*100) / 100
		if segs[i].Gap < 0.01 {
			segs[i].Gap = 0
		}
		t := segs[i].Trans
		if i == 0 || t == nil || t.Type == "" || t.Type == "none" || segs[i].Gap > 0 { // a gap breaks the join
			segs[i].Trans = nil
			continue
		}
		limit := math.Min(segs[i-1].Dur(), segs[i].Dur()) / 2
		if i >= 2 && segs[i-1].Trans != nil { // the piece before also overlaps its own previous one
			limit = math.Min(limit, (segs[i-1].Dur()-segs[i-1].Trans.Dur)/2)
		}
		t.Dur = clamp(t.Dur, 0.1, math.Max(0.1, limit))
		if _, ok := xfadeName[t.Type]; !ok {
			t.Type = "fade"
		}
		if limit < 0.1 {
			segs[i].Trans = nil
		}
	}
	p.Segments = segs
	p.normVideos()
	// the whole video's fades fit in it
	f := &p.Fade
	f.In, f.Out = clamp(f.In, 0, 10), clamp(f.Out, 0, 10)
	if od := p.OutDuration(); f.In+f.Out > od && f.In+f.Out > 0 {
		k := od / (f.In + f.Out)
		f.In, f.Out = f.In*k, f.Out*k
	}
	f.In, f.Out = math.Round(f.In*100)/100, math.Round(f.Out*100)/100
	for i := range p.Tracks {
		p.Tracks[i].Volume = int(clamp(float64(p.Tracks[i].Volume), 0, 200))
	}
	p.Duck = int(clamp(float64(p.Duck), 0, 90))
	if p.Zoom.Level == 0 {
		p.Zoom.Level = 1.8
	}
	p.Zoom.Level = clamp(p.Zoom.Level, 1.1, 3)
	out := p.OutDuration()
	ovs := []Overlay{}
	for _, o := range p.Overlays {
		o.Start = clamp(o.Start, 0, out)
		o.End = clamp(o.End, o.Start, out)
		if o.Kind != "video" {
			o.VT = 0
		}
		o.W = clamp(o.W, 0.02, 1.5)
		o.Keys = normKeys(o.Keys, -0.5, 1.5, 10)
		if o.Kind == "cover" {
			o.normCover()
		}
		if o.End-o.Start >= 0.1 {
			ovs = append(ovs, o)
		}
	}
	p.Overlays = ovs
	var aus []AudioClip
	for _, a := range p.Audio {
		a.Volume = int(clamp(float64(a.Volume), 0, 200))
		a.In = math.Max(a.In, 0)
		a.Start = math.Max(a.Start, 0)
		a.Len = math.Min(a.Len, out-a.Start)
		a.FadeIn = clamp(a.FadeIn, 0, a.Len/2)
		a.FadeOut = clamp(a.FadeOut, 0, a.Len/2)
		if a.Len >= 0.05 && a.File != "" {
			aus = append(aus, a)
		}
	}
	p.Audio = aus
	p.AudioTracks = int(clamp(float64(p.AudioTracks), 1, MaxAudioTracks))
	for i := range p.Audio {
		p.Audio[i].Track = int(clamp(float64(p.Audio[i].Track), 0, float64(p.AudioTracks-1)))
	}
	var media []MediaItem
	seenMedia := map[string]bool{}
	for _, m := range p.Media {
		key := strings.ToLower(m.File)
		if m.File == "" || seenMedia[key] || (m.Kind != "image" && m.Kind != "audio" && m.Kind != "video") || len(media) >= 200 {
			continue
		}
		seenMedia[key] = true
		media = append(media, m)
	}
	p.Media = media
	p.Music, p.SFX = nil, nil // now one channel per audio track (moved over above)
	all := make([]float64, 0, len(p.Markers))
	for _, m := range p.Markers {
		all = append(all, clamp(m, 0, out))
	}
	sort.Float64s(all)
	var marks []float64
	for _, m := range all { // two markers at the same moment are one
		if len(marks) > 0 && m-marks[len(marks)-1] < 0.05 {
			continue
		}
		marks = append(marks, m)
	}
	p.Markers = marks
	if p.Vertical.Layout == "" {
		p.Vertical.Layout = "blur"
	}
	if p.Vertical.Layout == "split" && p.Vertical.Cam == nil {
		p.Vertical.Layout = "blur"
	}
}

// Dur is how long the piece lasts in the final video.
func (s Segment) Dur() float64 { return (s.Out - s.In) / s.Speed }

// Starts is where each piece begins in the final video (transitions overlap).
func (p *Project) Starts() []float64 {
	st := make([]float64, len(p.Segments))
	t := 0.0
	for i, s := range p.Segments {
		t += s.Gap
		if i > 0 && s.Trans != nil {
			t -= s.Trans.Dur
		}
		st[i] = t
		t += s.Dur()
	}
	return st
}

// OutDuration is the length of the final video.
func (p *Project) OutDuration() float64 {
	if len(p.Segments) == 0 {
		return 0
	}
	return math.Max(p.mainEnd(), p.topEnd())
}

// mainEnd is where the main video track ends.
func (p *Project) mainEnd() float64 {
	n := len(p.Segments) - 1
	return p.Starts()[n] + p.Segments[n].Dur()
}

// topEnd is where the last video on the tracks above ends (it can play on
// after the main track, over black).
func (p *Project) topEnd() float64 {
	end := 0.0
	for _, o := range p.Overlays {
		if o.Kind == "video" && o.VT > 0 {
			end = math.Max(end, o.End)
		}
	}
	return end
}

// normVideos keeps the videos over the video within their files and tracks,
// and puts the ones on tracks first, lowest track first (the drawing order).
func (p *Project) normVideos() {
	if len(p.VTracks) > MaxVideoTracks {
		p.VTracks = p.VTracks[:MaxVideoTracks]
	}
	var keep []Overlay
	for _, o := range p.Overlays {
		if o.Kind == "video" {
			m, ok := p.video(o.Src)
			if !ok || m.Len <= 0 || m.W <= 0 || m.H <= 0 {
				continue
			}
			if o.Speed <= 0 {
				o.Speed = 1
			}
			o.Speed = clamp(o.Speed, 0.25, 4)
			o.Start = math.Max(0, o.Start)
			o.From = clamp(o.From, 0, math.Max(0, m.Len-0.1))
			o.End = math.Min(o.End, o.Start+(m.Len-o.From)/o.Speed)
			d := math.Max(0, o.End-o.Start)
			o.FadeOut = math.Round(clamp(o.FadeOut, 0, d)*100) / 100
			o.FadeIn = math.Round(clamp(o.FadeIn, 0, d-o.FadeOut)*100) / 100
			o.Vol = int(clamp(float64(o.Vol), 0, 200))
			o.VT = int(clamp(float64(o.VT), 0, float64(len(p.VTracks))))
			o.Color = o.Color.normalize()
			if d < 0.1 {
				continue
			}
		}
		keep = append(keep, o)
	}
	rank := func(o Overlay) int {
		if o.Kind == "video" && o.VT > 0 {
			return o.VT
		}
		if o.Kind == "cover" { // over the videos, under the texts
			return MaxVideoTracks + 1
		}
		return MaxVideoTracks + 2
	}
	sort.SliceStable(keep, func(i, j int) bool { return rank(keep[i]) < rank(keep[j]) })
	p.Overlays = keep
}

// ToOutput maps a moment of the source to the final video (ok=false when that
// moment was cut out).
func (p *Project) ToOutput(src float64) (float64, bool) {
	st := p.Starts()
	for i, s := range p.Segments {
		if s.Src == "" && src >= s.In && src < s.Out {
			return st[i] + (src-s.In)/s.Speed, true
		}
	}
	return 0, false
}

// OnlyCuts says the project just keeps pieces at normal speed with nothing on
// top, so it can be saved without making the picture again.
func (p *Project) OnlyCuts() bool {
	if len(p.Overlays) > 0 || len(p.Audio) > 0 || len(p.Zoom.Regions) > 0 || (p.Captions.On && len(p.Captions.Lines) > 0) || p.Vertical.On {
		return false
	}
	for _, s := range p.Segments {
		if s.Speed != 1 || s.Trans != nil || len(s.Mute) > 0 || s.Gap > 0 || s.FadeIn > 0 || s.FadeOut > 0 || p.Fade.fades() || s.Src != "" || s.Look != nil || len(s.Keys) > 0 || s.Color != nil || s.Key != nil {
			return false
		}
	}
	for _, t := range p.Tracks {
		if t.Volume != 100 || t.Mute {
			return false
		}
	}
	return true
}

// DraftPath is where the project of a clip is saved while editing.
func DraftPath(dataDir, source string) string {
	h := sha1.Sum([]byte(strings.ToLower(source)))
	return filepath.Join(dataDir, "studio", "drafts", hex.EncodeToString(h[:8])+".json")
}

// Save writes the draft.
func (p *Project) Save(path string) error {
	b, err := json.MarshalIndent(p, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads a draft; it must belong to the same clip (same length).
func Load(path string, in Info) (*Project, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Project
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	if p.Version != 1 || math.Abs(p.Duration-in.Duration) > 0.5 {
		return nil, fmt.Errorf("draft is for another version of the clip")
	}
	p.Source = in.File
	p.Normalize()
	return &p, nil
}

var idRx = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)

// cleanID gives back an id the page can use as it is; one with anything else
// in it (a project file changed by hand) becomes a plain one, always the same.
func cleanID(id string) string {
	if id == "" || idRx.MatchString(id) {
		return id
	}
	h := sha1.Sum([]byte(id))
	return "x" + hex.EncodeToString(h[:6])
}

func (p *Project) cleanIDs() {
	for i := range p.Segments {
		p.Segments[i].ID = cleanID(p.Segments[i].ID)
	}
	for i := range p.Overlays {
		p.Overlays[i].ID = cleanID(p.Overlays[i].ID)
	}
	for i := range p.Audio {
		p.Audio[i].ID, p.Audio[i].Link = cleanID(p.Audio[i].ID), cleanID(p.Audio[i].Link)
	}
	for i := range p.Media {
		p.Media[i].ID = cleanID(p.Media[i].ID)
	}
}
