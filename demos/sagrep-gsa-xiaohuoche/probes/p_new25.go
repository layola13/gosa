package main

import (
	"os"
	"strconv"
)

func main() {
	text := "alpha\nbeta needle\ngamma\ndelta needle epsilon\nzeta"
	// triples [ln, start, end] incl unterminated tail slice
	se := []int{2, 6, 18, 4, 24, 45, 0, 0, 5, 9, 45, 49, 10, 0, 5, -5, 6, 11, 999999, 24, 29}
	prefix := "f.txt:"
	// literal 4-line prefix chain
	os.Stdout.WriteString(prefix + strconv.Itoa(se[0]) + ":" + text[se[1]:se[2]] + prefix + strconv.Itoa(se[3]) + ":" + text[se[4]:se[5]] + prefix + strconv.Itoa(se[6]) + ":" + text[se[7]:se[8]] + prefix + strconv.Itoa(se[9]) + ":" + text[se[10]:se[11]])
	// offset remainder chains
	si := 12
	os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]])
	si = 18
	os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]])
	// big literal chain built by loop-free unroll in probe gen:
	// 300 lines over a generated text
	big := ""
	for i := 0; i < 300; i++ {
		big = big + "line needle x\n"
	}
	se2 := []int{}
	for i := 0; i < 300; i++ {
		se2 = append(se2, i+1)
		se2 = append(se2, i*14)
		se2 = append(se2, i*14+14)
	}
	// flush in 256 + 44 via offset chains would need unroll;
	// use si walks of 128/64/... like main.go remainders
	si = 0
	for si+384 <= len(se2) {
		os.Stdout.WriteString(strconv.Itoa(se2[si]) + ":" + big[se2[si+1]:se2[si+2]] + strconv.Itoa(se2[si+3]) + ":" + big[se2[si+4]:se2[si+5]] + strconv.Itoa(se2[si+6]) + ":" + big[se2[si+7]:se2[si+8]] + strconv.Itoa(se2[si+9]) + ":" + big[se2[si+10]:se2[si+11]])
		si = si + 12
	}
	for si < len(se2) {
		os.Stdout.WriteString(strconv.Itoa(se2[si]) + ":" + big[se2[si+1]:se2[si+2]])
		si = si + 3
	}
}
