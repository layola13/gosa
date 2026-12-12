package main

import (
	"fmt"
	"os"
)

func main() {
	names := os.Args
	i := 0
	for i < len(names) {
		name := names[i]
		fmt.Println(name)
		fmt.Println(len(name))
		if name == "" {
			fmt.Println("empty")
		}
		i = i + 1
	}
}
