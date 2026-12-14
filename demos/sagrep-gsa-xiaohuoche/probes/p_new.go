package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 53794 probe: memchr index_of/fold edge cases + slice-chain
// WriteString fusion. Byte-equal vs go run oracle.
func main() {
	hays := []string{
		"", "a", "ab", "needle-xyz", "xneedle-xyz", "needle-xyzneedle-xyz",
		"NEEDLE-XYZ", "Needle-Xyz", "zzzzzzzzzz", "eeeeeeeeee",
		"abcabcabcab", "aaaaabaaaaab", "the the the", "xyz",
	}
	ndls := []string{
		"", "a", "z", "ab", "needle-xyz", "NEEDLE-XYZ", "eeee",
		"abcab", "aaaaab", "the", "xyz", "longer-than-hay-needle",
	}
	for _, h := range hays {
		for _, n := range ndls {
			fmt.Println(strings.Index(h, n))
			if strings.Contains(h, n) {
				fmt.Println(1)
			} else {
				fmt.Println(0)
			}
		}
	}
	// Fold shape: lowerView alias + conditional ToLower, Index only.
	for _, h := range hays {
		search := h
		search = strings.ToLower(search)
		fmt.Println(strings.Index(search, "needle-xyz"))
		fmt.Println(strings.Index(search, "abcab"))
	}
	// Slice-chain WriteString: same-base slices, implicit bounds,
	// empty slice, adjacent and overlapping ranges.
	text := "0123456789abcdefghijklmnopqrstuvwxyz"
	os.Stdout.WriteString(text[0:5] + text[5:10] + text[10:10] + text[20:26])
	os.Stdout.WriteString("\n")
	os.Stdout.WriteString(text[:3] + text[33:] + text[3:3])
	os.Stdout.WriteString("\n")
	se := []int{0, 5, 5, 10, 10, 15, 15, 20}
	os.Stdout.WriteString(text[se[0]:se[1]] + text[se[2]:se[3]] + text[se[4]:se[5]] + text[se[6]:se[7]])
	os.Stdout.WriteString("\n")
	// Mixed chain keeps generic path.
	prefix := "P:"
	os.Stdout.WriteString(prefix + text[0:5] + text[5:10] + "\n")
	fmt.Fprintln(os.Stderr, "probe-done")
}
