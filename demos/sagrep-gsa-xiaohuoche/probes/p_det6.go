// Muse 53354 determination probe: parts append+slice+reset cost.
// Usage: p_det6 <mode> <path>   (stdout -> /dev/null in timing)
package main

import (
	"fmt"
	"os"
	"strings"
)

// scan shapes over the corpus (625k hits on high/mid).
func scanMode(mode string, text string, needle string) int {
	count := 0
	parts := []string{}
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		nl := strings.Index(text[m:], "\n")
		if nl < 0 {
			break
		}
		end := m + nl
		if mode != "pair" {
			start := strings.LastIndexByte(text[:m], 10) + 1
			if end < len(text) {
				parts = append(parts, text[start:end+1])
			} else {
				parts = append(parts, text[start:end]+"\n")
			}
			if len(parts) == 64 {
				if mode == "scanconcat" {
					os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
				}
				if mode == "scanpop" {
					parts = parts[:0]
				} else if mode != "scankeep" {
					parts = []string{}
				}
			}
		}
		pos = end + 1
	}
	return count + len(parts)
}

// append-only shapes: 625k appends of 80B slices, no scan.
func appendMode(mode string, text string) int {
	parts := []string{}
	sum := 0
	p := 0
	for p < 625000 {
		parts = append(parts, text[p*160:p*160+80])
		if mode == "sliceread" {
			sum = sum + len(parts[len(parts)-1])
		}
		if len(parts) == 64 {
			if mode == "appendpop" {
				parts = parts[:0]
			} else if mode != "appendkeep" {
				parts = []string{}
			}
		}
		p = p + 1
	}
	return sum + len(parts) + p
}

// reset-only: 9766 fresh Vec constructions, no appends.
func resetMode(text string) int {
	sum := 0
	p := 0
	for p < 9766 {
		parts := []string{}
		sum = sum + len(parts)
		p = p + 1
	}
	return sum + p + len(text[:0])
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
	nul := string([]byte{0})
	if strings.Index(text, nul) >= 0 {
		fmt.Fprintln(os.Stderr, "binary?!")
	}
	sum := 0
	if mode == "read" {
		sum = len(text)
	} else if mode == "appendreset" || mode == "appendpop" || mode == "appendkeep" || mode == "sliceread" {
		sum = appendMode(mode, text)
	} else if mode == "resetonly" {
		sum = resetMode(text)
	} else {
		sum = scanMode(mode, text, "needle-xyz")
	}
	fmt.Fprintln(os.Stderr, mode, sum)
}
