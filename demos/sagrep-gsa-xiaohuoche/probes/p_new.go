package main

// p_new 55148: parts hybrid retained-slot shapes. Mirrors the
// scanSource parts logic (append until first 64 flush, then
// counter index-store) over synthetic hit counts around the
// 64 boundary, multi/-n/final-line part shapes, byte-compared
// against go run oracle.
import (
	"fmt"
	"os"
)

func itoa(n int) string {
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

func run(hits int, shape int) {
	parts := []string{}
	pn := 0
	pfull := 0
	prefix := "f.txt:"
	i := 0
	for i < hits {
		line := "needle-xyz line" + itoa(i)
		if shape == 0 {
			if pfull == 1 {
				parts[pn] = prefix + line + "\n"
			} else {
				parts = append(parts, prefix+line+"\n")
			}
			pn = pn + 1
		} else if shape == 1 {
			if pfull == 1 {
				parts[pn] = itoa(i+1) + ":" + line + "\n"
			} else {
				parts = append(parts, itoa(i+1)+":"+line+"\n")
			}
			pn = pn + 1
		} else {
			if pfull == 1 {
				parts[pn] = prefix + itoa(i+1) + ":" + line + "\n"
			} else {
				parts = append(parts, prefix+itoa(i+1)+":"+line+"\n")
			}
			pn = pn + 1
		}
		if pn == 64 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
			pn = 0
			pfull = 1
		}
		i = i + 1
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
	fmt.Fprintln(os.Stderr, "hits", hits, "shape", shape, "pn", pn, "pfull", pfull, "len", len(parts))
}

func main() {
	counts := []int{0, 1, 63, 64, 65, 127, 128, 129, 200, 1000}
	ci := 0
	for ci < len(counts) {
		shape := 0
		for shape < 3 {
			run(counts[ci], shape)
			shape = shape + 1
		}
		ci = ci + 1
	}
}
