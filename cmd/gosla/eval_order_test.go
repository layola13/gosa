package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestIncDecAndStructOrderOracle pins the F1/F2 evaluation-order fixes
// (task 170, Muse DM 47454): an IncDec target evaluates each index once,
// and a reordered keyed struct literal evaluates its field values in
// source order. Each case compares the built program's stdout with the
// Go oracle and checks the emitted SLA contains the binding fragments
// in order.
func TestIncDecAndStructOrderOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		wantInSLA []string // Fragments required in this order, not a generated golden.
	}{
		{
			name: "incdec_index_evaluates_once",
			source: goPrintProgram + `
func marker(n int) int { fmt.Println(n); return n }
func main() {
	a := [3]int{10, 20, 30}
	a[marker(1)]++
	fmt.Println(a[1])
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "a[__t1] = a[__t1] + 1;"},
		},
		{
			name: "incdec_index_decrements_once",
			source: goPrintProgram + `
func marker(n int) int { fmt.Println(n); return n }
func main() {
	a := [3]int{10, 20, 30}
	a[marker(1)]--
	fmt.Println(a[1])
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "a[__t1] = a[__t1] - 1;"},
		},
		{
			name: "incdec_slice_index_evaluates_once",
			source: goPrintProgram + `
func marker(n int) int { fmt.Println(n); return n }
func main() {
	s := []int{10, 20, 30}
	s[marker(1)]++
	fmt.Println(s[1])
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "s[__t1] = s[__t1] + 1;"},
		},
		{
			name: "incdec_map_index_evaluates_once",
			source: goPrintProgram + `
func marker(n int) int { fmt.Println(n); return n }
func main() {
	m := make(map[int]int)
	m[1] = 20
	m[marker(1)]++
	fmt.Println(m[1])
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "m.insert(__t1, m.get(__t1).copied().unwrap_or_default() + 1);"},
		},
		{
			name: "incdec_selector_on_index_evaluates_once",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func marker(n int) int { fmt.Println(n); return n }
func main() {
	a := [2]T{{A: 1, B: 2}, {A: 3, B: 4}}
	a[marker(1)].B++
	fmt.Println(a[1].B)
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "a[__t1].b = a[__t1].b + 1;"},
		},
		{
			name: "incdec_nested_index_evaluates_once",
			source: goPrintProgram + `
func marker(n int) int { fmt.Println(n); return n }
func main() {
	a := [2][2]int{{10, 20}, {30, 40}}
	b := [2]int{1, 0}
	a[b[marker(1)]][0]++
	fmt.Println(a[0][0])
}
`,
			wantInSLA: []string{"let __t1 = b[marker(1)];", "a[__t1][0] = a[__t1][0] + 1;"},
		},
		{
			name: "struct_keyed_fields_keep_source_order",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func marker(n int) int { fmt.Println(n); return n }
func main() {
	t := T{B: marker(2), A: marker(1)}
	fmt.Println(t.A)
	fmt.Println(t.B)
}
`,
			wantInSLA: []string{"let __t1 = marker(2);", "let __t2 = marker(1);", "let t = T { a: __t2, b: __t1 };"},
		},
		{
			name: "struct_keyed_three_fields_keep_source_order",
			source: goPrintProgram + `
type T struct {
	A int
	B int
	C int
}
func marker(n int) int { fmt.Println(n); return n }
func main() {
	t := T{C: marker(3), A: marker(1), B: marker(2)}
	fmt.Println(t.A)
	fmt.Println(t.B)
	fmt.Println(t.C)
}
`,
			wantInSLA: []string{"let __t1 = marker(3);", "let __t2 = marker(1);", "let __t3 = marker(2);", "let t = T { a: __t2, b: __t3, c: __t1 };"},
		},
		{
			name: "struct_keyed_in_order_needs_no_bind",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func marker(n int) int { fmt.Println(n); return n }
func main() {
	t := T{A: marker(1), B: marker(2)}
	fmt.Println(t.A)
	fmt.Println(t.B)
}
`,
			wantInSLA: []string{"let t = T { a: marker(1), b: marker(2) };"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			oracle := goOracle(t, dir, path)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) { checkNativeOracle(t, dir, oracle) })
		})
	}
}

// runCmdIO runs exe with args/stdin in dir, returning stdout and the
// process exit code (IO-unlock tests need argv, stdin and exit codes,
// which the plain oracle harness does not carry).
func runCmdIO(t *testing.T, dir, exe string, args []string, stdin string) ([]byte, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return stdout.Bytes(), ee.ExitCode()
	}
	t.Fatalf("%s %v: %v\nstdout: %s\nstderr: %s", exe, args, err, &stdout, &stderr)
	return nil, -1
}

func goOracleIO(t *testing.T, dir, source string, args []string, stdin string) ([]byte, int) {
	t.Helper()
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if runtime.GOOS == "windows" {
		goBin += ".exe"
	}
	// Build first, then run the binary: `go run` masks the program's
	// exit code (any nonzero exit becomes rc=1 with "exit status N")
	// and treats a trailing .go argument as another source file.
	oracle := filepath.Join(dir, "oracle-prog")
	if out, rc := runCmdIO(t, dir, goBin, []string{"build", "-o", oracle, source}, ""); rc != 0 {
		t.Fatalf("go build oracle: rc=%d out=%q", rc, out)
	}
	return runCmdIO(t, dir, oracle, args, stdin)
}

// nativeIO mirrors checkNativeOracle, then runs the built program with
// args/stdin and returns stdout and the exit code.
func nativeIO(t *testing.T, dir string, args []string, stdin string) ([]byte, int) {
	t.Helper()
	if os.Getenv("GOSLA_NATIVE") != "1" {
		t.Skip("set GOSLA_NATIVE=1 with matching sla, sa and native link tools on PATH")
	}
	checkCommand(t, dir, "sla", "check", "main.sla")
	checkCommand(t, dir, "sla", "build", "main.sla", "--out", "main.sa")
	checkCommand(t, dir, "sa", "check", "main.sa")
	exe := "program"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	checkCommand(t, dir, "sa", "build-exe", "main.sa", "--no-incremental", "-o", exe)
	return runCmdIO(t, dir, filepath.Join(dir, exe), args, stdin)
}

