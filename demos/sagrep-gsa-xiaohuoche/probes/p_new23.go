package main

// p_new23 (Muse 56985): prefix+slice-pairs chain shapes
// vs Go oracle. Literal-bounds chains, si-offset chains,
// single pair, empty prefix, slices at text edges.
import (
	"fmt"
	"os"
)

func main() {
	text := "alpha\nbeta\ngamma\ndelta\nepsilon\nzeta"
	se := []int{0, 6, 6, 11, 11, 17, 17, 23, 23, 31, 31, 35}
	prefix := "f.txt:"
	os.Stdout.WriteString(prefix + text[se[0]:se[1]] + prefix + text[se[2]:se[3]] + prefix + text[se[4]:se[5]] + prefix + text[se[6]:se[7]])
	si := 2
	prefix2 := "g.txt:"
	os.Stdout.WriteString(prefix2 + text[se[si]:se[si+1]] + prefix2 + text[se[si+2]:se[si+3]])
	os.Stdout.WriteString(prefix2 + text[se[si+4]:se[si+5]])
	se2 := []int{0, 0, 0, 35, 35, 35, 6, 6}
	prefix3 := "e:"
	os.Stdout.WriteString(prefix3 + text[se2[0]:se2[1]] + prefix3 + text[se2[2]:se2[3]] + prefix3 + text[se2[4]:se2[5]] + prefix3 + text[se2[6]:se2[7]])
	fmt.Println(si)
}
