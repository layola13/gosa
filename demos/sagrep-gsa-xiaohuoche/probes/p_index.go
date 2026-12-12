package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println("read err")
		os.Exit(1)
	}
	txt := string(data)
	needle := os.Args[2]
	reps, _ := strconv.Atoi(os.Args[3])
	mode := os.Args[4]
	sum := 0
	if mode == "absent" {
		for r := 0; r < reps; r++ {
			sum += strings.Index(txt, needle)
		}
	} else {
		for r := 0; r < reps; r++ {
			pos := 0
			for {
				i := strings.Index(txt[pos:], needle)
				if i < 0 {
					break
				}
				sum += i
				pos += i + len(needle)
			}
		}
	}
	fmt.Println(sum)
}
