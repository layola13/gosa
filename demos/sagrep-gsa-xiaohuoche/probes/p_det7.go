// Muse 53398 determination probe: skip-table cache per-call cost.
// Usage: p_det7 <mode> <path>   (stdout -> /dev/null in timing)
// Corpus high: 625k hit lines, needle at col 0, line 160B
// (hit line 80B + miss line 80B), needle "needle-xyz" (10B),
// miss line starts "0123456789 ...". All Index shapes use an
// advancing pos variable so the emitter fuses text[pos:] into
// sa_string_index_rel direct extern (expression offsets fall
// back to str_slice + helper, measured in 53088).
package main

import (
	"fmt"
	"os"
	"strings"
)

func pairMode(text string, needle string) int {
	sum := 0
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		sum = sum + 1
		nl := strings.Index(text[m:], "\n")
		if nl < 0 {
			break
		}
		pos = m + nl + 1
	}
	return sum
}

// hit0: 625k Index calls, match at rel 0, same needle object.
func hit0Mode(text string, ndl string) int {
	sum := 0
	pos := 0
	p := 0
	for p < 625000 {
		sum = sum + strings.Index(text[pos:], ndl)
		pos = pos + 160
		p = p + 1
	}
	return sum + p
}

// hit0copy: alternate needle literal and same-content slice
// (different ptr): content-keyed cache should hit every call.
func hit0copyMode(text string, needle string, copyNdl string) int {
	sum := 0
	pos := 0
	p := 0
	for p < 312500 {
		sum = sum + strings.Index(text[pos:], needle)
		pos = pos + 160
		sum = sum + strings.Index(text[pos:], copyNdl)
		pos = pos + 160
		p = p + 1
	}
	return sum + p*2
}

// thrash: alternate two different needles, both rel 0:
// single-entry cache rebuilds the table on every call.
func thrashMode(text string, needle string, other string) int {
	sum := 0
	pos := 0
	p := 0
	for p < 312500 {
		sum = sum + strings.Index(text[pos:], needle)
		pos = pos + 80
		sum = sum + strings.Index(text[pos:], other)
		pos = pos + 240
		p = p + 1
	}
	return sum + p*2
}

// nlhit: 625k len-1 Index calls, match at rel 0.
func nlhitMode(text string) int {
	sum := 0
	pos := 79
	p := 0
	for p < 625000 {
		sum = sum + strings.Index(text[pos:], "\n")
		pos = pos + 160
		p = p + 1
	}
	return sum + p
}

func main() {
	mode := os.Args[1]
	path := os.Args[2]
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read err")
		os.Exit(2)
	}
	text := string(data)
	needle := "needle-xyz"
	sum := 0
	if mode == "read" {
		sum = len(text)
	} else if mode == "pair" {
		sum = pairMode(text, needle)
	} else if mode == "hit0" {
		sum = hit0Mode(text, needle)
	} else if mode == "hit0slice" {
		sum = hit0Mode(text, text[0:10])
	} else if mode == "hit0copy" {
		sum = hit0copyMode(text, needle, text[0:10])
	} else if mode == "thrash" {
		sum = thrashMode(text, needle, "0123456789")
	} else if mode == "len2" {
		sum = hit0Mode(text, text[0:2])
	} else if mode == "len32" {
		sum = hit0Mode(text, text[0:32])
	} else if mode == "len64" {
		sum = hit0Mode(text, text[0:64])
	} else if mode == "len65" {
		sum = hit0Mode(text, text[0:65])
	} else if mode == "nlhit" {
		sum = nlhitMode(text)
	}
	fmt.Fprintln(os.Stderr, mode, sum)
}
