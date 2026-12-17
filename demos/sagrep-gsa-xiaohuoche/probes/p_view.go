package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	// elide: binary content incl NUL + invalid UTF-8
	data, err := os.ReadFile("bin.dat")
	if err != nil {
		fmt.Printf("err1\n")
		return
	}
	txt := string(data)
	fmt.Printf("len %d\n", len(txt))
	fmt.Printf("nul %d\n", strings.Index(txt, string([]byte{0})))
	fmt.Printf("ndl %d\n", strings.Index(txt, "needle"))

	// elide err path: string(nil data) == ""
	d2, err2 := os.ReadFile("no-such-file-51999")
	t2 := string(d2)
	fmt.Printf("errpath %v\n", err2 != nil)
	fmt.Printf("elen %d\n", len(t2))
	fmt.Printf("eidx %d\n", strings.Index(t2, "x"))

	// fallback: data used after conversion
	d3, _ := os.ReadFile("bin.dat")
	t3 := string(d3)
	fmt.Printf("fallback-use %d\n", len(t3))
	fmt.Printf("dlen %d\n", len(d3))
	fmt.Printf("d0 %d\n", d3[0])

	// fallback: two conversions
	d4, _ := os.ReadFile("bin.dat")
	t4 := string(d4)
	t5 := string(d4)
	fmt.Printf("fallback-two %d %d\n", len(t4), len(t5))

	// loop-retained views: convert each file, keep strings, use after loop
	texts := make([]string, 0)
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		d, e := os.ReadFile(name)
		if e != nil {
			fmt.Printf("err-loop %s\n", name)
			return
		}
		texts = append(texts, string(d))
	}
	for i, t := range texts {
		fmt.Printf("loop %d\n", i)
		fmt.Printf("llen %d\n", len(t))
		fmt.Printf("lidx %d\n", strings.Index(t, "needle"))
		fmt.Printf("lpre %s\n", t[:4])
	}
}
