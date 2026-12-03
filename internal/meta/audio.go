package meta

import "fmt"

// FmtMs formats a track length in milliseconds as "m:ss".
func FmtMs(ms int) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
