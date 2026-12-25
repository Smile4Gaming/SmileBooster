// Package montage lists the finished videos and any other files the user keeps
// in folders of his own, to watch them or send them to the phone. It only looks:
// nothing is moved, renamed or deleted.
package montage

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Item is one file.
type Item struct {
	File     string  `json:"file"`
	Title    string  `json:"title"`
	Kind     string  `json:"kind"` // video | image | audio | other
	Ext      string  `json:"ext"`
	Date     string  `json:"date"`
	Size     int64   `json:"size"`
	Duration float64 `json:"duration,omitempty"`
	Width    int     `json:"width,omitempty"`
	Height   int     `json:"height,omitempty"`
	Studio   bool    `json:"studio,omitempty"` // made in the studio
	Cloud    bool    `json:"cloud,omitempty"`  // only its name is on this PC: opening it would download it
}

const (
	MaxFiles = 3000 // in all folders together
	maxDepth = 3    // folders inside folders
	maxTime  = 6 * time.Second
)

var kinds = map[string]string{}

func init() {
	for kind, list := range map[string]string{
		"video": "mp4 mov mkv webm avi m4v wmv flv ts mts m2ts mpg mpeg 3gp",
		"image": "jpg jpeg png gif webp bmp heic heif avif tif tiff",
		"audio": "mp3 wav m4a aac ogg opus flac wma",
	} {
		for _, e := range strings.Fields(list) {
			kinds[e] = kind
		}
	}
}

// Ext is a file's ending, small letters, without the dot.
func Ext(file string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(file), "."))
}

// Kind says what a file is, by its ending.
func Kind(file string) string {
	if k := kinds[Ext(file)]; k != "" {
		return k
	}
	return "other"
}

// unfinished files, and ones Windows and other programs leave in folders
var junk = regexp.MustCompile(`(?i)^(desktop\.ini|thumbs\.db|\..*|~\$.*|.*\.(tmp|temp|part|partial|crdownload|download|lnk|url)|.*\.recording-\d+\.mkv|.*\.saving\.mp4)$`)

// Title is a file's name without its ending.
func Title(file string) string {
	b := filepath.Base(file)
	if t := strings.TrimSuffix(b, filepath.Ext(b)); t != "" {
		return t
	}
	return b
}

// Scan lists the files in dirs. skip (may be nil) leaves a file out. more says
// that there were too many to list.
func Scan(dirs []string, skip func(file string) bool) (items []Item, more bool) {
	seen, end := map[string]bool{}, time.Now().Add(maxTime)
	for _, dir := range dirs {
		dir = filepath.Clean(dir)
		depth := maxDepth
		if filepath.Dir(dir) == dir {
			depth = 0 // a whole drive: only what lies in it directly
		}
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if p == dir {
				return err
			}
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if len(items) >= MaxFiles || time.Now().After(end) {
				more = true
				return fs.SkipAll
			}
			rel, _ := filepath.Rel(dir, p)
			if d.IsDir() {
				if strings.Count(rel, string(filepath.Separator)) >= depth || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "$") {
					return fs.SkipDir
				}
				if i, err := d.Info(); err == nil && attrs(i).hidden {
					return fs.SkipDir
				}
				return nil
			}
			key := strings.ToLower(p)
			if junk.MatchString(d.Name()) || seen[key] || (skip != nil && skip(p)) {
				return nil
			}
			i, err := d.Info()
			if err != nil || !i.Mode().IsRegular() {
				return nil
			}
			at := attrs(i)
			if at.hidden {
				return nil
			}
			seen[key] = true
			items = append(items, Item{File: p, Title: Title(p), Kind: Kind(p), Ext: Ext(p), Size: i.Size(), Cloud: at.cloud,
				Date: i.ModTime().Format("2006-01-02 15:04")})
			return nil
		})
	}
	return items, more
}

type attr struct{ hidden, cloud bool }

var (
	reDur  = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+(?:\.\d+)?)`)
	reSize = regexp.MustCompile(`Stream #\d+:\d+.*?: Video: .*?, (\d{2,5})x(\d{2,5})[ ,\[\r\n]`)
	reTurn = regexp.MustCompile(`rotation of -?(90|270)(\.0+)? degrees`)
)

// ReadInfo takes a file's length and picture size from FFmpeg's description of it.
func ReadInfo(log string) (dur float64, w, h int) {
	if m := reDur.FindStringSubmatch(log); m != nil {
		hh, _ := strconv.Atoi(m[1])
		mm, _ := strconv.Atoi(m[2])
		s, _ := strconv.ParseFloat(m[3], 64)
		dur = float64(hh*3600+mm*60) + s
	}
	if m := reSize.FindStringSubmatch(log + "\n"); m != nil {
		w, _ = strconv.Atoi(m[1])
		h, _ = strconv.Atoi(m[2])
		if reTurn.MatchString(log) {
			w, h = h, w
		}
	}
	return dur, w, h
}
