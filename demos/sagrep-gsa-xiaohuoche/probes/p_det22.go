package main

// det22 gosla-side -r pricing (Muse 56652): layered tree
// walk mirroring sagrep main.go expansion. Each per-file
// shape is its own helper so the ReadFile variable occurs
// exactly twice (def + one string(data)) and the emitter
// view fusion (51999/55661) applies as in main.go; a
// branched single-function probe measured the copying
// path instead (gather-sci 180ms vs sagrep -r whole
// 103ms, first det22 run).
// Modes: collect (paths append), read (+ReadFile len),
// readstr (+string(data)), nul (+NUL Index), gather
// (main.go collect shape: names/texts/binaries appends),
// stream1 (read + first needle Index, no store),
// streamc (read + count matching lines loop),
// streamfull (read + NUL + scanMulti parts shape, no
// write), gatherfull (gather, then scanMulti parts shape
// over stored texts, no write).
// Big-file modes (argv2 = file): bigread, bignul,
// bigscan1, bigscanc.
import (
	"fmt"
	"os"
	"strings"
)

func scanCount(text string, needle string) int {
	count := 0
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		count = count + 1
		m := pos + rel
		nl := strings.Index(text[m:], "\n")
		if nl < 0 {
			break
		}
		pos = m + nl + 1
	}
	return count
}

// scanParts mirrors scanMulti minus the write flush:
// prefix concat is done by caller, parts appends with
// retained slots after 64, tail slice incl newline.
func scanParts(text string, needle string, prefix string) int {
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		nl := strings.Index(text[m:], "\n")
		end := len(text)
		if nl >= 0 {
			end = m + nl
		}
		start := strings.LastIndexByte(text[:m], 10) + 1
		tail := text[start:end]
		if end < len(text) {
			tail = text[start : end+1]
		} else {
			tail = text[start:end] + "\n"
		}
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = tail
		} else {
			parts = append(parts, tail)
		}
		pn = pn + 1
		if pn == 64 {
			pn = 0
			pfull = 1
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	return count + pn
}

func fRead(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return len(data)
}

func fReadStr(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	return len(txt)
}

func fNul(path string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return len(txt) + 1
	}
	return len(txt)
}

func fStream1(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, needle) >= 0 {
		return 1
	}
	return 0
}

func fStreamC(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	return scanCount(txt, needle)
}

func fStreamFull(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return 1
	}
	return scanParts(txt, needle, path+":")
}

func fGather(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	txt := string(data)
	return txt
}

func walk(mode string, root string, needle string) int {
	total := 0
	stack := []string{root}
	stackTop := 1
	paths := []string{}
	texts := []string{}
	binaries := []bool{}
	nul := string([]byte{0})
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		entries, err := os.ReadDir(dir)
		if err != nil {
			total = total + 1
		} else {
			prefix := dir + "/"
			subdirs := []string{}
			ei := 0
			for ei < len(entries) {
				if entries[ei].IsDir() {
					subdirs = append(subdirs, prefix+entries[ei].Name())
				} else if mode == "collect" {
					paths = append(paths, prefix+entries[ei].Name())
				} else if entries[ei].Type().IsRegular() {
					path := prefix + entries[ei].Name()
					if mode == "read" {
						total = total + fRead(path)
					} else if mode == "readstr" {
						total = total + fReadStr(path)
					} else if mode == "nul" {
						total = total + fNul(path, nul)
					} else if mode == "gather" || mode == "gatherfull" {
						txt := fGather(path)
						bin := strings.Index(txt, nul) >= 0
						paths = append(paths, path)
						texts = append(texts, txt)
						binaries = append(binaries, bin)
					} else if mode == "stream1" {
						total = total + fStream1(path, needle)
					} else if mode == "streamc" {
						total = total + fStreamC(path, needle)
					} else if mode == "streamfull" {
						total = total + fStreamFull(path, needle, nul)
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
	if mode == "gatherfull" {
		si := 0
		for si < len(paths) {
			if binaries[si] {
				total = total + 1
			} else {
				total = total + scanParts(texts[si], needle, paths[si]+":")
			}
			si = si + 1
		}
	}
	return total + len(paths) + len(texts)
}

func bigRead(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return len(txt)
}

func bigNul(path string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return strings.Index(txt, nul) + len(txt)
}

func bigScan1(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return strings.Index(txt, needle)
}

func bigScanC(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return scanCount(txt, needle)
}

func main() {
	mode := os.Args[1]
	if mode == "empty" {
		fmt.Println(0)
		return
	}
	needle := os.Args[3]
	nul := string([]byte{0})
	if mode == "bigread" {
		fmt.Println(bigRead(os.Args[2]))
		return
	}
	if mode == "bignul" {
		fmt.Println(bigNul(os.Args[2], nul))
		return
	}
	if mode == "bigscan1" {
		fmt.Println(bigScan1(os.Args[2], needle))
		return
	}
	if mode == "bigscanc" {
		fmt.Println(bigScanC(os.Args[2], needle))
		return
	}
	fmt.Println(walk(mode, os.Args[2], needle))
}
