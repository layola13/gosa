package main

import (
	"fmt"
	"os"
	"strings"
)

// Scan-cell decomposition probe. Usage: p_scan MODE FILE
// Corpus shape: 80B lines, hit line starts with needle-xyz.
// Modes (single pass over file unless noted):
//  a: -c shape: Index(needle)+Index("\n") per match, jump past line
//  b: Index(needle) only, pos=m+len(needle)
//  c: b + walk-back to line start
//  d: a + appends starts/ends
//  e: Index("\n") loop over whole file
//  f: byte-walk newline count over string
//  g: []byte index newline count (slice expr on []byte unsupported)
//  h: hand Horspool over string indexing
//  i: hand Horspool over []byte indexing
//  j: single Index absent needle (whole file, once)
//  k: WriteString same 80B slice x625000 (print cost)
//  l: appends only 625000x2 ints
//  m: a + walk-back (print shape without appends/print)
//  n: Index(needle) loop, pos=m+1 (overlap-safe naive step)
func main() {
	mode := os.Args[1]
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		os.Exit(2)
	}
	hay := string(data)
	needle := "needle-xyz"
	total := 0
	count := 0
	if mode == "a" || mode == "d" || mode == "m" {
		starts := []int{}
		ends := []int{}
		pos := 0
		for {
			rel := strings.Index(hay[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			nl := strings.Index(hay[m:], "\n")
			end := len(hay)
			if nl >= 0 {
				end = m + nl
			}
			if mode == "m" {
				start := m
				for start > 0 {
					if hay[start-1] == 10 {
						break
					}
					start = start - 1
				}
				total = total + start
			}
			if mode == "d" {
				starts = append(starts, m)
				ends = append(ends, end)
			}
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		total = total + len(starts) + len(ends)
	} else if mode == "b" || mode == "c" || mode == "n" {
		pos := 0
		for {
			rel := strings.Index(hay[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			if mode == "c" {
				start := m
				for start > 0 {
					if hay[start-1] == 10 {
						break
					}
					start = start - 1
				}
				total = total + start
			}
			if mode == "n" {
				pos = m + 1
			} else {
				pos = m + len(needle)
			}
		}
	} else if mode == "e" {
		pos := 0
		for {
			rel := strings.Index(hay[pos:], "\n")
			if rel < 0 {
				break
			}
			count = count + 1
			pos = pos + rel + 1
		}
	} else if mode == "f" {
		i := 0
		for i < len(hay) {
			if hay[i] == 10 {
				count = count + 1
			}
			i = i + 1
		}
	} else if mode == "g" {
		i := 0
		for i < len(data) {
			if data[i] == 10 {
				count = count + 1
			}
			i = i + 1
		}
	} else if mode == "h" || mode == "i" {
		skip := [256]int{}
		si := 0
		for si < 256 {
			skip[si] = len(needle)
			si = si + 1
		}
		j := 0
		for j+1 < len(needle) {
			skip[needle[j]] = len(needle) - 1 - j
			j = j + 1
		}
		pos := 0
		for pos+len(needle) <= len(hay) {
			k := len(needle)
			ok := true
			for k > 0 {
				k = k - 1
				hb := hay[pos+k]
				if mode == "i" {
					hb = data[pos+k]
				}
				if hb != needle[k] {
					ok = false
					break
				}
			}
			if ok {
				count = count + 1
				pos = pos + len(needle)
			} else {
				lb := hay[pos+len(needle)-1]
				if mode == "i" {
					lb = data[pos+len(needle)-1]
				}
				pos = pos + skip[lb]
			}
		}
	} else if mode == "j" {
		total = strings.Index(hay, "zzzz-absent-needle")
	} else if mode == "k" {
		i := 0
		for i < 625000 {
			os.Stdout.WriteString(hay[:80])
			i = i + 1
		}
		count = i
	} else if mode == "l" {
		starts := []int{}
		ends := []int{}
		i := 0
		for i < 625000 {
			starts = append(starts, i)
			ends = append(ends, i+80)
			i = i + 1
		}
		total = len(starts) + len(ends)
	}
	fmt.Printf("%s %d %d\n", mode, count, total)
}
