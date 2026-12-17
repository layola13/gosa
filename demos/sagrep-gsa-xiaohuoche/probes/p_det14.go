package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 54671 determination: newline fusion + int-pair append pricing.
// Modes on high corpus (625k hits, needle at line start):
// empty/read: floor. scanplain: needle Index loop only.
// nl: + strings.Index("\n") line-end, pos=end+1.
// bounds: + strings.LastIndexByte line-start.
// pair: + append(start); append(end+1), reset at 128 (current shape).
// packed: single append of start<<32|(end+1).
// idxstore: make([]int,128) index stores, reset index at flush.
// clear: append pair, se=se[:0] retained-cap reset at flush
// (make with cap is refused by gosla: "make with 3 args").
// bounds/pair/packed/idxstore/clear print count and sum(start+end+1).
func main() {
	mode := os.Args[1]
	path := os.Args[2]
	if mode == "empty" {
		fmt.Println(0)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read err")
		os.Exit(2)
	}
	text := string(data)
	if mode == "read" {
		fmt.Println(len(text))
		return
	}
	// int mode code: per-hit string compares would pollute pricing
	code := 0
	if mode == "scanplain" {
		code = 1
	} else if mode == "nl" {
		code = 2
	} else if mode == "bounds" {
		code = 3
	} else if mode == "pair" {
		code = 4
	} else if mode == "packed" {
		code = 5
	} else if mode == "idxstore" {
		code = 6
	} else if mode == "clear" {
		code = 7
	}
	needle := "needle-xyz"
	count := 0
	sum := 0
	pos := 0
	se := []int{}
	if code == 6 {
		se = make([]int, 128)
	}
	si := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		if code == 1 {
			pos = m + len(needle)
			continue
		}
		nl := strings.Index(text[m:], "\n")
		end := len(text)
		if nl >= 0 {
			end = m + nl
		}
		if code == 2 {
			sum = sum + end
			if nl < 0 {
				break
			}
			pos = end + 1
			continue
		}
		start := strings.LastIndexByte(text[:m], 10) + 1
		if code == 3 {
			sum = sum + start + end + 1
		} else if code == 4 || code == 7 {
			se = append(se, start)
			se = append(se, end+1)
			if len(se) == 128 {
				for i1 := 0; i1 < 128; i1 = i1 + 1 {
					sum = sum + se[i1]
				}
				if code == 7 {
					se = se[:0]
				} else {
					se = []int{}
				}
			}
		} else if code == 5 {
			se = append(se, start*4294967296+end+1)
			if len(se) == 64 {
				for i2 := 0; i2 < 64; i2 = i2 + 1 {
					sum = sum + se[i2]/4294967296 + se[i2]%4294967296
				}
				se = []int{}
			}
		} else if code == 6 {
			se[si] = start
			se[si+1] = end + 1
			si = si + 2
			if si == 128 {
				for i3 := 0; i3 < 128; i3 = i3 + 1 {
					sum = sum + se[i3]
				}
				si = 0
			}
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	if code == 4 || code == 7 || code == 6 {
		n := len(se)
		if code == 6 {
			n = si
		}
		for i4 := 0; i4 < n; i4 = i4 + 1 {
			sum = sum + se[i4]
		}
	}
	if code == 5 {
		for i5 := 0; i5 < len(se); i5 = i5 + 1 {
			sum = sum + se[i5]/4294967296 + se[i5]%4294967296
		}
	}
	fmt.Println(count)
	fmt.Println(sum)
}
