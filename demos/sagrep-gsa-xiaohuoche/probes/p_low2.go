// p_low2: round 2 — slice copy cost, NUL alternatives, chunked scan.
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
	needle := "needle-xyz"
	if shape == "slice" {
		s := text[5000000:]
		fmt.Println(len(s))
		return
	}
	if shape == "slice13" {
		total := 0
		pos := 0
		for pos < len(text) {
			s := text[pos:]
			total = total + len(s)
			pos = pos + 800000
		}
		fmt.Println(total)
		return
	}
	if shape == "nulstr" {
		fmt.Println(strings.Index(text, "\x00"))
		return
	}
	if shape == "containsnul" {
		if strings.Contains(text, "\x00") {
			fmt.Println(1)
		} else {
			fmt.Println(0)
		}
		return
	}
	if shape == "chunk" {
		// 1MB chunks, Index inside chunk slice; boundary hits may
		// be missed/duplicated — timing shape only.
		count := 0
		base := 0
		for base < len(text) {
			end := base + 1000000
			if end > len(text) {
				end = len(text)
			}
			chunk := text[base:end]
			pos := 0
			for {
				rel := strings.Index(chunk[pos:], needle)
				if rel < 0 {
					break
				}
				count = count + 1
				m := pos + rel
				nl := strings.Index(chunk[m:], "\n")
				if nl < 0 {
					break
				}
				pos = m + nl + 1
			}
			base = end
		}
		fmt.Println(count)
		return
	}
	fmt.Println(-2)
}
