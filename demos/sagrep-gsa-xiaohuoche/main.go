// sagrep (gsa end) — fixed-string grep over the gosla IO surface
// (IO unlock + ReadDir/stderr/Contains unlock, gosa main d7e9d40b).
// Supports -r -n -i -c -l -F, --files, `--`, files or stdin
// (`-` = stdin), binary detection, GNU grep exit codes 0/1/2.
// Errors and the binary-match message go to stderr. Recursion is an
// explicit stack over os.ReadDir (filepath.Walk callbacks cannot be
// lowered). The scan is a strings.Index (Horspool) loop over the
// whole text, jumping past each matched line end; -i lowercases
// the text once with strings.ToLower. Binary detection is
// bytes.IndexByte over the retained []byte (49743 profiling:
// strings.Contains NUL scan 18MB/s vs bytes.IndexByte 180MB/s;
// ReadFile/ToLower/str_concat costs are emitter-surface, recorded
// in RESULT-SAGREP-GSA-170.md).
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
	"bytes"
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
// message). text is the original content (printed), hay the
// search text (lowercased copy under -i, else == text). binary
// is precomputed by the caller with bytes.IndexByte over the
// retained []byte (only when !flagC && !flagL; []byte helper
// parameters are not supported). The scan jumps pos past each
// matched line end, so same-line matches are deduped by
// construction; line end is found with strings.Index("\n")
// instead of a byte walk (49743 profiling: walks +3.18s/100MB
// high, Index-call overhead ~3.6us). A needle containing a
// newline byte is not given GNU grep's multi-pattern semantics.
func scanSource(text string, hay string, needle string, nameLines string, multi bool, flagN bool, flagC bool, flagL bool, binary bool) int {
	count := 0
	matchStarts := []int{}
	matchEnds := []int{}
	matchLns := []int{}
	pos := 0
	ln := 1
	lnPos := 0
	for {
		rel := strings.Index(hay[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		if flagL || binary {
			break
		}
		nl := strings.Index(hay[m:], "\n")
		end := len(hay)
		if nl >= 0 {
			end = m + nl
		}
		if !flagC {
			// Single-condition loop: && is eager in the
			// lowering, so hay[start-1] must not be
			// evaluated out of range.
			start := m
			for start > 0 {
				if hay[start-1] == 10 {
					break
				}
				start = start - 1
			}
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
		if nl < 0 {
			break
		}
		pos = end + 1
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
	if binary && count > 0 {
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
	needBinary := !flagC && !flagL
	// Gather sources first so the scan exists once. names[k] is the
	// display name ("" for implicit stdin), texts[k] the content.
	names := []string{}
	texts := []string{}
	binaries := []bool{}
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
						bin := false
						if needBinary {
							bin = bytes.IndexByte(data, 0) >= 0
						}
						binaries = append(binaries, bin)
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
				// Hoist the path prefix: one concat per
				// entry instead of nested concat (49743
				// profiling: nested str_concat ~172us/op,
				// single ~44us/op on locals). Strip one
				// trailing slash from roots like
				// "link-root/". Root "." yields "./name".
				prefix := dir + "/"
				if len(dir) > 1 {
					if dir[len(dir)-1] == 47 {
						prefix = dir[:len(dir)-1] + "/"
					}
				}
				if dir == "/" {
					prefix = "/"
				}
				subdirs := []string{}
				ei := 0
				for ei < len(entries) {
					path := prefix + entries[ei].Name()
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
							bin := false
							if needBinary {
								bin = bytes.IndexByte(data, 0) >= 0
							}
							binaries = append(binaries, bin)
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
		bin := false
		if needBinary {
			bin = bytes.IndexByte(data, 0) >= 0
		}
		binaries = append(binaries, bin)
	} else {
		fi := 0
		for fi < len(fileIdxs) {
			name := args[fileIdxs[fi]]
			if name == "-" {
				if stdinDone {
					names = append(names, "(standard input)")
					texts = append(texts, "")
					binaries = append(binaries, false)
				} else {
					data, err := io.ReadAll(os.Stdin)
					if err != nil {
						os.Exit(2)
					}
					stdinDone = true
					names = append(names, "(standard input)")
					texts = append(texts, string(data))
					bin := false
					if needBinary {
						bin = bytes.IndexByte(data, 0) >= 0
					}
					binaries = append(binaries, bin)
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
						bin := false
						if needBinary {
							bin = bytes.IndexByte(data, 0) >= 0
						}
						binaries = append(binaries, bin)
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
		r := scanSource(texts[si], hay, needle, names[si], multi, flagN, flagC, flagL, binaries[si])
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
