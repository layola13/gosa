package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	mode := os.Args[1]
	data, _ := os.ReadFile(os.Args[2])
	text := string(data)
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	sum := 0
	parts := []string{}
	n := 0
	if mode == "partsidx" {
		i := 0
		for i < 64 {
			parts = append(parts, "")
			i = i + 1
		}
	}
	rep := 0
	for rep < 8 {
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
			if mode == "partsidx" {
				parts[n] = prefix + text[start:end] + "\n"
				n = n + 1
				if n == 64 {
					os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
					n = 0
				}
			} else if mode == "parts64" {
				parts = append(parts, prefix+text[start:end]+"\n")
				if len(parts) == 64 {
					os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
					parts = []string{}
				}
			} else {
				s := prefix + text[start:end] + "\n"
				sum = sum + len(s)
			}
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		rep = rep + 1
	}
	fmt.Fprintln(os.Stderr, count, sum, len(parts), n)
}
