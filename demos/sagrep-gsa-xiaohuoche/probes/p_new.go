package main

import (
	"fmt"
	"strings"
)

func idx(hay, ndl string, from int, fold bool) int {
	if from > len(hay) {
		return -1
	}
	h, n := hay, ndl
	if fold {
		h, n = strings.ToLower(hay), strings.ToLower(ndl)
	}
	r := strings.Index(h[from:], n)
	return r
}
func last(hay, ndl string, from int) int {
	if from > len(hay) {
		from = len(hay)
	}
	return strings.LastIndex(hay[:from], ndl)
}
func main() {
	hay := "xx needle-xyz yy 0123456789 zz needle-xyz ww 0123456789"
	hay2 := "QQaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaabcdefRRbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbcdefgSSccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccdefghTTdddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddefghiUU"
	fmt.Println(idx(hay, "needle-xyz", 0, false))
	fmt.Println(idx(hay, "0123456789", 0, false))
	fmt.Println(idx(hay, "needle-xyz", 4, false))
	fmt.Println(idx(hay, "0123456789", 14, false))
	fmt.Println(idx(hay, "zz", 0, false))
	fmt.Println(idx(hay, "needle-xyz", 0, false))
	fmt.Println(idx(hay, "0123456789", 0, false))
	fmt.Println(idx(hay2, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaabcdef", 0, false))
	fmt.Println(idx(hay2, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbcdefg", 0, false))
	fmt.Println(idx(hay2, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaabcdef", 0, false))
	fmt.Println(idx(hay2, "ccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccdefgh", 0, false))
	fmt.Println(idx(hay2, "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddefghi", 0, false))
	fmt.Println(idx(hay2, "ccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccdefgh", 0, false))
	fmt.Println(idx(hay, "NEEDLE-XYZ", 0, true))
	fmt.Println(idx(hay, "0123456789", 0, true))
	fmt.Println(idx(hay, "NEEDLE-XYZ", 0, true))
	fmt.Println(last(hay, "needle-xyz", 1000))
	fmt.Println(last(hay, "0123456789", 1000))
	fmt.Println(last(hay, "needle-xyz", 1000))
	fmt.Println(idx(hay, "", 0, false))
	fmt.Println(idx(hay, "needle-xyz", 1000, false))
	fmt.Println(idx(hay, "z", 0, false))
	fmt.Println(idx(hay, "absent-qq", 0, false))
}