// TestIOUnlockOracle pins the gosla IO-surface unlock (task 170, Muse DM
// 49053): os.Args (len/index/range, unicode + JSON-escape args),
// strings/bytes selectors, os.ReadFile / io.ReadAll(os.Stdin) /
// strconv.Atoi with (T, error), and os.Exit codes. Each case compares
// the built program's stdout AND exit code with the Go oracle run with
// the same argv/stdin.
func TestIOUnlockOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		args      []string
		stdin     string
		wantInSLA []string
	}{
		{
			name:   "args_len_index",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { args := os.Args; fmt.Println(len(args)); fmt.Println(args[1]); fmt.Println(args[2]) }\n",
			args:   []string{"hello", "b c"},
			wantInSLA: []string{
				"let args = __gosla_os_args();",
				"fn __gosla_os_args() -> Vec<Str> {",
				"sa_env_args_json()",
			},
		},
		{
			name:   "args_range",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { args := os.Args; for i, a := range args { if i == 1 { fmt.Println(a) } } }\n",
			args:   []string{"first", "second"},
			wantInSLA: []string{
				"let args = __gosla_os_args();",
			},
		},
		{
			name:   "args_range_direct",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { for i, a := range os.Args { if i == 2 { fmt.Println(a) } } }\n",
			args:   []string{"one", "two"},
			wantInSLA: []string{
				"__gosla_os_args();",
			},
		},
		{
			name:   "args_unicode_escapes",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { args := os.Args; fmt.Println(args[1]); fmt.Println(args[2]); fmt.Println(args[3]); fmt.Println(args[4]); fmt.Println(args[5]) }\n",
			args:   []string{"héllo", "a\"b", "back\\slash", "x\x01y", "😀"},
			wantInSLA: []string{
				"__gosla_os_args()",
			},
		},
		{
			name:   "strings_helpers",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { fmt.Println(strings.Contains(\"hello\", \"ell\")); fmt.Println(strings.ToLower(\"AbC\")); fmt.Println(strings.Index(\"hello\", \"l\")) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
				"__gosla_str_to_lower(",
				// 1-byte literal needle inlines index_byte (54671)
				"sa_string_index_byte(",
			},
		},
		{
			name:   "strings_edges",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { fmt.Println(strings.Contains(\"hello\", \"\")); fmt.Println(strings.Contains(\"\", \"x\")); fmt.Println(strings.Index(\"hello\", \"z\")); fmt.Println(strings.Index(\"\", \"\")); fmt.Println(strings.ToLower(\"ABC-XYZ\")) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
				"sa_string_index_rel(",
				"fn __gosla_str_to_lower",
			},
		},
		{
			name:   "bytes_helpers",
			source: "package main\nimport (\"bytes\"; \"fmt\")\nfunc main() { fmt.Println(bytes.Contains([]byte{0, 65, 0}, []byte{65})); fmt.Println(bytes.IndexByte([]byte{0, 65}, 0)) }\n",
			wantInSLA: []string{
				"__gosla_bytes_contains(",
				"__gosla_bytes_index_byte(",
			},
		},
		{
			name:   "bytes_edges",
			source: "package main\nimport (\"bytes\"; \"fmt\")\nfunc main() { fmt.Println(bytes.Contains([]byte{1, 2, 3}, []byte{})); fmt.Println(bytes.IndexByte([]byte{1, 2, 3}, 9)); fmt.Println(bytes.Contains([]byte{}, []byte{1})) }\n",
			wantInSLA: []string{
				"fn __gosla_bytes_contains",
				"fn __gosla_bytes_index_byte",
			},
		},
		{
			name:   "readfile_ok",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { b, err := os.ReadFile(\"main.go\"); if err != nil { fmt.Println(\"err\"); return }; fmt.Println(len(b)) }\n",
			wantInSLA: []string{
				"Result<u64, i32>",
				"sa_fs_read_file(",
			},
		},
		{
			name:   "readfile_missing",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { b, err := os.ReadFile(\"nope.txt\"); if err != nil { fmt.Println(\"missing\") }; fmt.Println(len(b)) }\n",
			wantInSLA: []string{
				"sa_fs_read_file(",
			},
		},
		{
			name:   "readfile_discard",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { b, _ := os.ReadFile(\"main.go\"); fmt.Println(len(b)) }\n",
			wantInSLA: []string{
				"sa_fs_read_file(",
			},
		},
		{
			name:   "readfile_assign",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { b, _ := os.ReadFile(\"main.go\"); fmt.Println(len(b)); b, _ = os.ReadFile(\"main.go\"); fmt.Println(len(b)) }\n",
			wantInSLA: []string{
				"sa_fs_read_file(",
			},
		},
		{
			name:   "stdin_readall",
			source: "package main\nimport (\"fmt\"; \"io\"; \"os\")\nfunc main() { b, _ := io.ReadAll(os.Stdin); fmt.Println(len(b)) }\n",
			stdin:  "a\r\nb",
			wantInSLA: []string{
				"sa_io_stdin();",
				"sa_io_read(",
			},
		},
		{
			name:   "stdin_readall_err",
			source: "package main\nimport (\"fmt\"; \"io\"; \"os\")\nfunc main() { data, err := io.ReadAll(os.Stdin); if err == nil { fmt.Println(len(data)) } }\n",
			stdin:  "xyz",
			wantInSLA: []string{
				"sa_io_read(",
			},
		},
		{
			name:   "atoi_ok",
			source: "package main\nimport (\"fmt\"; \"strconv\")\nfunc main() { n, err := strconv.Atoi(\"42\"); if err == nil { fmt.Println(n) } }\n",
			wantInSLA: []string{
				"str_len(",
				"9223372036854775807",
			},
		},
		{
			name:   "atoi_neg",
			source: "package main\nimport (\"fmt\"; \"strconv\")\nfunc main() { n, err := strconv.Atoi(\"-17\"); if err == nil { fmt.Println(n) } }\n",
			wantInSLA: []string{
				"str_len(",
			},
		},
		{
			name:   "atoi_bad",
			source: "package main\nimport (\"fmt\"; \"strconv\")\nfunc main() { n, err := strconv.Atoi(\"4x\"); if err != nil { fmt.Println(\"bad\") }; fmt.Println(n) }\n",
			wantInSLA: []string{
				"str_len(",
			},
		},
		{
			name:   "atoi_range",
			source: "package main\nimport (\"fmt\"; \"strconv\")\nfunc main() { n, err := strconv.Atoi(\"99999999999999999999\"); if err != nil { fmt.Println(\"range\") }; fmt.Println(n) }\n",
			wantInSLA: []string{
				"9223372036854775807",
			},
		},
		{
			name:   "exit_code",
			source: "package main\nimport \"os\"\nfunc main() { os.Exit(3) }\n",
			wantInSLA: []string{
				"return (3 as i32);",
			},
		},
		{
			// Dead code after os.Exit is not emitted: emitting it
			// starts a basic block with no terminator and the .sa
			// codegen rejects it (FallthroughForbidden, r9 probe).
			name:   "exit_dead_code",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { os.Exit(1); fmt.Println(\"unreachable\") }\n",
			wantInSLA: []string{
				"return (1 as i32);",
			},
		},
		{
			// ReadFile inside a loop, path variable reused after the
			// call: the path temp must header-copy (a let-bind moves
			// the variable -> UseAfterMove) and the Result match in
			// a loop needs the result.sa macro import
			// (UndefinedMacro RESULT_NEW_OK otherwise). r11 probe.
			name:   "readfile_loop_reuse",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { names := []string{}; i := 1; for i < len(os.Args) { name := os.Args[i]; data, err := os.ReadFile(name); if err != nil { fmt.Printf(\"missing %s\\n\", name) } else { names = append(names, name); fmt.Printf(\"%s %d\\n\", name, len(data)) }; i = i + 1 }; fmt.Println(len(names)) }\n",
			args:   []string{"main.go", "nope.txt"},
			wantInSLA: []string{
				"@import \"sa_std/core/result/result.sa\"",
				"sa_fs_read_file(",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			wantOut, wantRC := goOracleIO(t, dir, path, tc.args, tc.stdin)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) {
				gotOut, gotRC := nativeIO(t, dir, tc.args, tc.stdin)
				if gotRC != wantRC {
					t.Errorf("native rc = %d, Go rc = %d", gotRC, wantRC)
				}
				if !bytes.Equal(gotOut, wantOut) {
					t.Errorf("native stdout = %q, Go stdout = %q", gotOut, wantOut)
				}
			})
		})
	}
}

// TestCompoundAssignFieldOrderOracle pins the item 1 fix (task 170,
// Muse DM 47561): compound assignment on a field (a[i].B += 1) used to
// emit the base text twice, evaluating the index twice. The target now
// goes through lvalueOnce, so a non-trivial base is bound once. Each
// case compares the built program's stdout with the Go oracle and checks
// the emitted SLA contains the binding fragments in order.
//
// Two-field structs throughout: a field store through an element of a
// single-field struct segfaults in the SLA runtime (SCI defect, found
// while verifying this item; see RESULT-GOSLA-ADJACENT-170.md), so a
// single-field T would fail the native leg for a reason unrelated to
// the emitter.
func TestCompoundAssignFieldOrderOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		wantInSLA []string // Fragments required in this order, not a generated golden.
	}{
		{
			name: "compound_field_array_index_evaluates_once",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func marker(n int) int { fmt.Println(n); return n }
func main() {
	a := [2]T{{A: 1, B: 0}, {A: 3, B: 20}}
	a[marker(1)].B += 1
	fmt.Println(a[1].B)
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "a[__t1].b = (a[__t1].b + 1);"},
		},
		{
			name: "compound_field_slice_index_evaluates_once",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func marker(n int) int { fmt.Println(n); return n }
func main() {
	s := []T{{A: 1, B: 0}, {A: 3, B: 20}}
	s[marker(1)].B += 1
	fmt.Println(s[1].B)
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "s[__t1].b = (s[__t1].b + 1);"},
		},
		{
			name: "compound_field_subtract_evaluates_once",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func marker(n int) int { fmt.Println(n); return n }
func main() {
	a := [2]T{{A: 1, B: 0}, {A: 3, B: 20}}
	a[marker(1)].B -= 1
	fmt.Println(a[1].B)
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "a[__t1].b = (a[__t1].b - 1);"},
		},
		{
			name: "compound_field_multiply_evaluates_once",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func marker(n int) int { fmt.Println(n); return n }
func main() {
	a := [2]T{{A: 1, B: 0}, {A: 3, B: 20}}
	a[marker(1)].B *= 2
	fmt.Println(a[1].B)
}
`,
			wantInSLA: []string{"let __t1 = marker(1);", "a[__t1].b = (a[__t1].b * 2);"},
		},
		{
			name: "compound_field_plain_var_needs_no_bind",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func main() {
	t := T{A: 1, B: 20}
	t.B += 1
	fmt.Println(t.B)
}
`,
			wantInSLA: []string{"t.b = (t.b + 1);"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			oracle := goOracle(t, dir, path)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) { checkNativeOracle(t, dir, oracle) })
		})
	}
}

// TestStarMapIncDecEmits pins the item 3 fix (task 170, Muse DM 47561):
// *m[k]++ was a positioned refusal; the pointer value is now bound to a
// type-annotated temp and dereferenced there. No Go oracle leg: the
// program is valid Go but panics (nil deref on the empty map), so
// `go run` exits nonzero. The native leg below checks build-exe
// succeeds and the run prints the marker exactly once before trapping,
// matching Go's stdout.
func TestStarMapIncDecEmits(t *testing.T) {
	source := goPrintProgram + `
func marker(n int) int { fmt.Println(n); return n }
func main() {
	m := make(map[int]*int)
	*m[marker(1)]++
	fmt.Println("done")
}
`
	dir := t.TempDir()
	path := writeSemanticInput(t, dir, "main.go", source)
	sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
	for _, fragment := range []string{
		"let __t1 = marker(1);",
		"let __t2: *i64 = m.get(__t1).copied().unwrap_or_default();",
		"(*__t2) = (*__t2) + 1;",
	} {
		if !strings.Contains(sla, fragment) {
			t.Errorf("missing %q in emitted SLA:\n%s", fragment, sla)
		}
	}
	t.Run("native", func(t *testing.T) {
		if os.Getenv("GOSLA_NATIVE") != "1" {
			t.Skip("set GOSLA_NATIVE=1 with matching sla, sa and native link tools on PATH")
		}
		checkCommand(t, dir, "sla", "check", "main.sla")
		checkCommand(t, dir, "sla", "build", "main.sla", "--out", "main.sa")
		checkCommand(t, dir, "sa", "check", "main.sa")
		exe := "program"
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		checkCommand(t, dir, "sa", "build-exe", "main.sa", "--no-incremental", "-o", exe)
		// The run traps on the nil deref (as Go does); only stdout
		// is compared, and the exit code is ignored.
		cmd := exec.Command(filepath.Join(dir, exe))
		out, _ := cmd.Output()
		if !bytes.Equal(out, []byte("1\n")) {
			t.Errorf("native stdout = %q, want %q (marker once, then trap)", out, "1\n")
		}
	})
}

// TestStarFieldIncDecOracle pins the G4 fix (task 170, Muse DM 48011):
// lvalueOnce emitted a bare `*p` for a dereferenced base, so `(*p).B++`
// became `*p.b = *p.b + 1;` — which SLA parses as `*(p.b)` and rejects
// with DereferenceNonPointer. The deref is now parenthesised:
// `(*p).b = (*p).b + 1;` (proven at runtime via Box in the
// determination segment, s07/s10). The fns are decl-only (no live *T
// source exists until G1 lands), so the native leg runs main printing
// "done" while the fragment checks pin the emitted form; the old wrong
// form must be absent.
func TestStarFieldIncDecOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		wantInSLA []string // Fragments required in this order.
		notInSLA  []string // Old wrong forms that must be absent.
	}{
		{
			name: "star_field_incdec_parenthesised",
			source: goPrintProgram + `
type T struct {
	B int
}
func bump(p *T) {
	(*p).B++
}
func main() {
	fmt.Println("done")
}
`,
			wantInSLA: []string{"(*p).b = (*p).b + 1;"},
			notInSLA:  []string{"*p.b = *p.b + 1;"},
		},
		{
			name: "star_field_decdec_parenthesised",
			source: goPrintProgram + `
type T struct {
	B int
}
func bump(p *T) {
	(*p).B--
}
func main() {
	fmt.Println("done")
}
`,
			wantInSLA: []string{"(*p).b = (*p).b - 1;"},
			notInSLA:  []string{"*p.b = *p.b - 1;"},
		},
		{
			name: "star_field_compound_parenthesised",
			source: goPrintProgram + `
type T struct {
	B int
}
func bump(p *T) {
	(*p).B += 1
}
func main() {
	fmt.Println("done")
}
`,
			wantInSLA: []string{"(*p).b = ((*p).b + 1);"},
			notInSLA:  []string{"*p.b = (*p.b + 1);"},
		},
		{
			name: "star_field_map_incdec_parenthesised",
			source: goPrintProgram + `
type T struct {
	B int
}
func bump(m map[int]*T, k int) {
	(*m[k]).B++
}
func main() {
	fmt.Println("done")
}
`,
			wantInSLA: []string{
				"let __t1: *T = m.get(k).copied().unwrap_or_default();",
				"(*__t1).b = (*__t1).b + 1;",
			},
			notInSLA: []string{"*__t1.b = *__t1.b + 1;"},
		},
		{
			name: "star_plain_incdec_parenthesised_control",
			source: goPrintProgram + `
func bump(p *int) {
	*p++
}
func main() {
	fmt.Println("done")
}
`,
			wantInSLA: []string{"(*p) = (*p) + 1;"},
			notInSLA:  []string{"*p = *p + 1;"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			oracle := goOracle(t, dir, path)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			for _, fragment := range tc.notInSLA {
				if strings.Contains(sla, fragment) {
					t.Errorf("old wrong form %q still present in emitted SLA:\n%s", fragment, sla)
				}
			}
			t.Run("native", func(t *testing.T) { checkNativeOracle(t, dir, oracle) })
		})
	}
}

// TestAddrOfScalarOracle pins the G1 fix (task 170, Muse DM 48204):
// Go &place on a scalar lowers to SLA native address-of via the
// address-of round-trip — bind the address to a u64 temp with
// PTR_ADDR, then cast the temp back (`(tmp as *T)`). The temp must
// be annotated `: u64` (an unannotated temp does not infer u64 and
// the cast then fails at codegen; raw probes r51-r55 vs r27). Each
// case compares the built program's stdout with the Go oracle and
// checks the emitted SLA contains the round-trip fragments in order.
func TestAddrOfScalarOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		wantInSLA []string // Fragments required in this order.
	}{
		{
			name: "addr_of_scalar_local_incdec",
			source: goPrintProgram + `
func main() {
	x := 20
	p := &x
	*p++
	fmt.Println(x)
}
`,
			wantInSLA: []string{
				`@import "sa_std/core/ptr/ptr.sa"`,
				"let __t1: u64 = PTR_ADDR(&x);",
				"let p = (__t1 as *i64);",
				"(*p) = (*p) + 1;",
			},
		},
		{
			name: "addr_of_array_element_incdec",
			source: goPrintProgram + `
func main() {
	a := [3]int{10, 20, 30}
	p := &a[1]
	*p++
	fmt.Println(a[1])
}
`,
			wantInSLA: []string{
				"let __t1: u64 = PTR_ADDR(&a[1]);",
				"let p = (__t1 as *i64);",
				"(*p) = (*p) + 1;",
			},
		},
		{
			name: "addr_of_struct_field_incdec",
			source: goPrintProgram + `
type T struct{ B int }
func main() {
	s := T{B: 20}
	p := &s.B
	*p++
	fmt.Println(s.B)
}
`,
			wantInSLA: []string{
				"let __t1: u64 = PTR_ADDR(&s.b);",
				"let p = (__t1 as *i64);",
				"(*p) = (*p) + 1;",
			},
		},
		{
			name: "addr_of_scalar_call_arg_incdec",
			source: goPrintProgram + `
func use(p *int) {
	*p++
}
func main() {
	x := 20
	use(&x)
	fmt.Println(x)
}
`,
			wantInSLA: []string{
				"fn use(p: *i64) -> void {",
				"(*p) = (*p) + 1;",
				"let __t1: u64 = PTR_ADDR(&x);",
				"use((__t1 as *i64));",
			},
		},
		{
			name: "addr_of_scalar_return_incdec",
			source: goPrintProgram + `
func f() *int {
	x := 20
	return &x
}
func main() {
	p := f()
	*p++
	fmt.Println(1)
}
`,
			// The returned value cannot be asserted without a *p
			// read (G3, out of scope); the oracle is a constant
			// print proving emit+build+run. The round-trip fragments
			// pin the lowering. (Returning the address of a
			// function-local is a stack address; a heap escape is a
			// follow-on — see RESULT-GOSLA-POINTER-G1G6-FIX-170.md.)
			wantInSLA: []string{
				"fn f() -> *i64 {",
				"let __t1: u64 = PTR_ADDR(&x);",
				"return (__t1 as *i64);",
			},
		},
		{
			name: "addr_of_scalar_map_value_g11",
			source: goPrintProgram + `
func main() {
	x := 20
	m := make(map[int]*int)
	m[1] = &x
	*m[1]++
	fmt.Println(x)
}
`,
			// G11 target program (determination p17b): blocked by G1
			// only. The map insert takes the genuine *i64 from the
			// round-trip; the *m[1]++ lowering is the item-3 form.
			wantInSLA: []string{
				"let __t1: u64 = PTR_ADDR(&x);",
				"m.insert(1, (__t1 as *i64));",
				"let __t2: *i64 = m.get(1).copied().unwrap_or_default();",
				"(*__t2) = (*__t2) + 1;",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			oracle := goOracle(t, dir, path)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) { checkNativeOracle(t, dir, oracle) })
		})
	}
}

// TestAddrOfStructCallArgOracle pins the G1 aggregate call-argument
// form (task 170, Muse DM 48204): a bare borrow is accepted as a call
// argument to a *T parameter (raw probes r8/r24), while the
// round-trip gives the wrong address for aggregates (r41-r49). The
// emitter renders &t bare in that position only.
func TestAddrOfStructCallArgOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		wantInSLA []string // Fragments required in this order.
		notInSLA  []string // Forms that must be absent.
	}{
		{
			name: "addr_of_struct_call_arg_bare_borrow",
			source: goPrintProgram + `
type T struct{ B int }
func bump(p *T) {
	(*p).B++
}
func main() {
	t := T{B: 20}
	bump(&t)
	fmt.Println(t.B)
}
`,
			wantInSLA: []string{
				"fn bump(p: *T) -> void {",
				"(*p).b = (*p).b + 1;",
				"bump(&t);",
			},
			notInSLA: []string{
				"PTR_ADDR(&t)",
				"(__t1 as *T)",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			oracle := goOracle(t, dir, path)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			for _, fragment := range tc.notInSLA {
				if strings.Contains(sla, fragment) {
					t.Errorf("form %q must be absent in emitted SLA:\n%s", fragment, sla)
				}
			}
			t.Run("native", func(t *testing.T) { checkNativeOracle(t, dir, oracle) })
		})
	}
}

// TestPointerZeroValueOracle pins the G6 fix (task 170, Muse DM
// 48204): a *T zero value is ptr::null::<T>(). `var p *T` binds the
// null; a struct literal with a missing *T field pre-fills
// `p: ptr::null::<T>()` (narrowing the G8 refusal); make([]*T, n)
// fills with the null. Each case compares the built program's stdout
// with the Go oracle and checks the emitted SLA contains the null
// fragments in order.
func TestPointerZeroValueOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		wantInSLA []string // Fragments required in this order.
	}{
		{
			name: "var_ptr_nil_then_addr_assign_incdec",
			source: goPrintProgram + `
func main() {
	var p *int
	x := 20
	p = &x
	*p++
	fmt.Println(x)
}
`,
			wantInSLA: []string{
				"let p = ptr::null::<i64>();",
				"let __t1: u64 = PTR_ADDR(&x);",
				"p = (__t1 as *i64);",
				"(*p) = (*p) + 1;",
			},
		},
		{
			name: "var_ptr_nil_then_ptr_assign_incdec",
			source: goPrintProgram + `
func main() {
	var p *int
	y := 20
	q := &y
	p = q
	*p++
	fmt.Println(y)
}
`,
			wantInSLA: []string{
				"let p = ptr::null::<i64>();",
				"let __t1: u64 = PTR_ADDR(&y);",
				"let q = (__t1 as *i64);",
				"p = q;",
			},
		},
		{
			name: "struct_literal_missing_ptr_field_null",
			source: goPrintProgram + `
type S struct {
	P *int
	A int
}
func main() {
	s := S{}
	_ = s
	fmt.Println(1)
}
`,
			wantInSLA: []string{
				"let s = S { p: ptr::null::<i64>(), a: 0 };",
			},
		},
		{
			name: "struct_literal_keyed_omitting_ptr_field_null",
			source: goPrintProgram + `
type S struct {
	P *int
	A int
}
func main() {
	s := S{A: 1}
	_ = s
	fmt.Println(1)
}
`,
			wantInSLA: []string{
				"let s = S { p: ptr::null::<i64>(), a: 1 };",
			},
		},
		{
			name: "make_slice_of_ptr_fills_null",
			source: goPrintProgram + `
func main() {
	s := make([]*int, 2)
	fmt.Println(len(s))
}
`,
			wantInSLA: []string{
				"s.push(ptr::null::<i64>());",
			},
		},
		{
			name: "var_ptr_nil_binds_null",
			source: goPrintProgram + `
func main() {
	var p *int
	fmt.Println(1)
	_ = p
}
`,
			wantInSLA: []string{
				"let p = ptr::null::<i64>();",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			oracle := goOracle(t, dir, path)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) { checkNativeOracle(t, dir, oracle) })
		})
	}
}

