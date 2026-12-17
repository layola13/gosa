package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 53716 determination: -i path decomposition on high corpus.
// Modes: empty / read / tolower / scanplain / scanlower /
// scanfview / scanfviewc. Counts printed so nothing is elided.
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
	needle := "needle-xyz"
	if mode == "tolower" {
		low := strings.ToLower(text)
		fmt.Println(len(low))
		return
	}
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
	if mode == "scanlower" {
		hay := strings.ToLower(text)
		for {
			rel := strings.Index(hay[pos:], needle)
			if rel < 0 {
				break
			}
			count = count + 1
			pos = pos + rel + len(needle)
		}
		fmt.Println(count)
		return
	}
	if mode == "scanfview" || mode == "scanfviewc" {
		// lowerView shape: alias + conditional ToLower, uses only
		// as Index haystack. scanfviewc adds the newline Index
		// per hit like scanSource.
		search := text
		if mode == "scanfview" || mode == "scanfviewc" {
			search = strings.ToLower(text)
		}
		for {
			rel := strings.Index(search[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			if mode == "scanfviewc" {
				nl := strings.Index(text[m:], "\n")
				if nl < 0 {
					break
				}
				pos = m + nl + 1
			} else {
				pos = m + len(needle)
			}
		}
		fmt.Println(count)
		return
	}
	fmt.Fprintln(os.Stderr, "bad mode")
	os.Exit(2)
}
