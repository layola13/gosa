// Muse 53159 determination probe: parts slice/Vec push + walk-back.
// Usage: p_det4 <mode> <path>
//   read        read+view+NUL only
//   pair        needle+newline Index pair (-c shape)
//   pairwb      pair + walk-back byte loop to line start
//   pairparts   pairwb + parts append line slice, reset parts=[]string{} every 64
//   (pairparts0 parts[:0]: gosla slice on []string unsupported, 53159)
//   (pairwblast via strings.LastIndexByte: gosla unsupported selector, 53159)
//   appendonly  625k append line slice + reset new every 64 (no scan)
//   read64      625k x sum len(parts[i%64]) operand reads (concat shape)
//   byteat      625k x hay[p] byte read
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
	} else if mode == "pairpartsidx" {
		parts := []string{}
		for len(parts) < 64 {
			parts = append(parts, "")
		}
		np := 0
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
				parts[np] = text[start : end+1]
			} else {
				parts[np] = text[start:end] + "\n"
			}
			np = np + 1
			if np == 64 {
				sum = sum + len(parts[0])
				np = 0
			}
			pos = end + 1
		}
		sum = sum + np
	} else if mode == "appendonly" {
		parts := []string{}
		p := 0
		for p < 625000 {
			parts = append(parts, text[p*160:p*160+80])
			if len(parts) == 64 {
				sum = sum + len(parts[0])
				parts = []string{}
			}
			count = count + 1
			p = p + 1
		}
		sum = sum + len(parts)
	} else if mode == "read64" {
		parts := []string{}
		p := 0
		for p < 64 {
			parts = append(parts, text[p*160:p*160+80])
			p = p + 1
		}
		p = 0
		for p < 625000 {
			sum = sum + len(parts[p%64])
			count = count + 1
			p = p + 1
		}
	} else if mode == "byteat" {
		p := 0
		for p+80 <= len(text) {
			sum = sum + int(text[p])
			count = count + 1
			p = p + 160
		}
	}
	fmt.Fprintln(os.Stderr, mode, count, sum)
}
