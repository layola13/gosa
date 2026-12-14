package main

import (
	"fmt"
	"os"
)

// Muse 53354: x=x[:0] VEC_CLEAR semantics vs go oracle.
func main() {
	parts := []string{}
	parts = append(parts, "a")
	parts = append(parts, "bb")
	parts = parts[:0]
	fmt.Fprintln(os.Stderr, len(parts))
	parts = append(parts, "ccc")
	parts = append(parts, "dddd")
	fmt.Fprintln(os.Stderr, len(parts), parts[0], parts[1])
	parts = parts[:0]
	parts = parts[:0]
	fmt.Fprintln(os.Stderr, len(parts))
	nums := []int{}
	nums = append(nums, 7)
	nums = append(nums, 8)
	nums = nums[:0]
	fmt.Fprintln(os.Stderr, len(nums))
	nums = append(nums, 9)
	fmt.Fprintln(os.Stderr, len(nums), nums[0])
	empty := []string{}
	empty = empty[:0]
	fmt.Fprintln(os.Stderr, len(empty))
	empty = append(empty, "x")
	fmt.Fprintln(os.Stderr, len(empty), empty[0])
	big := []string{}
	i := 0
	for i < 200 {
		big = append(big, "line")
		i = i + 1
	}
	big = big[:0]
	i = 0
	for i < 200 {
		big = append(big, "next")
		i = i + 1
	}
	fmt.Fprintln(os.Stderr, len(big), big[0], big[199])
}
