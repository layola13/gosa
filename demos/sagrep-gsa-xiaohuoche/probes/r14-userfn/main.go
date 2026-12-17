package main

import (
	"fmt"
	"os"
)

func hasPrefix(s string, p string) bool {
	if len(s) < len(p) {
		return false
	}
	return s[:len(p)] == p
}

func main() {
	i := 1
	for i < len(os.Args) {
		a := os.Args[i]
		if hasPrefix(a, "-") {
			fmt.Printf("flag %d\n", len(a))
		} else {
			fmt.Println(a)
		}
		i = i + 1
	}
}
