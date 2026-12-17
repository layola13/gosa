package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 53794 determination: high scan kernel decomposition.
// Separate loop per mode (no per-hit mode check).
// Modes: empty / read / readbin / scanplain / pair / pairlast /
// pairslice / pairflush. Counts printed so nothing is elided.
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
	if mode == "readbin" {
		nul := string([]byte{0})
		fmt.Println(strings.Index(text, nul))
		return
	}
	needle := "needle-xyz"
	count := 0
	pos := 0
	if mode == "scanplain" {
		for {
			rel := strings.Index(text[pos:], needle)
			if rel < 0 {
				break
			}
			count = count + 1
			pos = pos + rel + len(needle)
		}
		fmt.Println(count)
		return
	}
	if mode == "pair" {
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
			pos = m + nl + 1
		}
		fmt.Println(count)
		return
	}
	if mode == "pairlast" {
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
			count = count + start - start
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		fmt.Println(count)
		return
	}
	if mode == "pairslice" {
		parts := []string{}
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
			if end < len(text) {
				parts = append(parts, text[start:end+1])
			} else {
				parts = append(parts, text[start:end]+"\n")
			}
			if len(parts) == 64 {
				parts = []string{}
			}
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		fmt.Println(count)
		return
	}
	if mode == "pairflush" {
		parts := []string{}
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
			if end < len(text) {
				parts = append(parts, text[start:end+1])
			} else {
				parts = append(parts, text[start:end]+"\n")
			}
			if len(parts) == 64 {
				os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
				parts = []string{}
			}
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		fmt.Println(count)
		return
	}
	fmt.Fprintln(os.Stderr, "bad mode")
	os.Exit(2)
}
