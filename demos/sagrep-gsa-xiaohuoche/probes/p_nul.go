package main

import (
	"fmt"
	"strings"
)

func main() {
	b := []byte{104, 0, 105, 33}
	s := string(b)
	fmt.Println(len(s))
	fmt.Println(strings.Index(s, "\x00"))
	fmt.Println(int(s[2]))
	fmt.Println(len("\x00"))
	fmt.Println(strings.Index(s, string([]byte{0})))
}
