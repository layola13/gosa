package main

// p_new22 (Muse 56652): strings.Index semantics probe for
// the memmem dense-candidate fallback. Stdout must be
// byte-equal vs `go run` oracle.
import (
	"fmt"
	"strings"
)

func rep(s string, n int) string {
	out := ""
	i := 0
	for i < n {
		out = out + s
		i = i + 1
	}
	return out
}

func main() {
	zig := rep("const allocator = try std.heap.page_allocator.alloc(u8, n);\n", 200)
	fmt.Println(strings.Index(zig, "allocator"))
	fmt.Println(strings.Index(zig[100:], "allocator"))
	fmt.Println(strings.Index(zig, "page_allocator"))
	fmt.Println(strings.Index(zig, "nonexistent-needle"))
	dense := rep("rrrrrrrrrrrrrrrrrrrrrrrrrrrrrrrr", 100) + "allocator"
	fmt.Println(strings.Index(dense, "allocator"))
	denseMiss := rep("error error error error ", 500)
	fmt.Println(strings.Index(denseMiss, "allocator"))
	periodic := rep("a", 100000) + "b"
	fmt.Println(strings.Index(periodic, rep("a", 50)+"b"))
	fmt.Println(strings.Index(periodic, rep("a", 50)+"c"))
	fmt.Println(strings.Index("hello world", "o"))
	fmt.Println(strings.Index("hello world", "lo"))
	fmt.Println(strings.Index("hello world", "hello world"))
	fmt.Println(strings.Index("hello world", "hello world!"))
	fmt.Println(strings.Index("", "x"))
	fmt.Println(strings.Index("x", ""))
	fmt.Println(strings.Index("abcabcabc", "abc"))
	fmt.Println(strings.Index("abcabcabc"[1:], "abc"))
	long := rep("lorem ipsum dolor sit amet ", 2000) + "needle-xyz"
	fmt.Println(strings.Index(long, "needle-xyz"))
	fmt.Println(strings.Index(long, "needle-xyzz"))
	nul := string([]byte{0})
	bin := "a" + nul + "b" + nul + "allocator" + nul
	fmt.Println(strings.Index(bin, "allocator"))
	fmt.Println(strings.Index(bin, nul))
	edge := rep("r", 2000) + "allocator"
	fmt.Println(strings.Index(edge, "allocator"))
	edge2 := rep("allocator r", 300)
	fmt.Println(strings.Index(edge2, "allocator"))
	fmt.Println(strings.LastIndexByte(zig, 10))
	fmt.Println(strings.Index(zig, rep("allocator", 30)))
}
