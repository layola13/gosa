// sagrep minimal re-check (IO-unlock segment): fixed-string grep over
// the unlocked gosla surface only. Supports -n -i -c -l -F, files or
// stdin, GNU grep exit codes 0/1/2. Errors are reported on stdout
// (no os.Stderr surface yet) and binary files are printed as text
// (no binary detection) — both noted as remaining gaps. Everything is
// in main: slice-typed helper signatures are not yet supported.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func hasPrefix(s string, p string) bool {
	if len(s) < len(p) {
		return false
	}
	return s[:len(p)] == p
}

func main() {
	args := os.Args
	flagN := false
	flagI := false
	flagC := false
	flagL := false
	// Pattern and files are tracked by argv index: conditionally
	// moving a string loop variable (pattern = a / append(files, a)
	// in some branches only) fails the .sla build with UseAfterMove
	// (r15 minim), so `a` is only ever read here.
	patternIdx := -1
	fileIdxs := []int{}
	i := 1
	for i < len(args) {
		a := args[i]
		if patternIdx < 0 && hasPrefix(a, "-") && len(a) > 1 {
			j := 1
			for j < len(a) {
				ch := a[j]
				if ch == 110 { // n
					flagN = true
				} else if ch == 105 { // i
					flagI = true
				} else if ch == 99 { // c
					flagC = true
				} else if ch == 108 { // l
					flagL = true
				} else if ch == 70 { // F
					// fixed-string is the only mode
				} else {
					fmt.Println("sagrep: unknown option")
					os.Exit(2)
				}
				j = j + 1
			}
		} else if patternIdx < 0 {
			patternIdx = i
		} else {
			fileIdxs = append(fileIdxs, i)
		}
		i = i + 1
	}
	if patternIdx < 0 {
		fmt.Println("usage: sagrep [-niclF] pattern [file...]")
		os.Exit(2)
	}
	needle := args[patternIdx]
	if flagI {
		needle = strings.ToLower(needle)
	}
	// Gather sources first so the line loop exists once. names[k] is
	// the display name ("" for stdin), texts[k] the content.
	names := []string{}
	texts := []string{}
	hadError := false
	if len(fileIdxs) == 0 {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			os.Exit(2)
		}
		names = append(names, "")
		texts = append(texts, string(data))
	} else {
		fi := 0
		for fi < len(fileIdxs) {
			name := args[fileIdxs[fi]]
			data, err := os.ReadFile(name)
			if err != nil {
				fmt.Printf("sagrep: %s: No such file or directory\n", name)
				hadError = true
			} else {
				names = append(names, name)
				texts = append(texts, string(data))
			}
			fi = fi + 1
		}
	}
	multi := len(fileIdxs) > 1
	anyMatch := false
	si := 0
	for si < len(names) {
		name := names[si]
		text := texts[si]
		count := 0
		ln := 0
		start := 0
		pos := 0
		for pos <= len(text) {
			// ch is the byte at pos, or a newline sentinel at end
			// of text (indexing stays in bounds; gosla &&/|| are
			// eager, so no short-circuit guard).
			ch := 10
			if pos < len(text) {
				ch = int(text[pos])
			}
			if ch == 10 {
				if !(pos == len(text) && start == pos) {
					ln = ln + 1
					line := text[start:pos]
					matched := false
					if flagI {
						matched = strings.Contains(strings.ToLower(line), needle)
					} else {
						matched = strings.Contains(line, needle)
					}
					if matched {
						anyMatch = true
						count = count + 1
						if !flagC && !flagL {
							if multi && flagN {
								fmt.Printf("%s:%d:%s\n", name, ln, line)
							} else if multi {
								fmt.Printf("%s:%s\n", name, line)
							} else if flagN {
								fmt.Printf("%d:%s\n", ln, line)
							} else {
								fmt.Println(line)
							}
						}
					}
				}
				start = pos + 1
			}
			pos = pos + 1
		}
		if flagC {
			if multi {
				fmt.Printf("%s:%d\n", name, count)
			} else {
				fmt.Printf("%d\n", count)
			}
		}
		if flagL && count > 0 {
			if name == "" {
				fmt.Println("(standard input)")
			} else {
				fmt.Println(name)
			}
		}
		si = si + 1
	}
	if hadError {
		os.Exit(2)
	}
	if anyMatch {
		os.Exit(0)
	}
	os.Exit(1)
}
