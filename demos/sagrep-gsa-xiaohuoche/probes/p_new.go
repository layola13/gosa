package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 54353 probe: mmap read path edges. Args: dir with fixture
// files big.txt (>64KiB), small.txt, empty.txt, edge.txt (65536),
// under.txt (65535), bin.dat (>64KiB with NULs), subdir/.
func show(name string, path string) {
	fmt.Println(name)
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Println("ERR")
		return
	}
	text := string(data)
	fmt.Println(len(text))
	fmt.Println(strings.Index(text, "needle-xyz"))
	fmt.Println(strings.Index(text, string([]byte{0})))
}

func main() {
	dir := os.Args[1]
	show("big", dir+"/big.txt")
	show("small", dir+"/small.txt")
	show("empty", dir+"/empty.txt")
	show("edge", dir+"/edge.txt")
	show("under", dir+"/under.txt")
	show("bin", dir+"/bin.dat")
	show("dir", dir+"/subdir")
	show("missing", dir+"/nope.txt")
	// Non-view Vec path over a mapped buffer: mutate the copy,
	// file content must be untouched (COW) and no crash.
	data, err := os.ReadFile(dir + "/big.txt")
	if err != nil {
		fmt.Println("mut ERR")
		os.Exit(2)
	}
	data[0] = 'Z'
	data[len(data)-1] = 'Z'
	fmt.Println("mut")
	fmt.Println(len(data))
	again, err2 := os.ReadFile(dir + "/big.txt")
	if err2 != nil {
		fmt.Println("again ERR")
		os.Exit(2)
	}
	text := string(again)
	fmt.Println("again")
	fmt.Println(len(text))
	fmt.Println(text[:12])
	// Repeated large reads (registry/munmap churn).
	total := 0
	for i := 0; i < 50; i++ {
		d, e := os.ReadFile(dir + "/big.txt")
		if e != nil {
			fmt.Println("loop ERR")
			os.Exit(2)
		}
		s := string(d)
		total = total + strings.Index(s, "needle-xyz")
	}
	fmt.Println("loop")
	fmt.Println(total)
}
