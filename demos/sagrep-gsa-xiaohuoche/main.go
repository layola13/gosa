// sagrep (gsa end) — fixed-string grep over the gosla IO surface
// (IO unlock + ReadDir/stderr/Contains unlock, gosa main d7e9d40b).
// Supports -r -n -i -c -l -F, --files, `--`, files or stdin
// (`-` = stdin), binary detection, GNU grep exit codes 0/1/2.
// Errors and the binary-match message go to stderr. Recursion is an
// explicit stack over os.ReadDir (filepath.Walk callbacks cannot be
// lowered). The scan is a strings.Index (Horspool) loop over the
// whole text, jumping past each matched line end; -i searches a
// lower-view of the text (fold-index, no lowered copy, 53716).
// Binary detection is
// strings.Index(text, string([]byte{0})) on the converted text (50710
// profiling: bytes.IndexByte lowers to an emitted Vec byte loop,
// ~25% of the low cell; native index_of NUL scan is ~4x cheaper).
// Print path (50426): matching lines are collected as strings
// during the scan (prefix built by concat, not fmt.Printf) and
// written in concat16 batches; per-line WriteString/Printf was
// 1.33/5.2us per line. Walk-back to line start stays a byte
// loop (bench shape ~1 check; mid-line needle ~47ns/byte).
// Remaining gaps (recorded in RESULT-SAGREP-GSA-170.md): empty argv
// elements are dropped by the sci args surface; in-tree file
// symlinks are searched and listed (grep -r / rg --files skip
// them; DirEntry exposes no kind, os.Stat is lstat, and
// os.Readlink is not wired, so they cannot be told from files;
// unreadable in-tree files are skipped silently);
// -i folding is ASCII-only (non-ASCII bytes compare exact). Helpers take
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
// message). text is the original content (printed and searched;
// under -i the needle Index runs on a lower-view of text, 53716:
// alias + conditional ToLower in this function so the emitter
// fuses it into fold-index and no lowered copy is materialised;
// newline/length uses read text directly, ASCII lowering
// preserves both). binary
// is precomputed by the caller with strings.Index(text, string([]byte{0}))
// (only when !flagC && !flagL). The scan jumps pos past each
// matched line end, so same-line matches are deduped by
// construction; line end is found with strings.Index("\n")
// instead of a byte walk (49743 profiling: walks +3.18s/100MB
// high, Index-call overhead ~3.6us). A needle containing a
// newline byte is not given GNU grep's multi-pattern semantics.
// itoa renders a non-negative int (strconv.Itoa is not wired).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := "0123456789"
	s := digits[:0]
	for n > 0 {
		d := n - (n/10)*10
		s = digits[d:d+1] + s
		n = n / 10
	}
	return s
}

