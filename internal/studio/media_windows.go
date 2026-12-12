//go:build windows

package studio

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gamebooster/internal/i18n"
	"gamebooster/internal/winsys"
)

// errVideoLater: videos come with the multi-clip timeline (3.0).
var errVideoLater = errors.New("video")

// mediaEntry is what the page gets for a file brought into the project.
func (a *app) mediaEntry(dst, name string) map[string]any {
	return map[string]any{"file": dst, "url": a.urlFor(dst), "name": strings.TrimSuffix(name, filepath.Ext(name)), "kind": MediaKind(dst)}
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
			if k := MediaKind(f); k != "image" && k != "audio" {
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
	b("stMediaAdd", func() []map[string]any {
		files, ok := winsys.PickOpenFiles(i18n.T("أضف ملفات للمشروع"), i18n.T("صور وأصوات"),
			"*.png;*.gif;*.jpg;*.jpeg;*.webp;*.mp3;*.wav;*.m4a;*.ogg;*.flac;*.aac;*.opus", winsys.DesktopDir())
		if !ok {
			return nil
		}
		var out []map[string]any
		for _, src := range files {
			if k := MediaKind(src); k != "image" && k != "audio" {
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
