package winsys

import "strings"

// adapterRank orders graphics cards so a gaming card wins over the graphics
// built into the processor (an AMD processor lists "AMD Radeon(TM) Graphics"
// next to the NVIDIA card).
func adapterRank(name string) int {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "nvidia"):
		return 4
	case strings.Contains(low, "radeon") && (strings.Contains(low, " rx ") || strings.Contains(low, " rx") ||
		strings.Contains(low, " pro ") || strings.Contains(low, " vii")):
		return 3
	case strings.Contains(low, "intel") && strings.Contains(low, "arc"):
		return 3
	case strings.Contains(low, "radeon"):
		return 2
	default:
		return 1
	}
}

// BestAdapter picks the main graphics card from the list (the first one
// wins a tie).
func BestAdapter(names []string) string {
	best, rank := "", 0
	for _, n := range names {
		if r := adapterRank(n); r > rank {
			best, rank = n, r
		}
	}
	return best
}
