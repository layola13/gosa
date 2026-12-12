// sagrep (gsa end) — fixed-string grep over the gosla IO-unlock surface.
// Supports -n -i -c -l -F, `--`, files or stdin (`-` = stdin), binary
// detection, GNU grep exit codes 0/1/2. Remaining gaps (emitter surface,
// recorded in RESULT-SAGREP-GSA-170.md): error/binary messages go to
// stdout (no os.Stderr surface yet), -r/--files refused loudly (no
// directory-listing surface), directory-as-file reports the same message
// as a missing file (no os.Stat / error-text surface). Everything is in
// main: slice-typed helper signatures are not yet supported. The scan is
// a single byte pass with a KMP state machine (strings.Contains/ToLower
// per line measured far slower on the 49311 bench corpora).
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
	flagR := false
	flagFiles := false
	endOpts := false
	// Pattern and files are tracked by argv index: conditionally
	// moving a string loop variable fails the .sla build with
	// UseAfterMove (r15 minim), so `a` is only ever read here.
	patternIdx := -1
	fileIdxs := []int{}
	i := 1
	for i < len(args) {
		a := args[i]
		if patternIdx < 0 && !endOpts && a == "--" {
			endOpts = true
		} else if patternIdx < 0 && !endOpts && a == "--files" {
			flagFiles = true
		} else if patternIdx < 0 && !endOpts && hasPrefix(a, "-") && len(a) > 1 {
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
				} else if ch == 114 { // r
					flagR = true
				} else {
					fmt.Println("sagrep: unsupported option")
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
	if flagR || flagFiles {
		fmt.Println("sagrep: -r/--files not yet supported (no directory listing surface)")
		os.Exit(2)
	}
	if patternIdx < 0 {
		fmt.Println("usage: sagrep [-niclF] pattern [file...]")
		os.Exit(2)
	}
	needle := args[patternIdx]
	if len(needle) == 0 {
		fmt.Println("sagrep: empty pattern")
		os.Exit(2)
	}
	if flagI {
		needle = strings.ToLower(needle)
	}
	// KMP failure table for the needle.
	pi := []int{}
	pi = append(pi, 0)
	k := 0
	ni := 1
	for ni < len(needle) {
		for k > 0 && needle[ni] != needle[k] {
			k = pi[k-1]
		}
		if needle[ni] == needle[k] {
			k = k + 1
		}
		pi = append(pi, k)
		ni = ni + 1
	}
	// Gather sources first so the scan exists once. names[k] is the
	// display name ("" for implicit stdin), texts[k] the content.
	names := []string{}
	texts := []string{}
	hadError := false
	stdinDone := false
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
			if name == "-" {
				if stdinDone {
					names = append(names, "(standard input)")
					texts = append(texts, "")
				} else {
					data, err := io.ReadAll(os.Stdin)
					if err != nil {
						os.Exit(2)
					}
					stdinDone = true
					names = append(names, "(standard input)")
					texts = append(texts, string(data))
				}
			} else {
				data, err := os.ReadFile(name)
				if err != nil {
					fmt.Printf("sagrep: %s: No such file or directory\n", name)
					hadError = true
				} else {
					names = append(names, name)
					texts = append(texts, string(data))
				}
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
		state := 0
		lineMatch := false
		sawNul := false
		matchStarts := []int{}
		matchEnds := []int{}
		matchLns := []int{}
		pos := 0
		for pos < len(text) {
			ch := int(text[pos])
			if ch == 10 {
				ln = ln + 1
				if lineMatch {
					count = count + 1
					matchStarts = append(matchStarts, start)
					matchEnds = append(matchEnds, pos)
					matchLns = append(matchLns, ln)
				}
				lineMatch = false
				state = 0
				start = pos + 1
			} else {
				if ch == 0 {
					sawNul = true
				}
				fch := ch
				if flagI && fch >= 65 && fch <= 90 {
					fch = fch + 32
				}
				for state > 0 && fch != int(needle[state]) {
					state = pi[state-1]
				}
				if fch == int(needle[state]) {
					state = state + 1
					if state == len(needle) {
						lineMatch = true
						state = pi[state-1]
					}
				}
			}
			pos = pos + 1
		}
		if start < len(text) {
			ln = ln + 1
			if lineMatch {
				count = count + 1
				matchStarts = append(matchStarts, start)
				matchEnds = append(matchEnds, len(text))
				matchLns = append(matchLns, ln)
			}
		}
		if count > 0 {
			anyMatch = true
		}
		if sawNul && count > 0 && !flagC && !flagL {
			if len(name) == 0 {
				fmt.Println("Binary file (standard input) matches")
			} else {
				fmt.Printf("Binary file %s matches\n", name)
			}
		} else if !flagC && !flagL {
			mi := 0
			for mi < len(matchStarts) {
				line := text[matchStarts[mi]:matchEnds[mi]]
				if multi && flagN {
					fmt.Printf("%s:%d:%s\n", name, matchLns[mi], line)
				} else if multi {
					fmt.Printf("%s:%s\n", name, line)
				} else if flagN {
					fmt.Printf("%d:%s\n", matchLns[mi], line)
				} else {
					fmt.Println(line)
				}
				mi = mi + 1
			}
		}
		if flagC {
			if multi {
				fmt.Printf("%s:%d\n", name, count)
			} else {
				fmt.Printf("%d\n", count)
			}
		}
		if flagL && count > 0 {
			if len(name) == 0 {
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
