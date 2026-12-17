package main

import (
	"fmt"
	"strings"
)

func main() {
	fmt.Println(strings.Index("hello", ""))
	fmt.Println(strings.Index("", "x"))
	fmt.Println(strings.Index("hi", "hello"))
	fmt.Println(strings.Index("hello", "lo"))
	fmt.Println(strings.Index("hello", "z"))
}
