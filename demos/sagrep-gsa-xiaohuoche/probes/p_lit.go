package main

import "fmt"

func main() {
	fmt.Println(len("\x41"))
	fmt.Println(int("\x41"[0]))
	fmt.Println(len("\xff"))
	fmt.Println(len("é"))
	fmt.Println(len("\n"))
	fmt.Println(len("\t"))
	fmt.Println(len("\\"))
	fmt.Println(len("\""))
}
