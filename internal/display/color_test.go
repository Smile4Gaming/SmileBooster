package display

import (
	"encoding/binary"
	"testing"

	"gamebooster/internal/config"
)

func TestRampNeutralAndShape(t *testing.T) {
	id := Identity()
	for i := 0; i < 256; i++ {
		want := uint16(i * 257)
		if d := int(id[0][i]) - int(want); d > 1 || d < -1 {
			t.Fatalf("neutral ramp step %d = %d, want %d", i, id[0][i], want)
		}
	}
	c := config.NeutralColor()
	c.Gamma = [3]float64{1.4, 1.4, 1.4} // brighter darks
	r := RampFor(c)
	if r[0][64] <= id[0][64] || r[0][255] != 65535 || r[0][0] != 0 {
		t.Errorf("gamma 1.4: %d vs %d", r[0][64], id[0][64])
	}
	c = config.NeutralColor()
	c.Brightness[2] = 60 // only blue brighter
	r = RampFor(c)
	if r[2][128] <= id[2][128] || r[0][128] != id[0][128] {
		t.Error("per-channel brightness")
	}
	for i := 1; i < 256; i++ {
		if r[2][i] < r[2][i-1] {
			t.Fatal("ramp must not go down")
		}
	}
	if !Close(id, Identity()) || Close(id, r) {
		t.Error("Close")
	}
	if !config.NeutralColor().IsNeutral() || c.IsNeutral() {
		t.Error("IsNeutral")
	}
}

func TestICCLayout(t *testing.T) {
	c := config.NeutralColor()
	c.Contrast = [3]int{60, 60, 60}
	r := RampFor(c)
	b := ICC("Tarkov night", r)
	be := binary.BigEndian
	if int(be.Uint32(b)) != len(b) || string(b[36:40]) != "acsp" || string(b[12:16]) != "mntr" {
		t.Fatal("header")
	}
	n := int(be.Uint32(b[128:]))
	found := false
	for i := 0; i < n; i++ {
		e := b[132+12*i:]
		sig, off, size := string(e[:4]), int(be.Uint32(e[4:])), int(be.Uint32(e[8:]))
		if off%4 != 0 || off+size > len(b) {
			t.Fatalf("tag %s out of range", sig)
		}
		if sig == "vcgt" {
			found = true
			v := b[off:]
			if string(v[:4]) != "vcgt" || be.Uint16(v[12:]) != 3 || be.Uint16(v[14:]) != 256 || be.Uint16(v[16:]) != 2 {
				t.Fatal("vcgt header")
			}
			if got := be.Uint16(v[18+2*200:]); got != r[0][200] {
				t.Fatalf("vcgt red[200] = %d, want %d", got, r[0][200])
			}
			if got := be.Uint16(v[18+512+2*30:]); got != r[1][30] {
				t.Fatalf("vcgt green[30] = %d, want %d", got, r[1][30])
			}
		}
	}
	if !found {
		t.Fatal("no vcgt")
	}
	if ProfileFileName(`a/b:c`) != "Smile Booster - a_b_c.icm" {
		t.Error(ProfileFileName(`a/b:c`))
	}
}

func TestParseICC(t *testing.T) {
	c := config.NeutralColor()
	c.Gamma = [3]float64{1.2, 1.3, 1.4}
	r := RampFor(c)
	info, ok := ParseICC(ICC("Tarkov night", r))
	if !ok || !info.Display || info.Name != "Tarkov night" || !info.HasCurve {
		t.Fatalf("info = %+v", info)
	}
	if got := info.Curve(); got == nil || !Close(*got, r) {
		t.Fatal("curve differs")
	}
	if _, ok := ParseICC([]byte("not a profile")); ok {
		t.Error("garbage accepted")
	}
	// a v4-style name (mluc) and a formula curve
	be := binary.BigEndian
	mluc := []byte("mluc\x00\x00\x00\x00")
	mluc = be.AppendUint32(mluc, 1)
	mluc = be.AppendUint32(mluc, 12)
	mluc = append(mluc, []byte("enUS")...)
	name := []byte{0, 'T', 0, 'M', 0, '2', 0, '8'}
	mluc = be.AppendUint32(mluc, uint32(len(name)))
	mluc = be.AppendUint32(mluc, 28)
	mluc = append(mluc, name...)
	if got := iccText(mluc); got != "TM28" {
		t.Errorf("mluc = %q", got)
	}
	f := []byte("vcgt\x00\x00\x00\x00")
	f = be.AppendUint32(f, 1)
	for i := 0; i < 3; i++ {
		f = be.AppendUint32(f, 1<<16) // gamma 1
		f = be.AppendUint32(f, 0)     // min
		f = be.AppendUint32(f, 1<<16) // max
	}
	if fr := iccVcgt(f); fr == nil || !Close(*fr, Identity()) {
		t.Error("formula vcgt")
	}
	s := RampToSlice(r)
	back, ok := RampFromSlice(s)
	if !ok || *back != r {
		t.Error("ramp slice round trip")
	}
}
