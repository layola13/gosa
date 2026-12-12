package main

import (
	"fmt"
	"os"
)

func main() {
	pattern := ""
	files := []string{}
	i := 1
	for i < len(os.Args) {
		a := os.Args[i]
		if len(a) > 1 && a[0] == 45 {
			j := 1
			for j < len(a) {
				fmt.Println(int(a[j]))
				j = j + 1
			}
		} else if pattern == "" {
			pattern = a
		} else {
			files = append(files, a)
		}
		i = i + 1
	}
	fmt.Println(pattern)
	fmt.Println(len(files))
}
