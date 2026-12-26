// Package screentr translates the English on the game's screen to Arabic: it
// takes a picture of the screen, reads the text in it with Windows' own reader
// and translates it on this PC with Mozilla's model. It looks at a picture
// only: it never opens, reads or changes anything of the game.
package screentr

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The English to Arabic model of Firefox Translations (MPL 2.0), as Mozilla
// released it. It comes from the npm registry and is checked against the sums
// of the original files before it is used.
const (
	ModelURL  = "https://registry.npmjs.org/@langle/mt-en-ar/-/mt-en-ar-2026.1125.0.tgz"
	ModelSize = 24332766
)

// ModelFile is one file of the model, in the parts it is packed in.
type ModelFile struct {
	Name, Packed, Sum string
}

// ModelFiles are the files the translation needs.
var ModelFiles = []ModelFile{
	{"model.bin", "model.enar.intgemm.alphas.bin", "ae659d7045fc2e5d6ba50583586a5d94ee4358d92c019847e37b57a0e627faa8"},
	{"lex.bin", "lex.50.50.enar.s2t.bin", "2b7194817c5dd9225ca90c0d908cc92e1d6d1f45625781a5feb037ac568d6a61"},
	{"vocab.spm", "vocab.enar.spm", "8d93c54aa5e2044c416ec680b5ff9af0227bd698521666e8b1a1ea1b041fbae8"},
}

// Dir is where the model is kept.
func Dir(dataDir string) string { return filepath.Join(dataDir, "translate") }

// Ready says the model is here (it was checked when it came).
func Ready(dir string) bool {
	for _, f := range ModelFiles {
		if st, err := os.Stat(filepath.Join(dir, f.Name)); err != nil || st.Size() == 0 {
			return false
		}
	}
	return true
}

type counter struct {
	r        io.Reader
	n        int64
	progress func(int64)
}

func (c *counter) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	if c.progress != nil {
		c.progress(c.n)
	}
	return n, err
}

// Download gets the model once. Nothing is kept unless every file is right.
func Download(ctx context.Context, url, dir, agent string, progress func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", agent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	z, err := gzip.NewReader(&counter{r: io.LimitReader(resp.Body, 64<<20), progress: func(n int64) { progress(n, ModelSize) }})
	if err != nil {
		return err
	}
	return unpack(tar.NewReader(z), dir)
}

// unpack joins the parts of each file, checks it and puts it in its place.
func unpack(t *tar.Reader, dir string) error {
	parts := map[string][]byte{}
	for {
		h, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		base := h.Name[strings.LastIndex(h.Name, "/")+1:]
		for _, f := range ModelFiles {
			if base != f.Packed && !strings.HasPrefix(base, f.Packed+".") {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(t, 64<<20))
			if err != nil {
				return err
			}
			parts[base] = b
		}
	}
	names := make([]string, 0, len(parts))
	for n := range parts {
		names = append(names, n)
	}
	sort.Strings(names) // fewer than ten parts each: their order is the alphabet's
	var tmps []string
	defer func() {
		for _, f := range tmps {
			_ = os.Remove(f)
		}
	}()
	for _, f := range ModelFiles {
		h := sha256.New()
		tmp := filepath.Join(dir, f.Name+".part")
		w, err := os.Create(tmp)
		if err != nil {
			return err
		}
		tmps = append(tmps, tmp)
		for _, n := range names {
			if n == f.Packed || strings.HasPrefix(n, f.Packed+".") {
				_, _ = h.Write(parts[n])
				if _, err := w.Write(parts[n]); err != nil {
					w.Close()
					return err
				}
			}
		}
		if err := w.Close(); err != nil {
			return err
		}
		if hex.EncodeToString(h.Sum(nil)) != f.Sum {
			return errors.New("the translation model doesn't match Mozilla's: " + f.Name)
		}
	}
	for _, f := range ModelFiles {
		if err := os.Rename(filepath.Join(dir, f.Name+".part"), filepath.Join(dir, f.Name)); err != nil {
			return err
		}
	}
	return nil
}
