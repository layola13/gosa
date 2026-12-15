package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 54353 determination: read-path decomposition.
// Modes: empty / read / readbin / scanplain / countc.
// read = os.ReadFile + string(data) view (readView fusion),
// scanplain = + needle Index loop, countc = scanplain shape.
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
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		count = count + 1
		pos = pos + rel + len(needle)
	}
	fmt.Println(count)
}
