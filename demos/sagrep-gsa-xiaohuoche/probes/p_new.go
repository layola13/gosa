package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 54671 probe: 1-byte literal Index/Contains (index_byte
// inline) + se clear-reset flush shape, vs go run oracle.
func main() {
	texts := []string{
		"",
		"\n",
		"abc",
		"abc\ndef\nghi",
		"\n\n\n",
		"no newline at end\nlast",
		"aXbXcX",
		"NEEDLE needle\nNeEdLe\n",
	}
	for ti := 0; ti < len(texts); ti = ti + 1 {
		t := texts[ti]
		fmt.Println(strings.Index(t, "\n"))
		fmt.Println(strings.Index(t, "X"))
		fmt.Println(strings.Contains(t, "\n"))
		fmt.Println(strings.Contains(t, "Z"))
		for pos := 0; pos <= len(t); pos = pos + 3 {
			fmt.Println(strings.Index(t[pos:], "\n"))
		}
		// fold shape: lowerView alias + 1-byte literal (emitter
		// must keep index_rel; result must still match Go)
		search := strings.ToLower(t)
		fmt.Println(strings.Index(search, "n"))
		fmt.Println(strings.Index(search, "\n"))
	}
	// se clear-reset flush shape over a real file
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "read err")
		os.Exit(2)
	}
	text := string(data)
	se := []int{}
	sum := 0
	count := 0
	pos := 0
	for {
		rel := strings.Index(text[pos:], "needle-xyz")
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
		se = append(se, start)
		se = append(se, end+1)
		if len(se) == 128 {
			for i1 := 0; i1 < 128; i1 = i1 + 1 {
				sum = sum + se[i1]
			}
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	for i2 := 0; i2 < len(se); i2 = i2 + 1 {
		sum = sum + se[i2]
	}
	fmt.Println(count)
	fmt.Println(sum)
}
