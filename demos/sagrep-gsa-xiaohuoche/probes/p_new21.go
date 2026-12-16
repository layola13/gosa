package main

// p_new21 (Muse 56246): ReadDir bulk-fill correctness vs Go
// oracle. Fixture tree argv[1] (created by the runner),
// big flat dir argv[2]. Prints Name/IsDir/Type per entry,
// index + range forms, empty/missing/file dirs, and a
// second ReadDir into the same variable.
import (
	"fmt"
	"os"
)

func dump(tag string, root string) {
	entries, err := os.ReadDir(root)
	fmt.Println(tag)
	if err != nil {
		fmt.Println("err")
		fmt.Println(len(entries))
		return
	}
	fmt.Println(len(entries))
	for _, e := range entries {
		fmt.Println(e.Name())
		fmt.Println(e.IsDir())
		fmt.Println(e.Type().IsRegular())
		fmt.Println(e.Type().IsDir())
	}
	if len(entries) > 0 {
		fmt.Println(entries[0].Name())
		fmt.Println(entries[len(entries)-1].Name())
	}
}

func main() {
	root := os.Args[1]
	dump("root", root)
	dump("sub", root+"/sub")
	dump("empty", root+"/empty")
	dump("missing", root+"/nope")
	dump("file", root+"/a.txt")
	entries, err := os.ReadDir(root)
	fmt.Println(len(entries))
	fmt.Println(err == nil)
	entries, err = os.ReadDir(root + "/sub")
	fmt.Println(len(entries))
	fmt.Println(err == nil)
	fmt.Println(entries[0].Name())
	big, err2 := os.ReadDir(os.Args[2])
	if err2 != nil {
		fmt.Println("big err")
		return
	}
	sum := 0
	dirs := 0
	for i := 0; i < len(big); i++ {
		sum += len(big[i].Name())
		if big[i].IsDir() {
			dirs++
		}
	}
	fmt.Println(len(big))
	fmt.Println(sum)
	fmt.Println(dirs)
	fmt.Println(big[0].Name())
	fmt.Println(big[len(big)-1].Name())
}
