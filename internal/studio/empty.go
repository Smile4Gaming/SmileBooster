package studio

import (
	"strconv"
	"strings"
)

// baseVideo is the video a new project works on (its size, frame rate and
// sound tracks become the project's): the first with sound, else the first.
// -1 when there is no video.
func baseVideo(list []MediaItem) int {
	first := -1
	for i, m := range list {
		if m.Kind != "video" {
			continue
		}
		if m.Audio > 0 {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}

// startWith puts the files in a new project of list[base]: every one among
// its files, and the videos one after another on the timeline.
func (p *Project) startWith(list []MediaItem, base int) {
	p.Segments, p.Media = nil, nil
	seen := map[string]bool{}
	for i, m := range list {
		if k := strings.ToLower(m.File); seen[k] {
			continue
		} else {
			seen[k] = true
		}
		m.ID = "m" + strconv.Itoa(i+1)
		p.Media = append(p.Media, m)
		if m.Kind != "video" {
			continue
		}
		s := Segment{ID: "s" + strconv.Itoa(i+1), Out: m.Len, Speed: 1}
		if i != base {
			s.Src = m.File
		}
		p.Segments = append(p.Segments, s)
	}
	p.Normalize()
}
