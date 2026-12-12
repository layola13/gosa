package main

import "fmt"

func main() {
	text := "hello\nworld\nagain"
	start := 0
	pos := 0
	for pos < len(text) {
		if text[pos] == 10 {
			line := text[start:pos]
			fmt.Println(line)
			fmt.Println(len(line))
			start = pos + 1
		}
		pos = pos + 1
	}
	fmt.Println(text[start:])
}
