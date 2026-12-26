package studio

import (
	"os"
	"path/filepath"
	"strings"

	"gamebooster/internal/recorder"
)

// saveName is the name of a saved video without its ending: what the user
// typed (with the kind after it when several are saved), or the clip's name
// and the kind.
func saveName(clip string, m ExportMedia, kind string) string {
	if t := fileName(m.Title); t != "" {
		if m.Several {
			return t + " - " + kind
		}
		return t
	}
	if n := fileName(m.Name); n != "" {
		kind = n
	}
	return clip + " - " + kind
}

// fileName keeps only what Windows allows in a file's name.
func fileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	s = strings.Trim(s, " .")
	switch strings.ToUpper(s) { // names Windows keeps for itself
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "LPT1", "LPT2", "LPT3":
		s = "_" + s
	}
	return s
}

// ExportMedia is what the page drew for a video that is being saved, and its name.
type ExportMedia struct {
	Overlays map[string]FrameList `json:"overlays"`
	Captions FrameList            `json:"captions"`
	CapY     int                  `json:"cap_y"`
	Name     string               `json:"name"`    // what the file is called after the clip's name ("" = the preset's)
	Title    string               `json:"title"`   // the whole name the user typed ("" = the clip's name)
	Several  bool                 `json:"several"` // more than one version: the kind goes after the title
	Note     string               `json:"note"`    // titles and hashtags, for a text file next to the video ("" = none)
	// videos over the video: their drawn shape and border
	Pips map[string]struct {
		Mask  string `json:"mask"`
		Frame string `json:"frame"`
	} `json:"pips"`
	Backs map[string]string `json:"backs"`  // pictures behind pieces whose background is taken away
	Luts  map[string]string `json:"luts"`   // colour tables
	LutOf map[string]string `json:"lut_of"` // piece or overlay id -> its table
}

// FrameList is drawn pictures with how long each shows.
type FrameList struct {
	Files []string  `json:"files"`
	Durs  []float64 `json:"durs"`
}

// writeNote puts the titles and hashtags in a text file next to the video, with
// the same name. Nothing that is there is written over.
func writeNote(video, title, note string) (string, error) {
	if note = strings.TrimSpace(note); note == "" || len(note) > 64<<10 {
		return "", nil
	}
	name := fileName(title)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	}
	f := recorder.UniquePath(filepath.Join(filepath.Dir(video), name+".txt"))
	// the mark at the start and the line ends are for older Notepads
	text := "\ufeff" + strings.ReplaceAll(strings.ReplaceAll(note, "\r", ""), "\n", "\r\n") + "\r\n"
	return f, os.WriteFile(f, []byte(text), 0o644)
}
