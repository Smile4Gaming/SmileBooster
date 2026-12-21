package studio

import "testing"

func TestMediaKind(t *testing.T) {
	for name, want := range map[string]string{
		`C:\a\logo.PNG`: "image", "x.webp": "image", "beat.mp3": "audio", "v.WAV": "audio",
		"clip.mp4": "video", "rec.mkv": "video", "notes.txt": "", "noext": "",
	} {
		if got := MediaKind(name); got != want {
			t.Errorf("%s: got %q want %q", name, got, want)
		}
	}
}

func TestAudioTracksAndMedia(t *testing.T) {
	p := New(Info{File: `C:\Clips\a.mp4`, Duration: 30, Width: 1920, Height: 1080, FPS: 60})
	p.Normalize()
	if p.AudioTracks != 1 {
		t.Fatalf("a new project has one sound track, got %d", p.AudioTracks)
	}
	p.AudioTracks = 3
	p.Audio = []AudioClip{
		{ID: "a1", Kind: "sfx", File: "x.wav", Start: 1, Len: 1, Volume: 100, Track: 2},
		{ID: "a2", Kind: "sfx", File: "y.wav", Start: 1, Len: 1, Volume: 100, Track: 9},
	}
	p.Media = []MediaItem{
		{ID: "m1", Kind: "image", File: `C:\a\p.png`, Name: "p"},
		{ID: "m2", Kind: "image", File: `c:\A\P.png`, Name: "same file"},
		{ID: "m3", Kind: "video", File: `C:\a\v.mp4`, Name: "a video", Len: 5, W: 1280, H: 720},
		{ID: "m4", Kind: "audio", File: `C:\a\s.mp3`, Name: "s", Len: 3},
	}
	p.Normalize()
	if p.Audio[0].Track != 2 || p.Audio[1].Track != 2 {
		t.Fatalf("tracks: %d %d", p.Audio[0].Track, p.Audio[1].Track)
	}
	if len(p.Media) != 3 || p.Media[0].ID != "m1" || p.Media[1].ID != "m3" || p.Media[2].ID != "m4" {
		t.Fatalf("media: %+v", p.Media)
	}
	p.AudioTracks = 50
	p.Normalize()
	if p.AudioTracks != MaxAudioTracks {
		t.Fatalf("too many tracks kept: %d", p.AudioTracks)
	}
}