func scanSource(text string, needle string, nameLines string, multi bool, flagN bool, flagC bool, flagL bool, binary bool, flagI bool) int {
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	parts := []string{}
	// 53794 high scan kernel: the plain shape (no -n, single
	// source) collects (start, end) int pairs instead of line
	// strings, and flushes as a slice chain over text, so the
	// emitter builds iovecs from the text buffer directly
	// (__gosla_write_slice_concat64) with no per-line str_slice
	// copy or Str append. -n/multi shapes keep parts (prefix
	// concat). A final line without newline keeps the parts
	// path (it needs the appended newline).
	se := []int{}
	prefix := nameLines + ":"
	pos := 0
	ln := 1
	lnPos := 0
	for {
		rel := strings.Index(search[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		if flagL || binary {
			break
		}
		nl := strings.Index(text[m:], "\n")
		end := len(text)
		if nl >= 0 {
			end = m + nl
		}
		if !flagC {
			start := strings.LastIndexByte(text[:m], 10) + 1
			if flagN {
				for lnPos < start {
					r2 := strings.Index(text[lnPos:], "\n")
					if r2 < 0 {
						lnPos = start
					} else if lnPos+r2 < start {
						ln = ln + 1
						lnPos = lnPos + r2 + 1
					} else {
						lnPos = start
					}
				}
				if multi {
					parts = append(parts, prefix+itoa(ln)+":"+text[start:end]+"\n")
				} else {
					parts = append(parts, itoa(ln)+":"+text[start:end]+"\n")
				}
			} else if multi {
				parts = append(parts, prefix+text[start:end]+"\n")
			} else if end < len(text) {
				se = append(se, start)
				se = append(se, end+1)
			} else {
				parts = append(parts, text[start:end]+"\n")
			}
		}
		// 52726 high print concat: flush every 64 parts as one
		// fused write-concat (emitter __gosla_write_concat64),
		// so the parts Vec stays small and one syscall carries
		// 64 lines; remainder flushes below in concat16 batches.
		if len(se) == 128 {
			os.Stdout.WriteString(text[se[0]:se[1]] + text[se[2]:se[3]] + text[se[4]:se[5]] + text[se[6]:se[7]] + text[se[8]:se[9]] + text[se[10]:se[11]] + text[se[12]:se[13]] + text[se[14]:se[15]] + text[se[16]:se[17]] + text[se[18]:se[19]] + text[se[20]:se[21]] + text[se[22]:se[23]] + text[se[24]:se[25]] + text[se[26]:se[27]] + text[se[28]:se[29]] + text[se[30]:se[31]] + text[se[32]:se[33]] + text[se[34]:se[35]] + text[se[36]:se[37]] + text[se[38]:se[39]] + text[se[40]:se[41]] + text[se[42]:se[43]] + text[se[44]:se[45]] + text[se[46]:se[47]] + text[se[48]:se[49]] + text[se[50]:se[51]] + text[se[52]:se[53]] + text[se[54]:se[55]] + text[se[56]:se[57]] + text[se[58]:se[59]] + text[se[60]:se[61]] + text[se[62]:se[63]] + text[se[64]:se[65]] + text[se[66]:se[67]] + text[se[68]:se[69]] + text[se[70]:se[71]] + text[se[72]:se[73]] + text[se[74]:se[75]] + text[se[76]:se[77]] + text[se[78]:se[79]] + text[se[80]:se[81]] + text[se[82]:se[83]] + text[se[84]:se[85]] + text[se[86]:se[87]] + text[se[88]:se[89]] + text[se[90]:se[91]] + text[se[92]:se[93]] + text[se[94]:se[95]] + text[se[96]:se[97]] + text[se[98]:se[99]] + text[se[100]:se[101]] + text[se[102]:se[103]] + text[se[104]:se[105]] + text[se[106]:se[107]] + text[se[108]:se[109]] + text[se[110]:se[111]] + text[se[112]:se[113]] + text[se[114]:se[115]] + text[se[116]:se[117]] + text[se[118]:se[119]] + text[se[120]:se[121]] + text[se[122]:se[123]] + text[se[124]:se[125]] + text[se[126]:se[127]])
			se = se[:0] // 54671: retained-cap clear, append pair -11ms/100MB high vs fresh Vec
		}
		if len(parts) == 64 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
			parts = []string{}// 53159/53354: pop-loop +14%, VEC_CLEAR retained-cap also slower than fresh Vec (append 1.24x), keep reset
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	// Plain-shape remainder flushes before parts: the only parts
	// entry in that shape is a final unterminated line, which
	// follows every se line in the source.
	si2 := 0
	for si2+32 <= len(se) {
		os.Stdout.WriteString(text[se[si2+0]:se[si2+1]] + text[se[si2+2]:se[si2+3]] + text[se[si2+4]:se[si2+5]] + text[se[si2+6]:se[si2+7]] + text[se[si2+8]:se[si2+9]] + text[se[si2+10]:se[si2+11]] + text[se[si2+12]:se[si2+13]] + text[se[si2+14]:se[si2+15]] + text[se[si2+16]:se[si2+17]] + text[se[si2+18]:se[si2+19]] + text[se[si2+20]:se[si2+21]] + text[se[si2+22]:se[si2+23]] + text[se[si2+24]:se[si2+25]] + text[se[si2+26]:se[si2+27]] + text[se[si2+28]:se[si2+29]] + text[se[si2+30]:se[si2+31]])
		si2 = si2 + 32
	}
	for si2+1 < len(se) {
		os.Stdout.WriteString(text[se[si2]:se[si2+1]])
		si2 = si2 + 2
	}
	mi := 0
	for mi+16 <= len(parts) {
		os.Stdout.WriteString(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < len(parts) {
		os.Stdout.WriteString(parts[mi])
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
	nulNeedle := string([]byte{0})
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
						txt := string(data)
						bin := false
						if needBinary {
							bin = strings.Index(txt, nulNeedle) >= 0
						}
						texts = append(texts, txt)
						binaries = append(binaries, bin)
					}
				}
				fi = fi + 1
			}
		}
		// --files lines batched like -c/-l (per-file Println
		// was ~10us/line, 52243).
		fparts := []string{}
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
						// List regular files only, by DirEntry
						// kind: symlinks (incl. dir/broken),
						// fifos and other non-regular entries
						// are skipped, unreadable regular
						// files list (rg --files parity).
						// The old readDirOK+ReadFile test read
						// every file in full (52243: 71% of
						// the --files cell).
						if entries[ei].Type().IsRegular() {
							fparts = append(fparts, path+"\n")
						}
					} else {
						data, ferr := os.ReadFile(path)
						if ferr == nil {
							names = append(names, path)
							txt := string(data)
							bin := false
							if needBinary {
								bin = strings.Index(txt, nulNeedle) >= 0
							}
							texts = append(texts, txt)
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
			fi2 := 0
			for fi2+16 <= len(fparts) {
				os.Stdout.WriteString(fparts[fi2] + fparts[fi2+1] + fparts[fi2+2] + fparts[fi2+3] + fparts[fi2+4] + fparts[fi2+5] + fparts[fi2+6] + fparts[fi2+7] + fparts[fi2+8] + fparts[fi2+9] + fparts[fi2+10] + fparts[fi2+11] + fparts[fi2+12] + fparts[fi2+13] + fparts[fi2+14] + fparts[fi2+15])
				fi2 = fi2 + 16
			}
			for fi2 < len(fparts) {
				os.Stdout.WriteString(fparts[fi2])
				fi2 = fi2 + 1
			}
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
		txt := string(data)
		bin := false
		if needBinary {
			bin = strings.Index(txt, nulNeedle) >= 0
		}
		texts = append(texts, txt)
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
					txt := string(data)
					bin := false
					if needBinary {
						bin = strings.Index(txt, nulNeedle) >= 0
					}
					texts = append(texts, txt)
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
						txt := string(data)
						bin := false
						if needBinary {
							bin = strings.Index(txt, nulNeedle) >= 0
						}
						texts = append(texts, txt)
						binaries = append(binaries, bin)
					}
				}
			}
			fi = fi + 1
		}
	}
	multi := flagR || len(fileIdxs) > 1
	anyMatch := false
	// -c/-l lines are batched like scanSource parts: per-file
	// fmt.Printf/Println dominated 5000-small -c (52143).
	cparts := []string{}
	si := 0
	for si < len(names) {
		r := scanSource(texts[si], needle, names[si], multi, flagN, flagC, flagL, binaries[si], flagI)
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
				cparts = append(cparts, names[si]+":"+itoa(count)+"\n")
			} else {
				cparts = append(cparts, itoa(count)+"\n")
			}
		}
		if flagL && count > 0 {
			if len(names[si]) == 0 {
				cparts = append(cparts, "(standard input)\n")
			} else {
				cparts = append(cparts, names[si]+"\n")
			}
		}
		si = si + 1
	}
	ci := 0
	for ci+16 <= len(cparts) {
		os.Stdout.WriteString(cparts[ci] + cparts[ci+1] + cparts[ci+2] + cparts[ci+3] + cparts[ci+4] + cparts[ci+5] + cparts[ci+6] + cparts[ci+7] + cparts[ci+8] + cparts[ci+9] + cparts[ci+10] + cparts[ci+11] + cparts[ci+12] + cparts[ci+13] + cparts[ci+14] + cparts[ci+15])
		ci = ci + 16
	}
	for ci < len(cparts) {
		os.Stdout.WriteString(cparts[ci])
		ci = ci + 1
	}
	if hadError {
		os.Exit(2)
	}
	if anyMatch {
		os.Exit(0)
	}
	os.Exit(1)
}
