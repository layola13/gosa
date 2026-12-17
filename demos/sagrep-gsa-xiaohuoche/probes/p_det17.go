package main

import (
	"fmt"
	"os"
	"strings"
)

func itoaCur(n int) string {
	if n == 0 {
		return "0"
	}
	digits := "0123456789"
	s := digits[:0]
	for n > 0 {
		d := n - (n/10)*10
		s = digits[d:d+1] + s
		n = n / 10
	}
	return s
}

func itoaByte(n int) string {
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

func itoaHelper(n int) string {
	if n == 0 {
		return "0"
	}
	digits := "0123456789"
	rev := []byte{}
	for n > 0 {
		d := n - (n/10)*10
		rev = append(rev, digits[d])
		n = n / 10
	}
	out := []byte{}
	i := len(rev)
	for i > 0 {
		i = i - 1
		out = append(out, rev[i])
	}
	return string(out)
}

func itoaPair(n int) string {
	if n == 0 {
		return "0"
	}
	pairs := "00010203040506070809101112131415161718192021222324252627282930313233343536373839404142434445464748495051525354555657585960616263646566676869707172737475767778798081828384858687888990919293949596979899"
	digits := "0123456789"
	s := pairs[:0]
	for n >= 100 {
		d := n - (n/100)*100
		s = pairs[d*2:d*2+2] + s
		n = n / 100
	}
	if n >= 10 {
		s = pairs[n*2:n*2+2] + s
	} else {
		s = digits[n:n+1] + s
	}
	return s
}

func main() {
	mode := os.Args[1]
	code := 0
	if mode == "parts3" {
		code = 1
	} else if mode == "ncur4" {
		code = 2
	} else if mode == "ncur5" {
		code = 3
	} else if mode == "nln" {
		code = 4
	} else if mode == "nitoa4" {
		code = 5
	} else if mode == "nbyte" {
		code = 6
	} else if mode == "npair" {
		code = 7
	} else if mode == "nhelper" {
		code = 8
	} else if mode == "ntable" {
		code = 9
	} else if mode == "itoaonly" {
		code = 10
	}
	tab := []string{}
	padTab := []string{}
	if code == 9 {
		i := 0
		for i < 10000 {
			s := itoaCur(i)
			tab = append(tab, s)
			for len(s) < 4 {
				s = "0" + s
			}
			padTab = append(padTab, s)
			i = i + 1
		}
	}
	data, _ := os.ReadFile(os.Args[2])
	text := string(data)
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	sum := 0
	parts := []string{}
	pn := 0
	pfull := 0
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
		if code == 2 || code == 3 || code == 4 || code == 6 || code == 7 || code == 8 || code == 9 || code == 10 {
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
		}
		part := ""
		if code == 1 || code == 4 {
			part = prefix + text[start:end] + "\n"
		} else if code == 2 {
			part = itoaCur(ln) + ":" + text[start:end] + "\n"
		} else if code == 3 {
			part = prefix + itoaCur(ln) + ":" + text[start:end] + "\n"
		} else if code == 5 {
			part = itoaCur(count*2-1) + ":" + text[start:end] + "\n"
		} else if code == 6 {
			part = itoaByte(ln) + ":" + text[start:end] + "\n"
		} else if code == 7 {
			part = itoaPair(ln) + ":" + text[start:end] + "\n"
		} else if code == 8 {
			part = itoaHelper(ln) + ":" + text[start:end] + "\n"
		} else if code == 9 {
			num := ""
			if ln < 10000 {
				num = tab[ln]
			} else {
				num = tab[ln/10000] + padTab[ln-(ln/10000)*10000]
			}
			part = num + ":" + text[start:end] + "\n"
		} else if code == 10 {
			sum = sum + len(itoaCur(ln))
			part = prefix + text[start:end] + "\n"
		}
		if code != 0 {
			if pfull == 1 {
				parts[pn] = part
			} else {
				parts = append(parts, part)
			}
			pn = pn + 1
			if pn == 64 {
				os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
				pn = 0
				pfull = 1
			}
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	mi := 0
	for mi+16 <= pn {
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	fmt.Fprintln(os.Stderr, count, sum)
}
