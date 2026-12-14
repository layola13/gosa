// Muse 52999 correctness probe: inlined sa_string_index_rel shapes
// vs go run oracle. Covers pure ident/literal, empty needle,
// absent, Contains, fold view (-i), non-pure needle (helper path),
// slice haystack (helper path).
package main

import (
	"fmt"
	"strings"
)

func mkNeedle() string { return "xyz" }

func main() {
	text := "abc needle-xyz def\nsecond NEEDLE-XYZ line\nthird needle-xyz needle-xyz\n"
	needle := "needle-xyz"
	fmt.Println(strings.Index(text, needle))
	fmt.Println(strings.Index(text[10:], needle))
	fmt.Println(strings.Index(text, ""))
	fmt.Println(strings.Index(text[5:], ""))
	fmt.Println(strings.Index(text, "absent"))
	fmt.Println(strings.Index(text[50:], "absent"))
	fmt.Println(strings.Contains(text, needle))
	fmt.Println(strings.Contains(text, "absent"))
	fmt.Println(strings.Index(text, "\n"))
	hay := strings.ToLower(text)
	fmt.Println(strings.Index(hay, needle))
	fmt.Println(strings.Index(hay[20:], needle))
	fmt.Println(strings.Contains(hay, needle))
	fmt.Println(strings.Index(text, mkNeedle()))
	fmt.Println(strings.Index(text[0:8], needle))
	fmt.Println(strings.Index("", needle))
	fmt.Println(strings.Index("", ""))
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		nl := strings.Index(text[m:], "\n")
		fmt.Println(m)
		fmt.Println(nl)
		if nl < 0 {
			break
		}
		pos = m + nl + 1
	}
}
