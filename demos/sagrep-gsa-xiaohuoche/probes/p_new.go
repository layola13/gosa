package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 53716 probe: ToLower extern route + lowerView fold shape.
// Byte-equal vs go run oracle (stdout+stderr).
func scan(text string, needle string, flagI bool) int {
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	pos := 0
	for {
		rel := strings.Index(search[pos:], needle)
		if rel < 0 {
			break
		}
		count = count + 1
		pos = pos + rel + len(needle)
	}
	return count
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := "0123456789"
	s := digits[:0]
	for n > 0 {
		d := n - (n/10)*10
		s = digits[d:d+1] + s
		n = n / 10
	}
	return s
}

func main() {
	fmt.Println("lower1 " + strings.ToLower("AbC XYz 09 !@#"))
	fmt.Println("lower2 [" + strings.ToLower("") + "]")
	fmt.Println("lower3 " + strings.ToLower("already lower"))
	fmt.Println("len " + itoa(len(strings.ToLower("ABC DEF"))))
	fmt.Println("scan-i " + itoa(scan("Needle NEEDLE needle NeEdLe", "needle", true)))
	fmt.Println("scan-plain " + itoa(scan("Needle NEEDLE needle NeEdLe", "needle", false)))
	fmt.Println("scan-empty-hay " + itoa(scan("", "x", true)))
	fmt.Println("index-empty-needle " + itoa(strings.Index("abc", "")))
	if strings.Contains(strings.ToLower("AbC"), "b") {
		fmt.Println("contains-i true")
	} else {
		fmt.Println("contains-i false")
	}
	fmt.Fprintln(os.Stderr, "errline "+strings.ToLower("ERR"))
}
