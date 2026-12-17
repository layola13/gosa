// det24 pricing probe (Muse 57358): low double traversal.
// Modes over one file: nul (whole-file NUL Index, current
// binary precheck), scan (needle Index loop, count only),
// scanse (scan + se pair appends, no flush), chunkK
// (interleaved: per K MiB chunk, NUL Index on the chunk
// slice then needle scan inside the chunk), chunkKrev
// (needle scan first, then NUL chunk check).
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	mode := os.Args[1]
	needle := os.Args[2]
	data, err := os.ReadFile(os.Args[3])
	if err != nil {
		os.Exit(2)
	}
	text := string(data)
	nul := string([]byte{0})
	if mode == "nul" {
		fmt.Println(strings.Index(text, nul))
		return
	}
	if mode == "scan" || mode == "scanse" {
		count := 0
		se := []int{}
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
			if mode == "scanse" {
				start := strings.LastIndexByte(text[:m], 10) + 1
				se = append(se, start)
				se = append(se, end)
			}
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		fmt.Println(count*10000000 + len(se))
		return
	}
	// chunkK / chunkKrev, K in MiB
	rev := false
	ks := mode[5:]
	if len(ks) > 3 && ks[len(ks)-3:] == "rev" {
		rev = true
		ks = ks[:len(ks)-3]
	}
	k, _ := strconv.Atoi(ks)
	chunk := k * 1024 * 1024
	count := 0
	bin := 0
	pos := 0
	checked := 0
	for checked < len(text) {
		end := checked + chunk
		if end > len(text) {
			end = len(text)
		}
		if !rev {
			if strings.Index(text[checked:end], nul) >= 0 {
				bin = 1
			}
		}
		for pos < end {
			rel := strings.Index(text[pos:], needle)
			if rel < 0 {
				pos = len(text)
				break
			}
			m := pos + rel
			if m >= end {
				break
			}
			count = count + 1
			nl := strings.Index(text[m:], "\n")
			if nl < 0 {
				pos = len(text)
				break
			}
			pos = m + nl + 1
		}
		if rev {
			if strings.Index(text[checked:end], nul) >= 0 {
				bin = 1
			}
		}
		checked = end
	}
	fmt.Println(count*2 + bin)
}
