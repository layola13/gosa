package main

import (
	"fmt"
	"os"
	"strings"
)

func indexNulPacked(text string, needle string, pos int, fold bool) int {
	search := text
	if fold {
		search = strings.ToLower(text)
	}
	rel := strings.Index(search[pos:], needle)
	end := len(search)
	if rel >= 0 {
		end = pos + rel + len(needle)
	}
	packed := rel + 1
	if strings.IndexByte(search[pos:end], 0) >= 0 {
		packed = packed + 4294967296
	}
	return packed
}

func main() {
	z := string([]byte{0})
	cases := []string{
		"hello needle-xyz world\nsecond line\n",
		"no match here\nplain\n",
		z + "needle-xyz after nul\n",
		"needle-xyz before nul" + z + "\n",
		"needle-xyz line\ntrailing" + z + "after\n",
		"before" + z + "\nneedle-xyz line\n",
		"",
		"needle-xyz",
		"NEEDLE-XYZ upper\n",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa needle-xyz tail\n",
		"needle-xyz" + z + "needle-xyz\n",
		"xyz" + z + "needle-xyz\n",
		"a needle-xyz b needle-xyz c\n",
	}
	ci := 0
	for ci < len(cases) {
		t := cases[ci]
		fmt.Println(indexNulPacked(t, "needle-xyz", 0, false))
		fmt.Println(indexNulPacked(t, "needle-xyz", 0, true))
		fmt.Println(indexNulPacked(t, "x", 0, false))
		fmt.Println(indexNulPacked(t, "x", 0, true))
		fmt.Println(indexNulPacked(t, z, 0, false))
		if len(t) >= 5 {
			fmt.Println(indexNulPacked(t, "needle-xyz", 5, false))
		}
		fmt.Println(indexNulPacked(t, "", 0, false))
		fmt.Println(strings.IndexByte(t, 0))
		if len(t) >= 1 {
			fmt.Println(strings.IndexByte(t[1:], 10))
		}
		hi := len(t)
		fmt.Println(strings.IndexByte(t[0:hi], 0))
		lo := 2
		if lo <= hi {
			fmt.Println(strings.IndexByte(t[lo:hi], 120))
		}
		ci = ci + 1
	}
	// offset pairs flush shape
	text := "aa\nbb\ncc\ndd\nee\nff\ngg\nhh\n"
	se := []int{0, 3, 3, 6, 6, 9, 9, 12, 12, 15, 15, 18, 18, 21, 21, 24}
	si := 4
	os.Stdout.WriteString(text[se[si]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]])
	si = 0
	os.Stdout.WriteString(text[se[si]:se[si+1]] + text[se[si+2]:se[si+3]])
	fmt.Println("done")
}
