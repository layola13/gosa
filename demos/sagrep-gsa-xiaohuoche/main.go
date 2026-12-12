// sagrep (gsa end) — fixed-string grep over the gosla IO surface
// (IO unlock + ReadDir/stderr/Contains unlock, gosa main d7e9d40b).
// Supports -r -n -i -c -l -F, --files, `--`, files or stdin
// (`-` = stdin), binary detection, GNU grep exit codes 0/1/2.
// Errors and the binary-match message go to stderr. Recursion is an
// explicit stack over os.ReadDir (filepath.Walk callbacks cannot be
// lowered). The scan is a strings.Index (Horspool) loop over the
// whole text; -i lowercases the text once with strings.ToLower.
// Remaining gaps (recorded in RESULT-SAGREP-GSA-170.md): empty argv
// elements are dropped by the sci args surface; in-tree file
// symlinks are searched and listed (grep -r / rg --files skip
// them; DirEntry exposes no kind, os.Stat is lstat, and
// os.Readlink is not wired, so they cannot be told from files;
// unreadable in-tree files are skipped silently);
// -i line printing assumes ASCII (ToLower is Unicode). Helpers take
// only scalar/string parameters: slice-typed helper signatures are
// not yet supported, and main is split to stay under the fn-size
// guard.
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

func errPath(name string, msg string) {
	fmt.Fprintf(os.Stderr, "sagrep: %s: %s\n", name, msg)
}

// statKind: 0 = absent (or broken symlink; os.Stat is lstat),
// 1 = directory, 2 = other (file or symlink).
func statKind(p string) int {
	info, err := os.Stat(p)
	if err != nil {
		return 0
	}
	if info.IsDir() {
		return 1
	}
	return 2
}

// readDirOK reports whether p can be listed as a directory;
// follows symlink-to-dir, fails on regular files.
func readDirOK(p string) bool {
	_, err := os.ReadDir(p)
	return err == nil
}

