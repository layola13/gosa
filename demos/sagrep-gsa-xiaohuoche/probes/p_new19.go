package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	dir := os.Args[1]
	for _, name := range []string{"empty", "small", "exact64k", "over64k", "big1m", "missing", "subdir"} {
		data, err := os.ReadFile(dir + "/" + name)
		s := string(data)
		hi := 8
		if len(s) < hi {
			hi = len(s)
		}
		lo := len(s) - 8
		if lo < 0 {
			lo = 0
		}
		eflag := 0
		if err != nil {
			eflag = 1
		}
		fmt.Printf("%s len=%d err=%d head=[%s] tail=[%s]\n", name, len(s), eflag, s[:hi], s[lo:])
	}
	total := 0
	for i := 0; i < 50; i++ {
		data, err := os.ReadFile(dir + "/small")
		if err != nil {
			fmt.Println("loop err")
			return
		}
		total += len(string(data))
		data2, err2 := os.ReadFile(dir + "/over64k")
		if err2 != nil {
			fmt.Println("loop2 err")
			return
		}
		total += len(string(data2))
	}
	fmt.Printf("loop total %d\n", total)
	data, err := os.ReadFile(dir + "/small")
	ef:=0; if err==nil {ef=1}; cf:=0; if strings.Contains(string(data),"hello") {cf=1}; fmt.Printf("bytes %d %d %d\n", len(data), ef, cf)
	data3, err3 := os.ReadFile(dir + "/missing")
	mf:=0; if err3!=nil {mf=1}; fmt.Printf("bytes-missing %d %d\n", len(data3), mf)
}
