// Muse 52861 determination probe: high-cell scan Index pair decomposition.
// Usage: p_det2 <mode> <path>  (path = 100MB high corpus, 625k hits)
//   read      read+view+NUL only
//   pair      needle Index + newline Index, pos=end+1 (scanSource -c shape)
//   needle    needle Index only, pos=m+len(needle)
//   nl        newline Index only over all lines
//   pairshort pair with 6-byte needle "needle" (same hit lines)
//   hit0      Index on 80B slice starting at hit (call+table+eql, no scan)
//   miss80    Index on 80B miss-line slice (call+table+80B scan, absent)
//   foldpair  -i shape: hay=ToLower(text), needle Index on hay,
//             newline Index on text
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	mode := os.Args[1]
	path := os.Args[2]
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read err")
		os.Exit(2)
	}
	text := string(data)
	nul := string([]byte{0})
	if strings.Index(text, nul) >= 0 {
		fmt.Fprintln(os.Stderr, "binary?!")
	}
	needle := "needle-xyz"
	count := 0
	sum := 0
	if mode == "read" {
		sum = len(text)
	} else if mode == "pair" || mode == "pairshort" {
		if mode == "pairshort" {
			needle = "needle"
		}
		pos := 0
		for {
			rel := strings.Index(text[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			nl := strings.Index(text[m:], "\n")
			if nl < 0 {
				break
			}
			pos = m + nl + 1
		}
	} else if mode == "needle" {
		pos := 0
		for {
			rel := strings.Index(text[pos:], needle)
			if rel < 0 {
				break
			}
			count = count + 1
			pos = pos + rel + len(needle)
		}
	} else if mode == "nl" {
		pos := 0
		for {
			rel := strings.Index(text[pos:], "\n")
			if rel < 0 {
				break
			}
			count = count + 1
			pos = pos + rel + 1
		}
	} else if mode == "hit0" || mode == "miss80" {
		off := 0
		if mode == "miss80" {
			off = 80
		}
		p := off
		for p+80 <= len(text) {
			sum = sum + strings.Index(text[p:p+80], needle)
			count = count + 1
			p = p + 160
		}
	} else if mode == "foldpair" {
		hay := strings.ToLower(text)
		pos := 0
		for {
			rel := strings.Index(hay[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			nl := strings.Index(text[m:], "\n")
			if nl < 0 {
				break
			}
			pos = m + nl + 1
		}
	}
	fmt.Fprintln(os.Stderr, mode, count, sum)
}
