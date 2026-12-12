package main

import (
	"fmt"
	"strings"
)

func main() {
	hay := "ab needle cd needle ef"
	pos := 0
	n := 0
	for {
		rel := strings.Index(hay[pos:], "needle")
		if rel < 0 {
			break
		}
		n = n + 1
		pos = pos + rel + 6
	}
	fmt.Println(n)
	fmt.Println(pos)
}