// TestDerefReadOracle pins the G3 fix (task 170, Muse DM 48554): `*p`
// in expression position renders `(*p)`. Scalar deref is clean
// (raw probes s11/c2 i64, s-g3a bool); deref of a map get works
// (s-g3g); field access through a pointer renders (*p).b (r45/r49,
// s-g3m2). Each case compares the built program's stdout with the Go
// oracle and checks the emitted SLA contains the deref fragments in
// order.
func TestDerefReadOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		wantInSLA []string // Fragments required in this order.
	}{
		{
			name: "deref_scalar_return",
			source: goPrintProgram + `
func get(p *int) int { return *p }
func main() {
	x := 20
	fmt.Println(get(&x))
}
`,
			wantInSLA: []string{
				"fn get(p: *i64) -> i64 {",
				"return (*p);",
				"let __t1: u64 = PTR_ADDR(&x);",
				"get((__t1 as *i64))",
			},
		},
		{
			name: "deref_scalar_bind",
			source: goPrintProgram + `
func main() {
	x := 20
	p := &x
	y := *p
	fmt.Println(y)
}
`,
			wantInSLA: []string{
				"let __t1: u64 = PTR_ADDR(&x);",
				"let p = (__t1 as *i64);",
				"let y = (*p);",
			},
		},
		{
			name: "deref_scalar_call_arg",
			source: goPrintProgram + `
func show(v int) { fmt.Println(v) }
func main() {
	x := 20
	p := &x
	show(*p)
}
`,
			wantInSLA: []string{
				"fn show(v: i64) -> void {",
				"show((*p));",
			},
		},
		{
			name: "deref_scalar_binary",
			source: goPrintProgram + `
func main() {
	x := 20
	p := &x
	y := *p + 1
	fmt.Println(y)
}
`,
			wantInSLA: []string{
				"let y = ((*p) + 1);",
			},
		},
		{
			name: "deref_map_value",
			source: goPrintProgram + `
func main() {
	m := make(map[int]*int)
	x := 20
	m[1] = &x
	fmt.Println(*m[1])
}
`,
			wantInSLA: []string{
				"(*m.get(1).copied().unwrap_or_default())",
			},
		},
		{
			name: "deref_field_through_pointer",
			source: goPrintProgram + `
type T struct{ B int }
func get(p *T) int { return (*p).B }
func main() {
	t := T{B: 20}
	fmt.Println(get(&t))
}
`,
			wantInSLA: []string{
				"return (*p).b;",
				"get(&t)",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			oracle := goOracle(t, dir, path)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) { checkNativeOracle(t, dir, oracle) })
		})
	}
}

