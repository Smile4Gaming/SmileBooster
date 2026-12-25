package studio

import "testing"

func TestSaveName(t *testing.T) {
	for _, c := range []struct {
		m    ExportMedia
		want string
	}{
		{ExportMedia{}, "cod - YouTube"},
		{ExportMedia{Name: "كيل"}, "cod - كيل"},
		{ExportMedia{Title: " أقوى/ كيل: "}, "أقوى كيل"},
		{ExportMedia{Title: "Best", Several: true}, "Best - YouTube"},
		{ExportMedia{Title: `..\..\x`}, `x`},
		{ExportMedia{Title: "con"}, "_con"},
	} {
		if got := saveName("cod", c.m, "YouTube"); got != c.want {
			t.Errorf("%+v: %q", c.m, got)
		}
	}
}
