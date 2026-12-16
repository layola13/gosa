package main

// p_new20: -i vector fold correctness probe (Muse 55870).
// Count-only fold scans over literal/repeated texts; stdout
// compared byte-equal vs go run oracle.
import (
	"fmt"
	"strings"
)

func scanFold(text string, needle string, flagI bool) int {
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
		count++
		pos += rel + 1
	}
	return count
}

func rep(s string, n int) string {
	b := []byte{}
	for i := 0; i < n; i++ {
		for j := 0; j < len(s); j++ {
			b = append(b, s[j])
		}
	}
	return string(b)
}

func show(name string, text string, needle string) {
	fmt.Println(name)
	fmt.Println(scanFold(text, strings.ToLower(needle), true))
}

func main() {
	show("upper", rep("NEEDLE-XYZ lorem ipsum dolor sit amet. ", 2000), "needle-xyz")
	show("lower", rep("needle-xyz lorem ipsum dolor sit amet. ", 2000), "NEEDLE-XYZ")
	show("mixed", rep("NeEdLe-XyZ nEeDlE-xYz ", 2000), "needle-xyz")
	show("nohit", rep("lorem ipsum dolor sit amet consectetur ", 2000), "needle-xyz")
	show("len1upper", rep("ZZZZ yyyy ZzZz ", 2000), "z")
	show("len1lower", rep("zzzz YYYY zZzZ ", 2000), "Z")
	show("len1punct", rep("a-b-c-d-e-f-g ", 2000), "-")
	show("exact32", rep("ABCDEFGHIJKLMNOPQRSTUVWXYZABCDEF ", 500), "abcdefghijklmnopqrstuvwxyzabcdef")
	show("over32", rep("ABCDEFGHIJKLMNOPQRSTUVWXYZABCDEFGHIJ ", 500), "abcdefghijklmnopqrstuvwxyzabcdefghij")
	show("long40", rep("xABCDEFGHIJKLMNOPQRSTUVWXYZABCDEFGHIJKLMN ", 500), "abcdefghijklmnopqrstuvwxyzabcdefghijklmn")
	show("tailhit", rep("lorem ipsum ", 100)+"NEEDLE-XYZ", "needle-xyz")
	show("headhit", "NEEDLE-XYZ"+rep(" lorem ipsum", 100), "needle-xyz")
	show("overlap", rep("AaAaAaAa ", 1000), "aaa")
	show("commonr", rep("allocator r R r allocator ", 2000), "ALLOCATOR")
	show("nonascii", rep("ÄBC äbc Äbc NEEDLE needle ", 500), "needle")
	show("digits", rep("ABC123 abc123 AbC123 ", 1000), "abc123")
	show("emptytext", "", "needle")
	show("shorttext", "NE", "needle-xyz")
	lowered := strings.ToLower(rep("AbC XYz 123 PQR ", 3000))
	fmt.Println(len(lowered))
	fmt.Println(lowered[:40])
}