// runCmdIOErr is runCmdIO plus captured stderr (stderr-surface tests
// compare all three: stdout, stderr, exit code).
func runCmdIOErr(t *testing.T, dir, exe string, args []string, stdin string) ([]byte, []byte, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), stderr.Bytes(), 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return stdout.Bytes(), stderr.Bytes(), ee.ExitCode()
	}
	t.Fatalf("%s %v: %v\nstdout: %s\nstderr: %s", exe, args, err, &stdout, &stderr)
	return nil, nil, -1
}

func goOracleIOErr(t *testing.T, dir, source string, args []string, stdin string) ([]byte, []byte, int) {
	t.Helper()
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if runtime.GOOS == "windows" {
		goBin += ".exe"
	}
	oracle := filepath.Join(dir, "oracle-prog")
	if out, rc := runCmdIO(t, dir, goBin, []string{"build", "-o", oracle, source}, ""); rc != 0 {
		t.Fatalf("go build oracle: rc=%d out=%q", rc, out)
	}
	return runCmdIOErr(t, dir, oracle, args, stdin)
}

func nativeIOErr(t *testing.T, dir string, args []string, stdin string) ([]byte, []byte, int) {
	t.Helper()
	if os.Getenv("GOSLA_NATIVE") != "1" {
		t.Skip("set GOSLA_NATIVE=1 with matching sla, sa and native link tools on PATH")
	}
	checkCommand(t, dir, "sla", "check", "main.sla")
	checkCommand(t, dir, "sla", "build", "main.sla", "--out", "main.sa")
	checkCommand(t, dir, "sa", "check", "main.sa")
	exe := "program"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	checkCommand(t, dir, "sa", "build-exe", "main.sa", "--no-incremental", "-o", exe)
	return runCmdIOErr(t, dir, filepath.Join(dir, exe), args, stdin)
}

