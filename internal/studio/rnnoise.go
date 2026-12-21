package studio

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The AI noise removal model ("beguiling-drafter" from GregorR's
// rnnoise-models: voice recorded with fans, AC and computers behind it). Its
// maker notes the trained weights are not subject to copyright. Kept inside
// the program, so it works without internet.
//
//go:embed rnnoise_bd.rnnn.gz
var rnnModelGz []byte

// RNNModel is where the model file sits on disk ("" until SetupRNNModel).
var RNNModel string

// SetupRNNModel writes the model into dir (once) and remembers its path.
func SetupRNNModel(dir string) error {
	zr, err := gzip.NewReader(bytes.NewReader(rnnModelGz))
	if err != nil {
		return err
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	p := filepath.Join(dir, "rnnoise-bd.rnnn")
	if st, err := os.Stat(p); err != nil || st.Size() != int64(len(data)) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
	}
	RNNModel = p
	return nil
}

// FilterPath writes a file path as an FFmpeg filter option value: forward
// slashes, quoted, and the drive's colon escaped (C\:/...), which works on
// Windows where a plain C: would split the options.
func FilterPath(p string) string {
	p = strings.ReplaceAll(filepath.ToSlash(p), `\`, "/")
	p = strings.ReplaceAll(p, "'", `'\''`)
	p = strings.ReplaceAll(p, ":", `\:`)
	return "'" + p + "'"
}
