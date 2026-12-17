package main

import (
	"fmt"
	"os"
)

func main() {
	names := []string{}
	i := 1
	for i < len(os.Args) {
		name := os.Args[i]
		data, err := os.ReadFile(name)
		if err != nil {
			fmt.Printf("missing %s\n", name)
		} else {
			names = append(names, name)
			fmt.Printf("%s %d\n", name, len(data))
		}
		i = i + 1
	}
	fmt.Println(len(names))
}
