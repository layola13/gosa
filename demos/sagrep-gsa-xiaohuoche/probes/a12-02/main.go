package main

import (
	"fmt"
	"strings"
)

func main() {
	fmt.Println(strings.Index("aaaaab", "aab"))
	fmt.Println(strings.Index("abcabc", "cabc"))
	fmt.Println(strings.Index("aaaa", "aa"))
	fmt.Println(strings.Contains("needle-xyz", "dle-x"))
	fmt.Println(strings.Contains("needle-xyz", "dle-y"))
}
