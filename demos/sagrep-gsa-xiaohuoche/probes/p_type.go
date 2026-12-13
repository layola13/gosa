// Muse 52243 probe: DirEntry.Type()/FileMode methods vs go oracle.
package main

import (
	"fmt"
	"os"
)

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func main() {
	entries, err := os.ReadDir(os.Args[1])
	if err != nil {
		os.Exit(2)
	}
	i := 0
	for i < len(entries) {
		e := entries[i]
		m := e.Type()
		fmt.Printf("%s %d %d %d\n", e.Name(), b2i(e.IsDir()), b2i(m.IsRegular()), b2i(m.IsDir()))
		i = i + 1
	}
}
