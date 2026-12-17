// p_low3: round 4 — slice copy vs naive scan locality.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	shape := os.Args[1]
	path := os.Args[2]
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Println(-1)
		return
	}
	text := string(data)
	if shape == "slice13touch" {
		total := 0
		pos := 0
		for pos < len(text) {
			s := text[pos:]
			total = total + len(s) + int(s[len(s)-1])
			pos = pos + 800000
		}
		fmt.Println(total)
		return
	}
	if shape == "absenthalf" {
		fmt.Println(strings.Index(text[5000000:], "needle-zzz"))
		return
	}
	if shape == "chunkabsent" {
		total := 0
		base := 0
		for base < len(text) {
			end := base + 1000000
			if end > len(text) {
				end = len(text)
			}
			total = total + strings.Index(text[base:end], "needle-zzz")
			base = end
		}
		fmt.Println(total)
		return
	}
	if shape == "absent2" {
		a := strings.Index(text, "needle-zzz")
		b := strings.Index(text, "needle-zzz")
		fmt.Println(a + b)
		return
	}
	fmt.Println(-2)
}
