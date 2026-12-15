package main

import (
	"fmt"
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

// emit mirrors scanSource 55488 piece shapes over a synthetic
// text of `hits` needle lines (plus a miss line between), with
// optional unterminated final line. shape: 0 multi, 1 -n, 2 -n-multi.
func emit(hits int, shape int, unterminated bool) {
	text := ""
	i := 0
	for i < hits {
		text = text + "needle-xyz line\n"
		text = text + "miss\n"
		i = i + 1
	}
	if unterminated && hits > 0 {
		text = text[:len(text)-6] + "needle-xyz tail"
	}
	prefix := "f.txt:"
	parts := []string{}
	pn := 0
	pfull := 0
	plimit := 64
	if shape == 1 {
		plimit = 48
	}
	colon := ":"
	pos := 0
	ln := 1
	lnPos := 0
	for {
		rel := strings.Index(text[pos:], "needle-xyz")
		if rel < 0 {
			break
		}
		m := pos + rel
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
		tail := text[start:end] + "\n"
		if end < len(text) {
			tail = text[start : end+1]
		}
		if shape == 0 {
			if pfull == 1 {
				parts[pn] = prefix[0:len(prefix)]
			} else {
				parts = append(parts, prefix[0:len(prefix)])
			}
			pn = pn + 1
			if pfull == 1 {
				parts[pn] = tail
			} else {
				parts = append(parts, tail)
			}
			pn = pn + 1
		} else if shape == 1 {
			if pfull == 1 {
				parts[pn] = itoa(ln)
			} else {
				parts = append(parts, itoa(ln))
			}
			pn = pn + 1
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
		} else {
			if pfull == 1 {
				parts[pn] = prefix[0:len(prefix)]
			} else {
				parts = append(parts, prefix[0:len(prefix)])
			}
			pn = pn + 1
			if pfull == 1 {
				parts[pn] = itoa(ln)
			} else {
				parts = append(parts, itoa(ln))
			}
			pn = pn + 1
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
		}
		if pn == plimit {
			mi := 0
			for mi+16 <= pn {
				os.Stdout.WriteString(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
				mi = mi + 16
			}
			for mi < pn {
				os.Stdout.WriteString(parts[mi])
				mi = mi + 1
			}
			pn = 0
			pfull = 1
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	mi := 0
	for mi+16 <= pn {
		os.Stdout.WriteString(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
}

func main() {
	counts := []int{0, 1, 2, 15, 16, 17, 31, 32, 33, 47, 48, 49, 63, 64, 65, 100, 200}
	ci := 0
	for ci < len(counts) {
		shape := 0
		for shape < 3 {
			fmt.Println("=== " + itoa(counts[ci]) + " " + itoa(shape) + " 0")
			emit(counts[ci], shape, false)
			fmt.Println("=== " + itoa(counts[ci]) + " " + itoa(shape) + " 1")
			emit(counts[ci], shape, true)
			shape = shape + 1
		}
		ci = ci + 1
	}
}
