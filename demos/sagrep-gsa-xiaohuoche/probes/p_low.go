// p_low: decompose the 100MB low cell (interval 10000, 125 hits).
// argv: shape path. Shapes print a checksum so work is not elided.
package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
)

func main() {
	shape := os.Args[1]
	path := os.Args[2]
	if shape == "startup" {
		fmt.Println(0)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Println(-1)
		return
	}
	if shape == "read" {
		fmt.Println(len(data))
		return
	}
	if shape == "nul" {
		fmt.Println(bytes.IndexByte(data, 0))
		return
	}
	text := string(data)
	if shape == "str" {
		fmt.Println(len(text))
		return
	}
	if shape == "strnul" {
		fmt.Println(len(text) + bytes.IndexByte(data, 0))
		return
	}
	needle := "needle-xyz"
	if shape == "absent" {
		fmt.Println(strings.Index(text, "needle-zzz"))
		return
	}
	if shape == "absent1" {
		fmt.Println(strings.Index(text, "z"))
		return
	}
	if shape == "scan" {
		count := 0
		pos := 0
		for {
			rel := strings.Index(text[pos:], needle)
			if rel < 0 {
				break
			}
			count = count + 1
			m := pos + rel
			nl := strings.Index(text[m:], "\n")
			if nl < 0 {
				break
			}
			pos = m + nl + 1
		}
		fmt.Println(count)
		return
	}
	if shape == "full" {
		bin := bytes.IndexByte(data, 0) >= 0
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
			if bin {
				break
			}
			nl := strings.Index(text[m:], "\n")
			end := len(text)
			if nl >= 0 {
				end = m + nl
			}
			start := m
			for start > 0 {
				if text[start-1] == 10 {
					break
				}
				start = start - 1
			}
			if end < len(text) {
				parts = append(parts, text[start:end+1])
			} else {
				parts = append(parts, text[start:end]+"\n")
			}
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		mi := 0
		for mi < len(parts) {
			os.Stdout.WriteString(parts[mi])
			mi = mi + 1
		}
		fmt.Println(count)
		return
	}
	fmt.Println(-2)
}
