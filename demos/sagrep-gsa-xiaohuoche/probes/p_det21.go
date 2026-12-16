package main

// det21 gosla-side walk pricing (Muse 56246): layered tree
// walk mirroring sagrep main.go expansion (explicit stack,
// subdirs reversed, prefix hoist). Modes add one layer each:
// readdir (ReadDir + len), names (+Name len), kind
// (+IsDir/Type), path (+prefix concat), collect (+append
// paths), read (+ReadFile regular), full (+string + NUL
// Index, the main.go collect shape).
import (
	"fmt"
	"os"
	"strings"
)

func walk(mode string, root string) int {
	total := 0
	stack := []string{root}
	stackTop := 1
	paths := []string{}
	nul := string([]byte{0})
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		entries, err := os.ReadDir(dir)
		if err != nil {
			total = total + 1
		} else {
			total = total + len(entries)
			if mode != "readdir" {
				prefix := dir + "/"
				subdirs := []string{}
				ei := 0
				for ei < len(entries) {
					if mode == "names" {
						total = total + len(entries[ei].Name())
						if entries[ei].IsDir() {
							subdirs = append(subdirs, prefix+entries[ei].Name())
						}
					} else if entries[ei].IsDir() {
						subdirs = append(subdirs, prefix+entries[ei].Name())
					} else if mode == "kind" {
						if entries[ei].Type().IsRegular() {
							total = total + 1
						}
					} else {
						path := prefix + entries[ei].Name()
						if mode == "files" || mode == "filesnp" {
							if entries[ei].Type().IsRegular() {
								paths = append(paths, path+"\n")
							}
						} else if mode == "path" {
							total = total + len(path)
						} else if mode == "collect" {
							paths = append(paths, path)
						} else if entries[ei].Type().IsRegular() {
							data, ferr := os.ReadFile(path)
							if ferr == nil {
								if mode == "read" {
									total = total + len(data)
								} else if mode == "readstr" {
									txt := string(data)
									total = total + len(txt)
								} else if mode == "readidx" {
									txt := string(data)
									if strings.Index(txt, nul) >= 0 {
										total = total + 1
									}
									total = total + len(txt)
								} else {
									txt := string(data)
									if strings.Index(txt, nul) >= 0 {
										total = total + 1
									}
									paths = append(paths, path)
									total = total + len(txt)
								}
							}
						}
					}
					ei = ei + 1
				}
				si := len(subdirs)
				for si > 0 {
					si = si - 1
					if stackTop < len(stack) {
						stack[stackTop] = subdirs[si]
					} else {
						stack = append(stack, subdirs[si])
					}
					stackTop = stackTop + 1
				}
			}
		}
	}
	if mode == "files" {
		fi := 0
		for fi+16 <= len(paths) {
			os.Stdout.WriteString(paths[fi] + paths[fi+1] + paths[fi+2] + paths[fi+3] + paths[fi+4] + paths[fi+5] + paths[fi+6] + paths[fi+7] + paths[fi+8] + paths[fi+9] + paths[fi+10] + paths[fi+11] + paths[fi+12] + paths[fi+13] + paths[fi+14] + paths[fi+15])
			fi = fi + 16
		}
		for fi < len(paths) {
			os.Stdout.WriteString(paths[fi])
			fi = fi + 1
		}
	}
	return total + len(paths)
}

func main() {
	mode := os.Args[1]
	if mode == "empty" {
		fmt.Println(0)
		return
	}
	fmt.Println(walk(mode, os.Args[2]))
}
