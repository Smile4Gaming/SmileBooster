//go:build windows

package recorder

import (
	"io"
	"strings"
	"testing"
)

// A long error output must not look like a failed write: Go would report the
// engine as failed although it saved the file.
func TestTailTakesEverything(t *testing.T) {
	tl := &tail{}
	n, err := io.Copy(tl, strings.NewReader(strings.Repeat("x", 100_000)))
	if err != nil || n != 100_000 {
		t.Fatal(n, err)
	}
	for _, size := range []int{1, 6000, 7000, 9000} {
		if n, err := tl.Write(make([]byte, size)); n != size || err != nil {
			t.Fatal(size, n, err)
		}
	}
}
