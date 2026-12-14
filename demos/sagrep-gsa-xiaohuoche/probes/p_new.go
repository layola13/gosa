package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	s := "ab\ncd\nef"
	fmt.Fprintln(os.Stderr, strings.LastIndexByte(s, 10))
	fmt.Fprintln(os.Stderr, strings.LastIndexByte(s[:4], 10))
	fmt.Fprintln(os.Stderr, strings.LastIndexByte(s[:2], 10))
	fmt.Fprintln(os.Stderr, strings.LastIndexByte("", 10))
	fmt.Fprintln(os.Stderr, strings.LastIndexByte(s, 120))
	fmt.Fprintln(os.Stderr, strings.LastIndexByte(s[:0], 10))
	parts := []string{}
	parts = append(parts, "a")
	parts = append(parts, "bb")
	parts = parts[:0]
	fmt.Fprintln(os.Stderr, len(parts))
	parts = append(parts, "ccc")
	fmt.Fprintln(os.Stderr, len(parts), parts[0])
	nums := []int{}
	nums = append(nums, 7)
	nums = nums[:0]
	nums = append(nums, 9)
	fmt.Fprintln(os.Stderr, len(nums), nums[0])
}
