package qr

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestEncode(t *testing.T) {
	for n := 1; n <= 213; n += 7 {
		m, err := Encode(strings.Repeat("a", n))
		if err != nil {
			t.Fatal(n, err)
		}
		if (len(m)-17)%4 != 0 || !m[0][0] || !m[len(m)-8][8] {
			t.Fatal(n, "wrong shape")
		}
	}
	if _, err := Encode(strings.Repeat("a", 214)); err == nil {
		t.Fatal("too long is an error")
	}
	// QR_OUT: write codes for a reader to check (done with OpenCV when this was made)
	if dir := os.Getenv("QR_OUT"); dir != "" {
		for i, s := range samples() {
			v, _ := SVG(s)
			_ = os.WriteFile(dir+"/"+string(rune('a'+i))+".svg", []byte(v), 0o644)
			_ = os.WriteFile(dir+"/"+string(rune('a'+i))+".txt", []byte(s), 0o644)
		}
	}
	h := sha256.New()
	for _, s := range samples() {
		v, err := SVG(s)
		if err != nil {
			t.Fatal(err)
		}
		h.Write([]byte(v))
	}
	if got := hex.EncodeToString(h.Sum(nil))[:16]; got != checked {
		t.Fatalf("the codes changed (%s): check them again with a reader", got)
	}
}

const checked = "72c5a9cd6a549c23" // read back right by OpenCV, 26 Dec 2026

func samples() []string {
	u := "http://192.168.100.123:54321/k9Xw2LmQ8vRt/"
	return []string{"hi", u, u + strings.Repeat("abc-", 10), u + strings.Repeat("Z9", 38), u + strings.Repeat("path/", 28), strings.Repeat("x", 213)}
}
