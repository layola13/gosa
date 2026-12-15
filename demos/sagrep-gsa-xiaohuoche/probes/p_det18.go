package main

import (
	"fmt"
	"os"
	"strings"
)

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


func runScan(text string) int {
	needle := "needle-xyz"
	count := 0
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
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	return count
}

func runParts3(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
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
		part := prefix + text[start:end] + "\n"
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
	return count
}

func runNcur(text string) int {
	needle := "needle-xyz"
	count := 0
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
		part := itoaByte(ln) + ":" + text[start:end] + "\n"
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
	return count
}

func runNmcur(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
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
		part := prefix + itoaByte(ln) + ":" + text[start:end] + "\n"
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
	return count
}

func runMix3m(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	nls := "\n"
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
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end]
		} else {
			parts = append(parts, text[start:end])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = nls[0:1]
		} else {
			parts = append(parts, nls[0:1])
		}
		pn = pn + 1
		if pn == 48 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix3m32(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	nls := "\n"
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
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end]
		} else {
			parts = append(parts, text[start:end])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = nls[0:1]
		} else {
			parts = append(parts, nls[0:1])
		}
		pn = pn + 1
		if pn == 96 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63] + parts[64] + parts[65] + parts[66] + parts[67] + parts[68] + parts[69] + parts[70] + parts[71] + parts[72] + parts[73] + parts[74] + parts[75] + parts[76] + parts[77] + parts[78] + parts[79] + parts[80] + parts[81] + parts[82] + parts[83] + parts[84] + parts[85] + parts[86] + parts[87] + parts[88] + parts[89] + parts[90] + parts[91] + parts[92] + parts[93] + parts[94] + parts[95])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix4n(text string) int {
	needle := "needle-xyz"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	colon := ":"
	nls := "\n"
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
		if pfull == 1 {
			parts[pn] = itoaByte(ln)
		} else {
			parts = append(parts, itoaByte(ln))
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = colon[0:1]
		} else {
			parts = append(parts, colon[0:1])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end]
		} else {
			parts = append(parts, text[start:end])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = nls[0:1]
		} else {
			parts = append(parts, nls[0:1])
		}
		pn = pn + 1
		if pn == 64 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix3n(text string) int {
	needle := "needle-xyz"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	nls := "\n"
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
		if pfull == 1 {
			parts[pn] = itoaByte(ln) + ":"
		} else {
			parts = append(parts, itoaByte(ln) + ":")
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end]
		} else {
			parts = append(parts, text[start:end])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = nls[0:1]
		} else {
			parts = append(parts, nls[0:1])
		}
		pn = pn + 1
		if pn == 48 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix4n32(text string) int {
	needle := "needle-xyz"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	colon := ":"
	nls := "\n"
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
		if pfull == 1 {
			parts[pn] = itoaByte(ln)
		} else {
			parts = append(parts, itoaByte(ln))
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = colon[0:1]
		} else {
			parts = append(parts, colon[0:1])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end]
		} else {
			parts = append(parts, text[start:end])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = nls[0:1]
		} else {
			parts = append(parts, nls[0:1])
		}
		pn = pn + 1
		if pn == 128 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63] + parts[64] + parts[65] + parts[66] + parts[67] + parts[68] + parts[69] + parts[70] + parts[71] + parts[72] + parts[73] + parts[74] + parts[75] + parts[76] + parts[77] + parts[78] + parts[79] + parts[80] + parts[81] + parts[82] + parts[83] + parts[84] + parts[85] + parts[86] + parts[87] + parts[88] + parts[89] + parts[90] + parts[91] + parts[92] + parts[93] + parts[94] + parts[95] + parts[96] + parts[97] + parts[98] + parts[99] + parts[100] + parts[101] + parts[102] + parts[103] + parts[104] + parts[105] + parts[106] + parts[107] + parts[108] + parts[109] + parts[110] + parts[111] + parts[112] + parts[113] + parts[114] + parts[115] + parts[116] + parts[117] + parts[118] + parts[119] + parts[120] + parts[121] + parts[122] + parts[123] + parts[124] + parts[125] + parts[126] + parts[127])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix5nm(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	colon := ":"
	nls := "\n"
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
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = itoaByte(ln)
		} else {
			parts = append(parts, itoaByte(ln))
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = colon[0:1]
		} else {
			parts = append(parts, colon[0:1])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end]
		} else {
			parts = append(parts, text[start:end])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = nls[0:1]
		} else {
			parts = append(parts, nls[0:1])
		}
		pn = pn + 1
		if pn == 60 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix4nm(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	nls := "\n"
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
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = itoaByte(ln) + ":"
		} else {
			parts = append(parts, itoaByte(ln) + ":")
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end]
		} else {
			parts = append(parts, text[start:end])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = nls[0:1]
		} else {
			parts = append(parts, nls[0:1])
		}
		pn = pn + 1
		if pn == 64 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix2m(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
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
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end+1]
		} else {
			parts = append(parts, text[start:end+1])
		}
		pn = pn + 1
		if pn == 64 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix2m64(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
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
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end+1]
		} else {
			parts = append(parts, text[start:end+1])
		}
		pn = pn + 1
		if pn == 128 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63] + parts[64] + parts[65] + parts[66] + parts[67] + parts[68] + parts[69] + parts[70] + parts[71] + parts[72] + parts[73] + parts[74] + parts[75] + parts[76] + parts[77] + parts[78] + parts[79] + parts[80] + parts[81] + parts[82] + parts[83] + parts[84] + parts[85] + parts[86] + parts[87] + parts[88] + parts[89] + parts[90] + parts[91] + parts[92] + parts[93] + parts[94] + parts[95] + parts[96] + parts[97] + parts[98] + parts[99] + parts[100] + parts[101] + parts[102] + parts[103] + parts[104] + parts[105] + parts[106] + parts[107] + parts[108] + parts[109] + parts[110] + parts[111] + parts[112] + parts[113] + parts[114] + parts[115] + parts[116] + parts[117] + parts[118] + parts[119] + parts[120] + parts[121] + parts[122] + parts[123] + parts[124] + parts[125] + parts[126] + parts[127])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix3nv(text string) int {
	needle := "needle-xyz"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	colon := ":"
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
		if pfull == 1 {
			parts[pn] = itoaByte(ln)
		} else {
			parts = append(parts, itoaByte(ln))
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = colon[0:1]
		} else {
			parts = append(parts, colon[0:1])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end+1]
		} else {
			parts = append(parts, text[start:end+1])
		}
		pn = pn + 1
		if pn == 48 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runMix4nmv(text string) int {
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	colon := ":"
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
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = itoaByte(ln)
		} else {
			parts = append(parts, itoaByte(ln))
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = colon[0:1]
		} else {
			parts = append(parts, colon[0:1])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = text[start:end+1]
		} else {
			parts = append(parts, text[start:end+1])
		}
		pn = pn + 1
		if pn == 64 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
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
		os.Stdout.WriteString(parts[mi+0] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func runTrip(text string) int {
	needle := "needle-xyz"
	count := 0
	se := []int{}
	sum := 0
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
		se = append(se, start)
		se = append(se, end)
		se = append(se, ln)
		if len(se) == 192 {
			sum = sum + se[2] + se[191]
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	fmt.Fprintln(os.Stderr, sum)
	return count
}

func runPairm(text string) int {
	needle := "needle-xyz"
	count := 0
	se := []int{}
	sum := 0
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
		se = append(se, start)
		se = append(se, end)
		if len(se) == 128 {
			sum = sum + se[0] + se[127]
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	fmt.Fprintln(os.Stderr, sum)
	return count
}

func main() {
	mode := os.Args[1]
	data, _ := os.ReadFile(os.Args[2])
	text := string(data)
	count := 0
	if mode == "scan" {
		count = runScan(text)
	} else if mode == "parts3" {
		count = runParts3(text)
	} else if mode == "ncur" {
		count = runNcur(text)
	} else if mode == "nmcur" {
		count = runNmcur(text)
	} else if mode == "mix3m" {
		count = runMix3m(text)
	} else if mode == "mix3m32" {
		count = runMix3m32(text)
	} else if mode == "mix4n" {
		count = runMix4n(text)
	} else if mode == "mix3n" {
		count = runMix3n(text)
	} else if mode == "mix4n32" {
		count = runMix4n32(text)
	} else if mode == "mix5nm" {
		count = runMix5nm(text)
	} else if mode == "mix4nm" {
		count = runMix4nm(text)
	} else if mode == "mix2m" {
		count = runMix2m(text)
	} else if mode == "mix2m64" {
		count = runMix2m64(text)
	} else if mode == "mix3nv" {
		count = runMix3nv(text)
	} else if mode == "mix4nmv" {
		count = runMix4nmv(text)
	} else if mode == "trip" {
		count = runTrip(text)
	} else if mode == "pairm" {
		count = runPairm(text)
	}
	fmt.Fprintln(os.Stderr, count)
}
