package projlist

import "strings"

// NetHost is the computer a file on the network is on (\\\\host\\share\\...), or
// "" for a file on this PC.
func NetHost(path string) string {
	s := strings.ReplaceAll(path, "/", `\`)
	if !strings.HasPrefix(s, `\\`) {
		return ""
	}
	s = strings.TrimLeft(s, `\`)
	if strings.HasPrefix(s, `?\`) {
		if s = s[2:]; len(s) < 4 || !strings.EqualFold(s[:4], `UNC\`) {
			return "" // a long local path
		}
		s = s[4:]
	}
	host, _, _ := strings.Cut(s, `\`)
	return strings.ToLower(host)
}