// scanSource searches one source, prints matching lines (unless
// -c/-l/binary), returns the matching-line count, negated when
// the source is binary with a match (caller prints the binary
// message; nested conditional consumption of a name parameter
// trips the SA checker with UseAfterMove). text is the original content (printed),
// hay the search text (lowercased copy under -i, else == text).
func scanSource(text string, hay string, needle string, nameLines string, multi bool, flagN bool, flagC bool, flagL bool) int {
	count := 0
	matchStarts := []int{}
	matchEnds := []int{}
	matchLns := []int{}
	pos := 0
	lastEnd := -1
	ln := 1
	lnPos := 0
	for {
		rel := strings.Index(hay[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		if m >= lastEnd {
			// Single-condition loops: && is eager in the
			// lowering, so hay[start-1] / hay[end] must not
			// be evaluated out of range.
			start := m
			for start > 0 {
				if hay[start-1] == 10 {
					break
				}
				start = start - 1
			}
			end := m
			for end < len(hay) {
				if hay[end] == 10 {
					break
				}
				end = end + 1
			}
			count = count + 1
			if !flagC && !flagL {
				if flagN {
					for lnPos < start {
						if hay[lnPos] == 10 {
							ln = ln + 1
						}
						lnPos = lnPos + 1
					}
					matchLns = append(matchLns, ln)
				}
				matchStarts = append(matchStarts, start)
				matchEnds = append(matchEnds, end)
			}
			lastEnd = end
			if flagL {
				break
			}
		}
		pos = m + 1
	}
	// Nested if: && is eager, and the NUL scan must not run
	// for -c/-l/no-match. The "\x00" literal does not lower to
	// a NUL byte; construct the needle at runtime.
	binary := false
	if count > 0 && !flagC && !flagL {
		binary = strings.Contains(hay, string([]byte{0}))
	}
	if binary {
		matchStarts = []int{}
	}
	mi := 0
	for mi < len(matchStarts) {
		st := matchStarts[mi]
		en := matchEnds[mi]
		if multi && flagN {
			fmt.Printf("%s:%d:%s\n", nameLines, matchLns[mi], text[st:en])
		} else if multi {
			fmt.Printf("%s:%s\n", nameLines, text[st:en])
		} else if flagN {
			fmt.Printf("%d:%s\n", matchLns[mi], text[st:en])
		} else if en < len(text) {
			os.Stdout.WriteString(text[st : en+1])
		} else {
			fmt.Println(text[st:en])
		}
		mi = mi + 1
	}
	if binary {
		return -count
	}
	return count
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
		if !endOpts && a == "--" {
			endOpts = true
		} else if patternIdx < 0 && !endOpts && a == "--files" {
			flagFiles = true
		} else if patternIdx < 0 && !flagFiles && !endOpts && hasPrefix(a, "-") && len(a) > 1 {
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
					fmt.Fprintln(os.Stderr, "sagrep: unsupported option")
					os.Exit(2)
				}
				j = j + 1
			}
		} else if patternIdx < 0 && !flagFiles {
			patternIdx = i
		} else {
			fileIdxs = append(fileIdxs, i)
		}
		i = i + 1
	}
	// os.Args[0] gives needle a Str-typed initial value; a
	// literal-declared string variable cannot be assigned a Str.
	needle := os.Args[0]
	if !flagFiles {
		if patternIdx < 0 {
			fmt.Fprintln(os.Stderr, "usage: sagrep [-rniclF] pattern [file...]")
			os.Exit(2)
		}
		needle = args[patternIdx]
		if len(needle) == 0 {
			fmt.Fprintln(os.Stderr, "sagrep: empty pattern")
			os.Exit(2)
		}
		if flagI {
			needle = strings.ToLower(needle)
		}
	}
	// Gather sources first so the scan exists once. names[k] is the
	// display name ("" for implicit stdin), texts[k] the content.
	names := []string{}
	texts := []string{}
	hadError := false
	stdinDone := false
	// Directory stack for -r / --files expansion. Slice
	// expressions on []string are not supported, so the stack
	// is an index pointer into a grow-only slice.
	stack := []string{}
	stackTop := 0
	if flagFiles || flagR {
		if len(fileIdxs) == 0 {
			stack = append(stack, ".")
			stackTop = stackTop + 1
		} else {
			fi := 0
			for fi < len(fileIdxs) {
				root := args[fileIdxs[fi]]
				kind := statKind(root)
				if kind == 0 {
					errPath(root, "No such file or directory")
					hadError = true
				} else if kind == 1 {
					stack = append(stack, root)
					stackTop = stackTop + 1
				} else if readDirOK(root) {
					// Symlink-to-dir root: follow it.
					stack = append(stack, root)
					stackTop = stackTop + 1
				} else if flagFiles {
					fmt.Println(root)
				} else {
					data, ferr := os.ReadFile(root)
					if ferr != nil {
						errPath(root, "Permission denied")
						hadError = true
					} else {
						names = append(names, root)
						texts = append(texts, string(data))
					}
				}
				fi = fi + 1
			}
		}
		// Expand directories depth-first. Entries arrive sorted.
		for stackTop > 0 {
			stackTop = stackTop - 1
			dir := stack[stackTop]
			entries, err := os.ReadDir(dir)
			if err != nil {
				errPath(dir, "Permission denied")
				hadError = true
			} else {
				subdirs := []string{}
				ei := 0
				for ei < len(entries) {
					// Join with a single slash; strip one
					// trailing slash from roots like
					// "link-root/". Root "." yields "./name".
					// Index the stack slot fresh: referencing
					// the outer `dir` binding inside this loop
					// is a LoopConditionalConsume refusal.
					base := stack[stackTop]
					if len(base) > 1 {
						if base[len(base)-1] == 47 {
							base = base[:len(base)-1]
						}
					}
					path := base + "/" + entries[ei].Name()
					if base == "/" {
						path = "/" + entries[ei].Name()
					}
					if entries[ei].IsDir() {
						subdirs = append(subdirs, path)
					} else if flagFiles {
						// Skip symlinks: dir-symlinks list
						// as directories, broken symlinks
						// fail ReadFile (os.Stat is lstat
						// and os.Readlink is not wired, so
						// there is no direct symlink test;
						// unreadable files are skipped too).
						if !readDirOK(path) {
							data, ferr := os.ReadFile(path)
							_ = data
							if ferr == nil {
								fmt.Println(path)
							}
						}
					} else {
						data, ferr := os.ReadFile(path)
						if ferr == nil {
							names = append(names, path)
							texts = append(texts, string(data))
						}
						// ReadFile failure in recursion:
						// broken/dir symlink or unreadable
						// file; grep -r skips symlinks
						// silently, so skip silently.
					}
					ei = ei + 1
				}
				// Push subdirs reversed so they pop in sorted order.
				si2 := len(subdirs)
				for si2 > 0 {
					si2 = si2 - 1
					if stackTop < len(stack) {
						stack[stackTop] = subdirs[si2]
					} else {
						stack = append(stack, subdirs[si2])
					}
					stackTop = stackTop + 1
				}
			}
		}
		if flagFiles {
			if hadError {
				os.Exit(2)
			}
			os.Exit(0)
		}
	} else if len(fileIdxs) == 0 {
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
				kind := statKind(name)
				if kind == 0 {
					errPath(name, "No such file or directory")
					hadError = true
				} else if kind == 1 {
					errPath(name, "Is a directory")
					hadError = true
				} else {
					data, ferr := os.ReadFile(name)
					if ferr != nil {
						if readDirOK(name) {
							errPath(name, "Is a directory")
						} else {
							errPath(name, "Permission denied")
						}
						hadError = true
					} else {
						names = append(names, name)
						texts = append(texts, string(data))
					}
				}
			}
			fi = fi + 1
		}
	}
	multi := flagR || len(fileIdxs) > 1
	anyMatch := false
	si := 0
	for si < len(names) {
		hay := texts[si]
		if flagI {
			hay = strings.ToLower(texts[si])
		}
		r := scanSource(texts[si], hay, needle, names[si], multi, flagN, flagC, flagL)
		count := r
		if r < 0 {
			count = -r
			if len(names[si]) == 0 {
				fmt.Fprintln(os.Stderr, "Binary file (standard input) matches")
			} else {
				fmt.Fprintf(os.Stderr, "Binary file %s matches\n", names[si])
			}
		}
		if count > 0 {
			anyMatch = true
		}
		if flagC {
			if multi {
				fmt.Printf("%s:%d\n", names[si], count)
			} else {
				fmt.Printf("%d\n", count)
			}
		}
		if flagL && count > 0 {
			if len(names[si]) == 0 {
				fmt.Println("(standard input)")
			} else {
				fmt.Println(names[si])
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