// TestReadDirStderrContainsOracle pins the ReadDir/Walk + stderr +
// native Contains unlock (task 170, Muse DM 49444): os.ReadDir with
// Name/IsDir sorted by filename, os.Stat Name/Size/IsDir,
// fmt.Fprint/Fprintln/Fprintf to os.Stderr/os.Stdout and
// WriteString, and the Horspool strings/bytes Contains/Index.
// Stdout, stderr and exit code all compare against the Go oracle.
func TestReadDirStderrContainsOracle(t *testing.T) {
	fixture := func(t *testing.T, dir string) {
		t.Helper()
		sub := filepath.Join(dir, "fixture", "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"zfile.txt", "afile.go", "mfile"} {
			if err := os.WriteFile(filepath.Join(dir, "fixture", name), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := []struct {
		name      string
		source    string
		args      []string
		setup     func(t *testing.T, dir string)
		wantInSLA []string
	}{
		{
			name:   "readdir_sorted",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { es, err := os.ReadDir(\"fixture\"); if err != nil { fmt.Println(\"err\"); return }; for _, e := range es { fmt.Println(e.Name()); fmt.Println(e.IsDir()) }; fmt.Println(len(es)) }\n",
			setup:  fixture,
			wantInSLA: []string{
				"struct __gosla_dir_entry {",
				"sa_fs_read_dir_entries(",
			},
		},
		{
			name:   "readdir_missing",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { es, err := os.ReadDir(\"nope\"); if err != nil { fmt.Println(\"missing\") }; fmt.Println(len(es)) }\n",
			wantInSLA: []string{
				"sa_fs_read_dir_entries(",
			},
		},
		{
			name:   "readdir_file",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { es, err := os.ReadDir(\"main.go\"); if err != nil { fmt.Println(\"notdir\") }; fmt.Println(len(es)) }\n",
			wantInSLA: []string{
				"sa_fs_read_dir_entries(",
			},
		},
		{
			name:   "readdir_index",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { es, _ := os.ReadDir(\"fixture\"); fmt.Println(es[0].Name()); fmt.Println(es[len(es)-1].Name()) }\n",
			setup:  fixture,
			wantInSLA: []string{
				"sa_fs_read_dir_entries(",
			},
		},
		{
			name:   "stat_file",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { info, err := os.Stat(\"main.go\"); if err != nil { fmt.Println(\"err\"); return }; fmt.Println(info.Name()); fmt.Println(info.IsDir()); fmt.Println(info.Size() > 0) }\n",
			wantInSLA: []string{
				"struct __gosla_file_info {",
				"sa_fs_metadata(",
			},
		},
		{
			name:   "stat_dir_trailing_slash",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { info, err := os.Stat(\"fixture/\"); if err != nil { fmt.Println(\"err\"); return }; fmt.Println(info.Name()); fmt.Println(info.IsDir()) }\n",
			setup:  fixture,
			wantInSLA: []string{
				"sa_fs_metadata(",
				"__gosla_path_base(",
			},
		},
		{
			name:   "stat_missing",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { _, err := os.Stat(\"nope.txt\"); if err != nil { fmt.Println(\"missing\") } }\n",
			wantInSLA: []string{
				"sa_fs_metadata(",
			},
		},
		{
			name:   "fprintln_stderr",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Fprintln(os.Stderr, \"oops\", 42, true); fmt.Println(\"out\") }\n",
			wantInSLA: []string{
				"sa_io_stderr();",
				"sa_io_write_all(",
			},
		},
		{
			name:   "fprintf_stderr",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Fprintf(os.Stderr, \"bad %s %d %%\\n\", \"x\", 7); fmt.Fprintf(os.Stderr, \"neg %d\\n\", 0-13) }\n",
			wantInSLA: []string{
				"sa_io_stderr();",
				"__gosla_i64_str(",
			},
		},
		{
			name:   "fprint_spacing",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Fprint(os.Stderr, 1, 2); fmt.Fprint(os.Stderr, \"a\", \"b\"); fmt.Fprint(os.Stderr, 3, \"c\"); fmt.Fprintln(os.Stderr) }\n",
			wantInSLA: []string{
				"sa_io_write_all(",
			},
		},
		{
			name:   "writestring_stderr",
			source: "package main\nimport \"os\"\nfunc main() { os.Stderr.WriteString(\"direct\\n\") }\n",
			wantInSLA: []string{
				"sa_io_stderr();",
			},
		},
		{
			name:   "fprintln_stdout",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Fprintln(os.Stdout, \"via stdout\", 9) }\n",
			wantInSLA: []string{
				"sa_io_stdout();",
			},
		},
		{
			name:   "contains_horspool_edges",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { fmt.Println(strings.Contains(\"aaaa\", \"aaab\")); fmt.Println(strings.Contains(\"aaaa\", \"aaa\")); fmt.Println(strings.Index(\"hello world\", \"wor\")); fmt.Println(strings.Index(\"hello\", \"h\")); fmt.Println(strings.Contains(\"abc\", \"abcd\")); fmt.Println(strings.Contains(\"\", \"\")) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
			},
		},
		{
			name:   "bytes_contains_edges",
			source: "package main\nimport (\"bytes\"; \"fmt\")\nfunc main() { fmt.Println(bytes.Contains([]byte{1, 2, 3, 2, 3}, []byte{2, 3})); fmt.Println(bytes.Contains([]byte{1, 2, 3}, []byte{3, 1})); fmt.Println(bytes.Contains([]byte{9}, []byte{9})) }\n",
			wantInSLA: []string{
				"fn __gosla_bytes_contains",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.setup != nil {
				tc.setup(t, dir)
			}
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			wantOut, wantErr, wantRC := goOracleIOErr(t, dir, path, tc.args, "")
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) {
				gotOut, gotErr, gotRC := nativeIOErr(t, dir, tc.args, "")
				if gotRC != wantRC {
					t.Errorf("native rc = %d, Go rc = %d", gotRC, wantRC)
				}
				if !bytes.Equal(gotOut, wantOut) {
					t.Errorf("native stdout = %q, Go stdout = %q", gotOut, wantOut)
				}
				if !bytes.Equal(gotErr, wantErr) {
					t.Errorf("native stderr = %q, Go stderr = %q", gotErr, wantErr)
				}
			})
		})
	}
}

// TestScanOptOracle covers the scan-opt emitter changes (task 170,
// Muse DM 49811): bulk ReadFile/ReadDir-name copy via
// sa_vec_u8_extend_packed, bulk-copy ToLower, array skip tables in
// the Index/Contains helpers, and flattened string + chains.
func TestScanOptOracle(t *testing.T) {
	fixture := func(t *testing.T, dir string) {
		t.Helper()
		sub := filepath.Join(dir, "fixture", "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "fixture", "data.txt"), []byte("AbC\x00xYz\nsecond LINE\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "fixture", "empty.txt"), []byte{}, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name      string
		source    string
		args      []string
		setup     func(t *testing.T, dir string)
		wantInSLA []string
	}{
		{
			name:   "readfile_bulk",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { b, err := os.ReadFile(\"fixture/data.txt\"); if err != nil { fmt.Println(\"err\"); return }; s := 0; for _, c := range b { s = s + int(c) }; fmt.Println(len(b)); fmt.Println(s); fmt.Println(string(b)) }\n",
			setup:  fixture,
			wantInSLA: []string{
				"sa_vec_u8_extend_packed(",
			},
		},
		{
			name:   "readfile_empty",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { b, err := os.ReadFile(\"fixture/empty.txt\"); if err != nil { fmt.Println(\"err\"); return }; fmt.Println(len(b)) }\n",
			setup:  fixture,
			wantInSLA: []string{
				"sa_vec_u8_extend_packed(",
			},
		},
		{
			// 53716: ToLower routes through the runtime ASCII
			// extern, not the SLA per-byte bulk-copy loop.
			name:   "tolower_bulk",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { fmt.Println(strings.ToLower(\"AbC XYz 09 !@\")); fmt.Println(strings.ToLower(\"\")); fmt.Println(strings.ToLower(\"already lower\")) }\n",
			wantInSLA: []string{
				"fn __gosla_str_to_lower",
				"sa_string_to_lower_ascii(STR_PTR(s), str_len(s))",
			},
		},
		{
			name:   "index_native",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { fmt.Println(strings.Index(\"aaaaab\", \"aab\")); fmt.Println(strings.Index(\"abcabc\", \"cabc\")); fmt.Println(strings.Contains(\"xyz\", \"yz\")) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
			},
		},
		{
			name:   "bytes_contains_array_skip",
			source: "package main\nimport (\"bytes\"; \"fmt\")\nfunc main() { fmt.Println(bytes.Contains([]byte{5, 5, 5, 6}, []byte{5, 6})); fmt.Println(bytes.IndexByte([]byte{5, 0, 6}, 0)) }\n",
			wantInSLA: []string{
				"let skip: [u64; 256] = [nn as u64; 256];",
			},
		},
		{
			name:   "concat3_flattened",
			source: "package main\nimport \"fmt\"\nfunc main() { a := \"work\"; b := \"unit-07.c\"; fmt.Println(a + \"/\" + b); fmt.Println(\"x\" + \"y\" + \"z\") }\n",
			wantInSLA: []string{
				"__gosla_str_concat3(",
				"fn __gosla_str_concat3",
			},
		},
		{
			name:   "concat5_mixed_operands",
			source: "package main\nimport \"fmt\"\nfunc tag() string { return \"T\" }\nfunc main() { a := \"a\"; fmt.Println(a + \"-\" + tag() + \"-\" + \"z\"); s := a + \"1\" + \"2\" + \"3\" + \"4\"; fmt.Println(s) }\n",
			wantInSLA: []string{
				"__gosla_str_concat5(",
				"fn __gosla_str_concat5",
			},
		},
		{
			name:   "concat2_stays_str_concat",
			source: "package main\nimport \"fmt\"\nfunc main() { a := \"pre\"; fmt.Println(a + \"fix\") }\n",
			wantInSLA: []string{
				"str_concat(",
			},
		},
		{
			name:   "write_concat3_fused",
			source: "package main\nimport \"os\"\nfunc main() { a := \"work\"; b := \"unit-07.c\"; os.Stdout.WriteString(a + \"/\" + b + \"\\n\"); os.Stderr.WriteString(\"e\" + \"r\" + \"r\\n\") }\n",
			wantInSLA: []string{
				"__gosla_write_concat4(",
				"__gosla_write_concat3(",
				"fn __gosla_write_concat3",
				"fn __gosla_write_concat4",
				"sa_io_writev_all(handle, &buf, 4, 16)",
			},
		},
		{
			name:   "write_concat_empty_operands",
			source: "package main\nimport \"os\"\nfunc main() { e := \"\"; os.Stdout.WriteString(e + e + e); os.Stdout.WriteString(\"x\" + e + \"y\\n\") }\n",
			wantInSLA: []string{
				"__gosla_write_concat3(",
			},
		},
		{
			// 53484: 2-chains fuse into writev too.
			name:   "write_concat2_fused",
			source: "package main\nimport \"os\"\nfunc main() { a := \"pre\"; os.Stdout.WriteString(a + \"fix\\n\") }\n",
			wantInSLA: []string{
				"__gosla_write_concat2(",
				"fn __gosla_write_concat2",
			},
		},
		{
			// 53794: same-base slice chain fuses into slice-concat
			// iovecs, no str_slice materialisation.
			name:   "write_slice_concat_fused",
			source: "package main\nimport \"os\"\nfunc main() { t := \"0123456789\"; se := []int{0, 3, 3, 7}; os.Stdout.WriteString(t[se[0]:se[1]] + t[se[2]:se[3]] + t[7:]) }\n",
			wantInSLA: []string{
				"__gosla_write_slice_concat3(",
				"fn __gosla_write_slice_concat3",
			},
		},
		{
			// 53484: Fprintln pieces gather-write once.
			name:   "fprintln_fused",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { a := \"pre\"; fmt.Fprintln(os.Stdout, a, 42) }\n",
			wantInSLA: []string{
				"__gosla_write_concat4(",
			},
		},
		{
			// 53484: Fprintf pieces gather-write once, chain
			// operand flattened.
			name:   "fprintf_fused",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { a := \"pre\"; fmt.Fprintf(os.Stderr, \"%s: %d\\n\", a+\"x\", 7) }\n",
			wantInSLA: []string{
				"__gosla_write_concat5(",
			},
		},
		{
			// 53484: bool operand keeps per-piece branch path.
			name:   "fprintln_bool_piece",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Fprintln(os.Stdout, \"b\", true) }\n",
			wantInSLA: []string{
				"sa_io_write_all(",
			},
		},
		{
			name:   "readdir_names_bulk",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { es, err := os.ReadDir(\"fixture\"); if err != nil { fmt.Println(\"err\"); return }; for _, e := range es { fmt.Println(e.Name()) } }\n",
			setup:  fixture,
			wantInSLA: []string{
				// 56246: bulk entry fill, name borrows blob.
				"sa_fs_dir_entries_bulk(",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.setup != nil {
				tc.setup(t, dir)
			}
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			wantOut, wantErr, wantRC := goOracleIOErr(t, dir, path, tc.args, "")
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) {
				gotOut, gotErr, gotRC := nativeIOErr(t, dir, tc.args, "")
				if gotRC != wantRC {
					t.Errorf("native rc = %d, Go rc = %d", gotRC, wantRC)
				}
				if !bytes.Equal(gotOut, wantOut) {
					t.Errorf("native stdout = %q, Go stdout = %q", gotOut, wantOut)
				}
				if !bytes.Equal(gotErr, wantErr) {
					t.Errorf("native stderr = %q, Go stderr = %q", gotErr, wantErr)
				}
			})
		})
	}
}

// TestStrIndexNativeOracle pins the DM 50249 Index segment:
// __gosla_str_index delegates to the native sa_string_index_of for
// all needles (the emitted Horspool helper probed every byte via
// the str_byte_at extern). Edge shapes compare against Go oracle.
func TestStrIndexNativeOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		wantInSLA []string
	}{
		{
			name:   "index_edges",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { fmt.Println(strings.Index(\"hello\", \"\")); fmt.Println(strings.Index(\"\", \"x\")); fmt.Println(strings.Index(\"hi\", \"hello\")); fmt.Println(strings.Index(\"hello\", \"lo\")); fmt.Println(strings.Index(\"hello\", \"z\")); fmt.Println(strings.Index(\"aaaa\", \"aa\")) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
			},
		},
		{
			name:   "contains_via_native_index",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { fmt.Println(strings.Contains(\"needle-xyz\", \"dle-x\")); fmt.Println(strings.Contains(\"needle-xyz\", \"dle-y\")); fmt.Println(strings.Contains(\"abc\", \"\")) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
				">= 0",
			},
		},
		{
			name:   "index_loop_scan",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { hay := \"ab needle cd needle ef\"; pos := 0; n := 0; for { rel := strings.Index(hay[pos:], \"needle\"); if rel < 0 { break }; n = n + 1; pos = pos + rel + 6 }; fmt.Println(n); fmt.Println(pos) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
			},
		},
		{
			name:   "index_from_edges",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { hay := \"hello hello\"; fmt.Println(strings.Index(hay[3:], \"lo\")); fmt.Println(strings.Index(hay[6:], \"hello\")); fmt.Println(strings.Index(hay[11:], \"x\")); fmt.Println(strings.Index(hay[11:], \"\")); fmt.Println(strings.Contains(hay[6:], \"hello\")); fmt.Println(strings.Contains(hay[7:], \"hello\")) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
			},
		},
		{
			// ReadFile view fusion (51999): string(data) with data
			// dead after conversion emits a borrowed Str view over
			// the runtime read buffer, no Vec/string copies.
			name:   "readfile_view",
			source: "package main\nimport (\"fmt\"; \"os\"; \"strings\")\nfunc main() { data, _ := os.ReadFile(\"main.go\"); txt := string(data); fmt.Println(len(txt) > 0); fmt.Println(strings.Index(txt, \"package\")) }\n",
			wantInSLA: []string{
				"let txt = Str { ptr:",
			},
		},
		{
			name:   "readfile_view_err",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { d, _ := os.ReadFile(\"no-such-file-51999\"); t := string(d); fmt.Println(len(t)) }\n",
			wantInSLA: []string{
				"let t = Str { ptr:",
			},
		},
		{
			// Fallback: data used after conversion keeps the copy.
			name:   "readfile_view_fallback",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { d, _ := os.ReadFile(\"main.go\"); t := string(d); fmt.Println(len(t) > 0); fmt.Println(len(d) > 0) }\n",
			wantInSLA: []string{
				"__gosla_str_from_bytes(d)",
			},
		},
		{
			// Lower-view fusion (52059): hay defined by
			// strings.ToLower(text), used only as Index haystack,
			// elides the lowered copy into runtime fold-index.
			name:   "lower_view_fold",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { text := \"AbC nEeDlE xYz NEEDLE\"; hay := strings.ToLower(text); fmt.Println(strings.Index(hay, \"needle\")); fmt.Println(strings.Index(hay[5:], \"needle\")); fmt.Println(strings.Contains(hay, \"xyz\")); fmt.Println(strings.Index(hay, \"absent\")) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
			},
		},
		{
			// Mixed alias/ToLower definitions (sagrep -i shape):
			// flag selects fold vs plain index at runtime.
			name:   "lower_view_mixed",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc scan(text string, needle string, flagI bool) int { hay := \"\"; if flagI { hay = strings.ToLower(text) } else { hay = text }; pos := 0; n := 0; for { rel := strings.Index(hay[pos:], needle); if rel < 0 { break }; n = n + 1; pos = pos + rel + len(needle) }; return n }\nfunc main() { fmt.Println(scan(\"Needle needle NEEDLE\", \"needle\", true)); fmt.Println(scan(\"Needle needle NEEDLE\", \"needle\", false)) }\n",
			wantInSLA: []string{
				"sa_string_index_rel(",
			},
		},
		{
			// Fallback: hay used beyond Index keeps the copy.
			name:   "lower_view_fallback",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { text := \"AbC\"; hay := strings.ToLower(text); fmt.Println(len(hay)); fmt.Println(strings.Index(hay, \"b\")) }\n",
			wantInSLA: []string{
				"let hay = __gosla_str_to_lower(Str",
				// materialized hay + 1-byte literal: index_byte (54671)
				"sa_string_index_byte(",
			},
		},
		{
			// DirEntry.Type (52243): kind stored in the lowered
			// struct maps to FileMode type bits; IsRegular/IsDir
			// read them. Entries bulk-filled (56246), names
			// borrow the snapshot blob.
			name:   "dir_entry_type",
			source: "package main\nimport (\"fmt\"; \"os\")\nfunc main() { entries, err := os.ReadDir(\".\"); if err != nil { fmt.Println(-1); return }; reg := 0; dir := 0; i := 0; for i < len(entries) { m := entries[i].Type(); if m.IsRegular() { reg = reg + 1 }; if m.IsDir() { dir = dir + 1 }; i = i + 1 }; fmt.Println(reg); fmt.Println(dir); fmt.Println(len(entries)) }\n",
			wantInSLA: []string{
				"__gosla_dir_entries_fill(",
				"__gosla_dir_entry_type(",
				"fn __gosla_dir_entry_type",
				"sa_fs_dir_entries_bulk(",
			},
		},
		{
			name:   "string_bytes_bulk",
			source: "package main\nimport (\"fmt\"; \"strings\")\nfunc main() { b := []byte{104, 105, 0, 33}; fmt.Println(len(string(b))); fmt.Println(strings.Index(string(b), string([]byte{0}))) }\n",
			wantInSLA: []string{
				"__gosla_str_from_bytes(",
				"fn __gosla_str_from_bytes",
				"sa_vec_u8_extend_from_vec(buf, &data, 0, len(data) as u64)",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			wantOut, wantErr, wantRC := goOracleIOErr(t, dir, path, nil, "")
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			rest := sla
			for _, fragment := range tc.wantInSLA {
				i := strings.Index(rest, fragment)
				if i < 0 {
					t.Errorf("missing or out-of-order %q in emitted SLA:\n%s", fragment, sla)
					break
				}
				rest = rest[i+len(fragment):]
			}
			t.Run("native", func(t *testing.T) {
				gotOut, gotErr, gotRC := nativeIOErr(t, dir, nil, "")
				if gotRC != wantRC {
					t.Errorf("native rc = %d, Go rc = %d", gotRC, wantRC)
				}
				if !bytes.Equal(gotOut, wantOut) {
					t.Errorf("native stdout = %q, Go stdout = %q", gotOut, wantOut)
				}
				if !bytes.Equal(gotErr, wantErr) {
					t.Errorf("native stderr = %q, Go stderr = %q", gotErr, wantErr)
				}
			})
		})
	}
}
