package winsys

import "testing"

func TestBestAdapter(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		// NVIDIA listed first, the processor's graphics after it.
		{[]string{"NVIDIA GeForce RTX 4080", "AMD Radeon(TM) Graphics"}, "NVIDIA GeForce RTX 4080"},
		{[]string{"AMD Radeon(TM) Graphics", "NVIDIA GeForce RTX 4080"}, "NVIDIA GeForce RTX 4080"},
		{[]string{"AMD Radeon(TM) Graphics", "AMD Radeon RX 7800 XT"}, "AMD Radeon RX 7800 XT"},
		{[]string{"Intel(R) UHD Graphics 770", "Intel(R) Arc(TM) A770 Graphics"}, "Intel(R) Arc(TM) A770 Graphics"},
		{[]string{"Intel(R) UHD Graphics 770"}, "Intel(R) UHD Graphics 770"},
		{nil, ""},
	}
	for _, c := range cases {
		if got := BestAdapter(c.in); got != c.want {
			t.Errorf("BestAdapter(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
