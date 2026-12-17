package main

import (
	"os"
	"strings"
)

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := "0123456789"
	b := []byte{}
	for n > 0 {
		d := n - (n/10)*10
		b = append(b, digits[d])
		n = n / 10
	}
	i := 0
	j := len(b) - 1
	for i < j {
		t := b[i]
		b[i] = b[j]
		b[j] = t
		i = i + 1
		j = j - 1
	}
	return string(b)
}

// scan skeleton shared shape: returns via mode
// mode 0 count, 1 se triples collect, 2 triples+itoa discard,
// 3 parts+itoa write (current), 4 concat write,
// 5 parts no-itoa write (colon+tail), 6 se pairs collect
func run(text string, needle string, mode int) int {
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	colon := ":"
	se := []int{}
	acc := 0
	ln := 1
	lnPos := 0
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
		start := strings.LastIndexByte(text[:m], 10) + 1
		for lnPos < start {
			r2 := strings.Index(text[lnPos:], "\n")
			if r2 < 0 {
				lnPos = start
			} else if lnPos+r2 < start {
				ln = ln + 1
				lnPos = lnPos + r2 + 1
			} else {
				lnPos = start
			}
		}
		tailEnd := end
		if end < len(text) {
			tailEnd = end + 1
		}
		if mode == 1 {
			se = append(se, ln)
			se = append(se, start)
			se = append(se, tailEnd)
			if len(se) == 1536 {
				acc = acc + se[0] + se[1535]
				se = se[:0]
			}
		} else if mode == 2 {
			s := itoa(ln)
			acc = acc + len(s) + start + tailEnd
		} else if mode == 6 {
			se = append(se, start)
			se = append(se, tailEnd)
			if len(se) == 1024 {
				acc = acc + se[0] + se[1023]
				se = se[:0]
			}
		} else if mode == 3 || mode == 5 {
			tail := text[start:tailEnd]
			if mode == 3 {
				if pfull == 1 {
					parts[pn] = itoa(ln)
				} else {
					parts = append(parts, itoa(ln))
				}
				pn = pn + 1
			}
			if pfull == 1 {
				parts[pn] = colon[0:1]
			} else {
				parts = append(parts, colon[0:1])
			}
			pn = pn + 1
			if pfull == 1 {
				parts[pn] = tail
			} else {
				parts = append(parts, tail)
			}
			pn = pn + 1
			if pn == 48 {
				os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47])
				pn = 0
				pfull = 1
			}
		} else if mode == 4 {
			os.Stdout.WriteString(itoa(ln) + ":" + text[start:tailEnd])
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	if mode == 3 || mode == 5 {
		mi := 0
		for mi < pn {
			os.Stdout.WriteString(parts[mi])
			mi = mi + 1
		}
	}
	if acc == 123456789 {
		os.Stdout.WriteString("x")
	}
	return count
}

func main() {
	mode := 0
	if os.Args[1] == "se" {
		mode = 1
	} else if os.Args[1] == "seitoa" {
		mode = 2
	} else if os.Args[1] == "parts" {
		mode = 3
	} else if os.Args[1] == "concat" {
		mode = 4
	} else if os.Args[1] == "partsno" {
		mode = 5
	} else if os.Args[1] == "pairs" {
		mode = 6
	}
	data, err := os.ReadFile(os.Args[3])
	if err != nil {
		os.Exit(2)
	}
	c := run(string(data), os.Args[2], mode)
	if c < 0 {
		os.Exit(3)
	}
}
