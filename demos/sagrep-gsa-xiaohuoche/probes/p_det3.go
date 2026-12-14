// Muse 52999 determination probe: post-skip-cache scan pair residual.
// Usage: p_det3 <mode> <path>  (path = 100MB high corpus, 625k hits)
// Each mode has its own loop (no in-loop mode checks).
//   read      read+view+NUL only
//   pair      needle Index + newline Index, pos=end+1 (-c shape)
//   needle    needle Index only, pos=m+len(needle)
//   nl        newline Index only over all lines
//   hit0      Index on 80B slice starting at hit (needle call fixed cost)
//   pairwb    pair + walk-back to line start
//   pairparts pairwb + parts append line slice, clear every 64 (no write)
//   nlbyte    needle Index + newline via byte walk
//   idx1      625k x Index(80B hit slice, "\n") (newline call, hit at 79)
//   idx1hit0  625k x Index(80B hit slice, "n") (len-1 call, hit at 0)
//   slice80   625k x len(text[p:p+80]) slice construction only
//   byteat    625k x hay[p] byte read
//   loop625k  625k x empty loop iteration (sum += p)
//   foldpair  -i shape: hay=ToLower(text) fused, needle+newline Index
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
	} else if mode == "pair" {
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
	} else if mode == "pairwb" {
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
			end := m + nl
			start := m
			for start > 0 {
				if text[start-1] == 10 {
					break
				}
				start = start - 1
			}
			sum = sum + end - start
			pos = end + 1
		}
	} else if mode == "pairparts" {
		parts := []string{}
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
			end := m + nl
			start := m
			for start > 0 {
				if text[start-1] == 10 {
					break
				}
				start = start - 1
			}
			if end < len(text) {
				parts = append(parts, text[start:end+1])
			} else {
				parts = append(parts, text[start:end]+"\n")
			}
			if len(parts) == 64 {
				sum = sum + len(parts[0])
				parts = []string{}
			}
			pos = end + 1
		}
		sum = sum + len(parts)
	} else if mode == "nlbyte" {
		pos := 0
		for {
			rel := strings.Index(text[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			j := m
			for j < len(text) {
				if text[j] == 10 {
					break
				}
				j = j + 1
			}
			if j >= len(text) {
				break
			}
			pos = j + 1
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
	} else if mode == "hit0" {
		p := 0
		for p+80 <= len(text) {
			sum = sum + strings.Index(text[p:p+80], needle)
			count = count + 1
			p = p + 160
		}
	} else if mode == "idx1" {
		p := 0
		for p+80 <= len(text) {
			sum = sum + strings.Index(text[p:p+80], "\n")
			count = count + 1
			p = p + 160
		}
	} else if mode == "idx1hit0" {
		p := 0
		for p+80 <= len(text) {
			sum = sum + strings.Index(text[p:p+80], "n")
			count = count + 1
			p = p + 160
		}
	} else if mode == "slice80" {
		p := 0
		for p+80 <= len(text) {
			sum = sum + len(text[p:p+80])
			count = count + 1
			p = p + 160
		}
	} else if mode == "byteat" {
		p := 0
		for p+80 <= len(text) {
			sum = sum + int(text[p])
			count = count + 1
			p = p + 160
		}
	} else if mode == "loop625k" {
		p := 0
		for p < 625000 {
			sum = sum + p
			count = count + 1
			p = p + 1
		}
	} else if mode == "idxempty" {
		p := 0
		for p+80 <= len(text) {
			sum = sum + strings.Index(text[p:], "")
			count = count + 1
			p = p + 160
		}
	} else if mode == "idxlong" {
		p := 0
		for p+80 <= len(text) {
			sum = sum + strings.Index(text[p:p+8], needle)
			count = count + 1
			p = p + 160
		}
	} else if mode == "lenloop" {
		p := 0
		for p < 625000 {
			sum = sum + len(text)
			count = count + 1
			p = p + 1
		}
	} else if mode == "equaloop" {
		p := 0
		for p < 625000 {
			if mode == "pair" {
				sum = sum + 1
			}
			count = count + 1
			p = p + 1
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
