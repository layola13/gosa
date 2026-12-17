// Muse 52726 determination probe: high-cell print concat decomposition.
// Usage: p_det <mode> <path>  (path = 100MB high corpus)
//   scan      read+view+NUL+needle/newline Index loop, count only
//   parts     + walk-back + append line slice to parts (no write)
//   print16   current shape: parts + concat16 WriteString batches
//   print1    parts + per-line WriteString
//   concatonly parts + concat16, discard (len to stderr), no write
//   chunk16   flush concat16 during scan every 16 matches (no parts Vec)
//   direct    WriteString(line slice) during scan, no parts
//   pairs     collect (start,end) int pairs, concat16 slices at end
//   chunk64/256 flush concat16 batches every 64/256 matches
//   print64   parts + 64-chain concat WriteString batches
package main

import (
	"fmt"
	"os"
	"strings"
)

func concat16(parts []string, mi int) string {
	return parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15]
}

func flushParts(parts []string) {
	mi := 0
	for mi+16 <= len(parts) {
		os.Stdout.WriteString(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < len(parts) {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
}

func flush64(parts []string) {
	mi := 0
	for mi+64 <= len(parts) {
		os.Stdout.WriteString(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15] + parts[mi+16] + parts[mi+17] + parts[mi+18] + parts[mi+19] + parts[mi+20] + parts[mi+21] + parts[mi+22] + parts[mi+23] + parts[mi+24] + parts[mi+25] + parts[mi+26] + parts[mi+27] + parts[mi+28] + parts[mi+29] + parts[mi+30] + parts[mi+31] + parts[mi+32] + parts[mi+33] + parts[mi+34] + parts[mi+35] + parts[mi+36] + parts[mi+37] + parts[mi+38] + parts[mi+39] + parts[mi+40] + parts[mi+41] + parts[mi+42] + parts[mi+43] + parts[mi+44] + parts[mi+45] + parts[mi+46] + parts[mi+47] + parts[mi+48] + parts[mi+49] + parts[mi+50] + parts[mi+51] + parts[mi+52] + parts[mi+53] + parts[mi+54] + parts[mi+55] + parts[mi+56] + parts[mi+57] + parts[mi+58] + parts[mi+59] + parts[mi+60] + parts[mi+61] + parts[mi+62] + parts[mi+63])
		mi = mi + 64
	}
	for mi < len(parts) {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
}

func main() {
	mode := os.Args[1]
	path := os.Args[2]
	// mode codes: 0 scan 1 parts 2 print16 3 print1 4 concatonly
	// 5 chunk16 6 chunk64 7 chunk256 8 direct 9 pairs 10 print64
	code := 0
	if mode == "parts" {
		code = 1
	} else if code == 2 {
		code = 2
	} else if code == 3 {
		code = 3
	} else if code == 4 {
		code = 4
	} else if code == 5 {
		code = 5
	} else if mode == "chunk64" {
		code = 6
	} else if code == 7 {
		code = 7
	} else if code == 8 {
		code = 8
	} else if code == 9 {
		code = 9
	} else if code == 10 {
		code = 10
	}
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
	parts := []string{}
	starts := []int{}
	ends := []int{}
	flushN := 0
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		nl := strings.Index(text[m:], "\n")
		end := len(text)
		if nl >= 0 {
			end = m + nl
		}
		if code != 0 {
			start := m
			for start > 0 {
				if text[start-1] == 10 {
					break
				}
				start = start - 1
			}
			line := text[start : end+1]
			if end >= len(text) {
				line = text[start:end] + "\n"
			}
			if code == 1 || code == 2 || code == 3 || code == 4 || code == 10 {
				parts = append(parts, line)
			} else if code == 9 {
				starts = append(starts, start)
				ends = append(ends, end)
			} else if code == 8 {
				os.Stdout.WriteString(line)
			} else if code == 5 {
				parts = append(parts, line)
				if len(parts) == 16 {
					os.Stdout.WriteString(concat16(parts, 0))
					parts = []string{}
					flushN = flushN + 1
				}
			} else if code == 6 || code == 7 {
				parts = append(parts, line)
				lim := 64
				if code == 7 {
					lim = 256
				}
				if len(parts) == lim {
					flushParts(parts)
					parts = []string{}
					flushN = flushN + 1
				}
			}
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	total := 0
	if code == 2 {
		flushParts(parts)
	} else if code == 4 {
		mi := 0
		for mi+16 <= len(parts) {
			total = total + len(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
			mi = mi + 16
		}
		for mi < len(parts) {
			total = total + len(parts[mi])
			mi = mi + 1
		}
	} else if code == 3 {
		mi := 0
		for mi < len(parts) {
			os.Stdout.WriteString(parts[mi])
			mi = mi + 1
		}
	} else if code == 9 {
		mi := 0
		for mi+16 <= len(starts) {
			os.Stdout.WriteString(text[starts[mi]:ends[mi]+1] + text[starts[mi+1]:ends[mi+1]+1] + text[starts[mi+2]:ends[mi+2]+1] + text[starts[mi+3]:ends[mi+3]+1] + text[starts[mi+4]:ends[mi+4]+1] + text[starts[mi+5]:ends[mi+5]+1] + text[starts[mi+6]:ends[mi+6]+1] + text[starts[mi+7]:ends[mi+7]+1] + text[starts[mi+8]:ends[mi+8]+1] + text[starts[mi+9]:ends[mi+9]+1] + text[starts[mi+10]:ends[mi+10]+1] + text[starts[mi+11]:ends[mi+11]+1] + text[starts[mi+12]:ends[mi+12]+1] + text[starts[mi+13]:ends[mi+13]+1] + text[starts[mi+14]:ends[mi+14]+1] + text[starts[mi+15]:ends[mi+15]+1])
			mi = mi + 16
		}
		for mi < len(starts) {
			os.Stdout.WriteString(text[starts[mi] : ends[mi]+1])
			mi = mi + 1
		}
	} else if code == 5 || code == 6 || code == 7 {
		mi := 0
		for mi < len(parts) {
			os.Stdout.WriteString(parts[mi])
			mi = mi + 1
		}
	} else if code == 10 {
		flush64(parts)
	}
	fmt.Fprintln(os.Stderr, count, len(parts), total, flushN)
}
