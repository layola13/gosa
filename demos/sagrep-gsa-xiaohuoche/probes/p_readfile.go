package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Same-window layering probe (Muse 51985): modes read / str / scan.
// read: os.ReadFile only. str: + string(data). scan: + Index loop.
func main() {
	file := os.Args[1]
	needle := os.Args[2]
	reps, _ := strconv.Atoi(os.Args[3])
	mode := os.Args[4]
	sum := 0
	for r := 0; r < reps; r++ {
		data, err := os.ReadFile(file)
		if err != nil {
			fmt.Println("read err")
			os.Exit(1)
		}
		sum += len(data)
		if mode == "read" {
			continue
		}
		txt := string(data)
		sum += len(txt)
		if mode == "str" {
			continue
		}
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
	fmt.Println(sum)
}
