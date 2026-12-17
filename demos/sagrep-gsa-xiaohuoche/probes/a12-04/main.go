package main

import (
	"fmt"
	"strings"
)

func main() {
	fmt.Println(strings.Index("hello", "l"))
	fmt.Println(strings.Contains("abc", ""))
	fmt.Println(strings.Contains("", ""))
	fmt.Println(strings.Index("xyz", "xyz"))
}
