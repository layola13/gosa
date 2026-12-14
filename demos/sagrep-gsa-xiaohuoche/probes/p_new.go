// Muse 53484 correctness probe: Fprint fusion shapes vs go oracle.
package main

import (
	"fmt"
	"os"
)

func main() {
	s := "alpha"
	t := "beta"
	// Fprint spacing: spaces only between non-string operands.
	fmt.Fprint(os.Stdout, s, t, "\n")
	fmt.Fprint(os.Stdout, 1, 2, "\n")
	fmt.Fprint(os.Stdout, s, 3, t, 4, "\n")
	fmt.Fprint(os.Stdout, 5, s, 6, "\n")
	// Fprintln spacing: spaces between all + newline.
	fmt.Fprintln(os.Stdout, s, t)
	fmt.Fprintln(os.Stdout, 7, 8)
	fmt.Fprintln(os.Stdout, s)
	fmt.Fprintln(os.Stdout)
	fmt.Fprint(os.Stdout)
	fmt.Fprintln(os.Stdout, "")
	// Chains flattened.
	fmt.Fprint(os.Stdout, s+":"+t+"\n")
	fmt.Fprintln(os.Stdout, s+"-"+t)
	fmt.Fprint(os.Stdout, s+t, "!", "\n")
	// Fprintf verbs and literal merging.
	fmt.Fprintf(os.Stdout, "%s: %s\n", s, t)
	fmt.Fprintf(os.Stdout, "%s:%d:%v%%\n", s, 42, t)
	fmt.Fprintf(os.Stdout, "no verbs\n")
	fmt.Fprintf(os.Stdout, "%%s literal %s end\n", s)
	fmt.Fprintf(os.Stdout, "%d%d%d\n", 1, 22, 333)
	fmt.Fprintf(os.Stdout, "%s", s+t)
	fmt.Fprintf(os.Stdout, "\n")
	// Bool operands keep branch path.
	b := true
	c := false
	fmt.Fprintln(os.Stdout, b, c)
	fmt.Fprint(os.Stdout, s, b, "\n")
	fmt.Fprintf(os.Stdout, "%v %v\n", b, c)
	// Negative and large ints.
	fmt.Fprintln(os.Stdout, -17, 123456789)
	fmt.Fprintf(os.Stdout, "%d\n", -9223372036854775807)
	// WriteString 1/2/3 chains and empty.
	os.Stdout.WriteString(s)
	os.Stdout.WriteString(s + t)
	os.Stdout.WriteString(s + ":" + t)
	os.Stdout.WriteString("")
	os.Stdout.WriteString("\n")
	// Stderr shapes.
	fmt.Fprintln(os.Stderr, "err", s, 9)
	fmt.Fprintf(os.Stderr, "err %s: %s\n", s, t)
	// Many pieces: 40 verbs -> 81 pieces, chunked at 64.
	fmt.Fprintf(os.Stdout, "%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s\n",
		"a", "b", "c", "d", "e", "f", "g", "h", "i", "j",
		"k", "l", "m", "n", "o", "p", "q", "r", "s", "t",
		"u", "v", "w", "x", "y", "z", "A", "B", "C", "D",
		"E", "F", "G", "H", "I", "J", "K", "L", "M", "N")
	fmt.Fprintln(os.Stdout, "done")
}
