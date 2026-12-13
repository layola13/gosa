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

	"github.com/layola13/gosa/internal/gosla"
)

const goPrintProgram = "package main\nimport \"fmt\"\n"

func checkCommand(t *testing.T, dir string, exe string, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %v: %v (context: %v)\nstdout: %s\nstderr: %s", exe, args, err, ctx.Err(), out, &stderr)
	}
	return out
}

func writeSemanticInput(t *testing.T, dir, file, text string) string {
	t.Helper()
	path := filepath.Join(dir, file)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func emitSemanticInput(t *testing.T, source, out string) string {
	t.Helper()
	if rc := runMain([]string{"emit", source, "-o", out}); rc != 0 {
		t.Fatalf("gosla emit exited %d", rc)
	}
	sla, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(sla)
}

func goOracle(t *testing.T, dir, source string) []byte {
	t.Helper()
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if runtime.GOOS == "windows" {
		goBin += ".exe"
	}
	return checkCommand(t, dir, goBin, "run", source)
}

func checkNativeOracle(t *testing.T, dir string, oracle []byte) {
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
	if got := checkCommand(t, dir, filepath.Join(dir, exe)); !bytes.Equal(got, oracle) {
		t.Errorf("native stdout = %q, Go stdout = %q", got, oracle)
	}
}

func TestSemanticOracle(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		control   string
		wantInSLA []string // Fragments required in this order, not a generated golden.
	}{
		{
			name: "blank_assignment_evaluates_rhs",
			source: goPrintProgram + `
func marker() int { fmt.Println(7); return 1 }
func main() { _ = (marker() + 2); v := 9; _ = v; fmt.Println(v) }
`,
			control: goPrintProgram + `
func marker() int { fmt.Println(7); return 1 }
func main() { v := 9; _ = v; fmt.Println(v) }
`,
			wantInSLA: []string{"let _ = (marker() + 2);", `println("{}", v);`},
		},
		{
			name: "mixed_array_advances_from_last_explicit_index",
			source: goPrintProgram + `
const slot = 1 << 1
func main() { a := [4]int{slot: 7, 8}; fmt.Println(a[0]); fmt.Println(a[3]) }
`,
			// This is the array the old two-pass emitter produced.
			control: goPrintProgram + `
const slot = 1 << 1
func main() { a := [4]int{8, 0, 7, 0}; fmt.Println(a[0]); fmt.Println(a[3]) }
`,
			wantInSLA: []string{"let a = [0, 0, 7, 8];"},
		},
		{
			name: "reordered_array_values_keep_source_order",
			source: goPrintProgram + `
func marker(x int) int { fmt.Println(x); return x }
func main() {
	__t1 := 99
	a := ([5]int{0x2: marker(7), marker(8), 0: marker(5), marker(6)})
	fmt.Println(a[0])
	fmt.Println(a[1])
	fmt.Println(a[2])
	fmt.Println(a[3])
	fmt.Println(a[4])
	fmt.Println(__t1)
}
`,
			wantInSLA: []string{
				"let __t1 = 99;",
				"let __t2 = marker(7);", "let __t3 = marker(8);", "let __t4 = marker(5);", "let __t5 = marker(6);",
				"let a = [__t4, __t5, __t2, __t3, 0];",
			},
		},
		{
			name: "blank_does_not_force_short_circuit_rhs",
			source: goPrintProgram + `
func marker() bool { fmt.Println(7); return true }
func main() { _ = false && marker(); _ = true || marker(); _ = true && marker(); fmt.Println(9) }
`,
			wantInSLA: []string{"let _ = (false && marker());", "let _ = (true || marker());", "let _ = (true && marker());"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			oracle := goOracle(t, dir, path)
			sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
			if tc.control != "" {
				control := writeSemanticInput(t, dir, "control.go", tc.control)
				controlOracle := goOracle(t, dir, control)
				controlSLA := emitSemanticInput(t, control, filepath.Join(dir, "control.sla"))
				if bytes.Equal(oracle, controlOracle) {
					t.Fatalf("invalid differential fixture: Go outputs were both %q", oracle)
				}
				if sla == controlSLA {
					t.Errorf("different Go outputs (%q and %q) produced identical SLA:\n%s", oracle, controlOracle, sla)
				}
			}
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

func TestUnsupportedSemanticShapesRefuse(t *testing.T) {
	cases := []struct{ name, source, fingerprint string }{
		{
			name:        "discard_append_is_not_in_place_assignment",
			source:      "package main\nfunc main() { s := []int{1}; _ = append(s, 2) }\n",
			fingerprint: "append is only supported in statement position",
		},
		{
			name: "nested_keyed_effects_are_not_hoisted",
			source: goPrintProgram + `
func marker(x int) int { fmt.Println(x); return x }
func main() { fmt.Println(([2]int{1: marker(1), 0: marker(2)})[0]) }
`,
			fingerprint: "bind a reordered array literal with nonconstant values before using it in an expression",
		},
		{
			name:        "computed_go_aggregate_requires_explicit_binding",
			source:      "package main\nfunc worker(xs []int) {}\nfunc main() { go worker([]int{1}) }\n",
			fingerprint: "computed go arguments currently require int or bool",
		},
		{
			name:        "go_in_loop_still_refused",
			source:      "package main\nfunc worker() {}\nfunc main() { for i := 0; i < 1; i++ { go worker(); continue } }\n",
			fingerprint: "go statement inside a loop body not yet supported",
		},
		{
			name: "multiple_communication_arms_with_default_need_go_policy",
			source: `package main
func main() {
	first := make(chan int, 1); second := make(chan int, 1)
	first <- 1; second <- 2
	select { case <-first: case <-second: default: }
}
`,
			fingerprint: "select with default and multiple communication arms requires Go's ready-arm selection policy",
		},
		{
			name:        "select_break_does_not_exit_an_enclosing_loop",
			source:      "package main\nfunc main() { for i := 0; i < 1; i++ { select { default: break } } }\n",
			fingerprint: "break targeting a select with default is not yet supported",
		},
		{
			name: "computed_default_select_channel_requires_explicit_binding",
			source: `package main
func choice(c chan int) chan int { return c }
func main() { c := make(chan int, 1); select { case <-choice(c): default: } }
`,
			fingerprint: "select with default requires a named channel",
		},
		{
			name: "range_with_growth_and_possible_backing_write_refuses",
			source: goPrintProgram + `
func main() {
	xs := []int{1, 2}
	for i, v := range xs {
		if i == 0 { xs = append(xs, 3); xs[1] = 8 }
		fmt.Println(v)
	}
}
`,
			fingerprint: "slice range cannot preserve shared backing after growth or reassignment with possible element writes",
		},
		{
			name: "range_over_computed_slice_that_may_be_alias_refuses",
			source: goPrintProgram + `
func alias(xs []int) []int { return xs }
func main() { xs := []int{1, 2}; for _, v := range alias(xs) { fmt.Println(v) } }
`,
			fingerprint: "bind this computed slice before ranging; its backing cannot be captured here",
		},
		{
			name: "channel_range_non_scalar_payload_is_not_admitted",
			source: `package main
func main() { ch := make(chan string); close(ch); for range ch {} }
`,
			fingerprint: "channel range currently requires a receiving int or bool channel",
		},
		{
			name: "channel_range_factory_does_not_transfer_channel_ownership",
			source: `package main
func source() chan int {
	ch := make(chan int)
	close(ch)
	return ch
}
func main() { for range source() {} }
`,
			fingerprint: "return with live goroutines/channels not yet supported",
		},
		{
			name: "computed_channel_range_requires_unchanged_channel_return",
			source: `package main
func source(ch, other chan int) chan int { ch = other; return ch }
func main() {
	ch := make(chan int); other := make(chan int)
	close(ch); close(other)
	for range source(ch, other) {}
}
`,
			fingerprint: "computed channel range requires a direct call returning an unchanged caller-owned channel parameter",
		},
		{
			name: "computed_channel_range_cannot_rebind_aliased_owner",
			source: `package main
func identity(ch chan int) chan int { return ch }
func main() {
	ch := make(chan int, 1); other := make(chan int)
	ch <- 1; close(ch); close(other)
	borrow := ch
	for range identity(borrow) { ch = other }
}
`,
			fingerprint: "computed channel range cannot reassign channels in the loop body",
		},
		{
			name: "computed_channel_range_cannot_use_selector",
			source: `package main
type Holder struct { C chan int }
func main() {
	ch := make(chan int); close(ch)
	holder := Holder{C: ch}
	for range holder.C {}
}
`,
			fingerprint: "channel range requires a named channel or a supported direct call",
		},
		{
			name: "computed_channel_range_does_not_follow_two_wrappers",
			source: `package main
func source(ch chan int) chan int { return ch }
func forward(ch chan int) chan int { return source(ch) }
func wrap(ch chan int) chan int { return forward(ch) }
func main() {
	ch := make(chan int); close(ch)
	for range wrap(ch) {}
}
`,
			fingerprint: "computed channel range requires a direct call returning an unchanged caller-owned channel parameter",
		},
		{
			name: "computed_channel_range_rejects_rebind_before_forwarding",
			source: `package main
func source(ch chan int) chan int { return ch }
func wrap(ch, other chan int) chan int { ch = other; return source(ch) }
func main() {
	ch := make(chan int); other := make(chan int)
	close(ch); close(other)
	for range wrap(ch, other) {}
}
`,
			fingerprint: "computed channel range requires a direct call returning an unchanged caller-owned channel parameter",
		},
		{
			name: "computed_channel_range_rejects_rebind_in_forwarded_function",
			source: `package main
func source(ch chan int) chan int { alias := ch; ch = alias; return ch }
func wrap(ch chan int) chan int { return source(ch) }
func main() {
	ch := make(chan int); close(ch)
	for range wrap(ch) {}
}
`,
			fingerprint: "computed channel range requires a direct call returning an unchanged caller-owned channel parameter",
		},
		{
			name: "computed_channel_range_forward_is_single_argument",
			source: `package main
func source(ch, other chan int) chan int { return ch }
func wrap(ch, other chan int) chan int { return source(ch, other) }
func main() {
	ch := make(chan int); other := make(chan int)
	close(ch); close(other)
	for range wrap(ch, other) {}
}
`,
			fingerprint: "computed channel range requires a direct call returning an unchanged caller-owned channel parameter",
		},
		{
			name: "computed_channel_range_no_factory_transfer_through_wrapper",
			source: `package main
func factory() chan int { ch := make(chan int); close(ch); return ch }
func wrap() chan int { return factory() }
func main() { for range wrap() {} }
`,
			fingerprint: "return with live goroutines/channels not yet supported",
		},
		{
			name: "reassignment_cannot_redirect_owned_channel_cleanup",
			source: `package main
func main() {
	ch := make(chan int, 1); other := make(chan int)
	ch <- 1; close(ch); close(other)
	for range ch { ch = other }
}
`,
			fingerprint: "channel range cannot reassign its operand in the loop body",
		},
		{
			name: "reordered_struct_with_string_values_refuses",
			source: goPrintProgram + `
type T struct {
	A string
	B string
}
func markerS(n int) string { fmt.Println(n); return "x" }
func main() {
	t := T{B: markerS(2), A: markerS(1)}
	fmt.Println(t.A)
	fmt.Println(t.B)
}
`,
			fingerprint: "reordered struct literals with nonconstant values currently require int or bool fields",
		},
		{
			name: "reordered_struct_in_expression_refuses",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func marker(n int) int { fmt.Println(n); return n }
func use(t T) { fmt.Println(t.A) }
func main() {
	use(T{B: marker(2), A: marker(1)})
}
`,
			fingerprint: "bind a reordered struct literal with nonconstant values before using it in an expression",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			goOracle(t, dir, path) // Make sure this is legal Go, not go/types rejecting it for us.
			_, err := gosla.Transpile(path)
			var refuse *gosla.Refusal
			if !errors.As(err, &refuse) || !refuse.Pos.IsValid() || !strings.Contains(refuse.Msg, tc.fingerprint) {
				t.Errorf("wanted a positioned refusal containing %q; got %v", tc.fingerprint, err)
			}
			target := filepath.Join(dir, "main.sla")
			if rc := runMain([]string{"emit", path, "-o", target}); rc != 1 {
				t.Errorf("gosla emit exit = %d; want 1", rc)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("failed translation left an output at %s: stat error %v", target, err)
			}
		})
	}
}

// TestMixedStructLiteralRefuses pins the item 2 characterisation (task
// 170, Muse DM 47561): a mixture of field:value and value elements in a
// struct literal is NOT a gosla miscompilation — Go rejects it, and
// gosla rejects it identically via go/types before emit, so the
// emitter's unkeyed-element path is unreachable for mixed literals.
// These programs are illegal Go, so there is no goOracle leg: the
// refusal itself is the behaviour under test.
func TestMixedStructLiteralRefuses(t *testing.T) {
	cases := []struct {
		name        string
		source      string
		fingerprint string
	}{
		{
			name: "mixed_keyed_then_positional_refuses",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func main() {
	t := T{B: 2, 1}
	fmt.Println(t.A)
	fmt.Println(t.B)
}
`,
			fingerprint: "mixture of field:value and value elements in struct literal",
		},
		{
			name: "mixed_positional_then_keyed_refuses",
			source: goPrintProgram + `
type T struct {
	A int
	B int
}
func main() {
	t := T{1, B: 2}
	fmt.Println(t.A)
	fmt.Println(t.B)
}
`,
			fingerprint: "mixture of field:value and value elements in struct literal",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			_, err := gosla.Transpile(path)
			var refuse *gosla.Refusal
			if !errors.As(err, &refuse) || !refuse.Pos.IsValid() || !strings.Contains(refuse.Msg, tc.fingerprint) {
				t.Errorf("wanted a positioned refusal containing %q; got %v", tc.fingerprint, err)
			}
			target := filepath.Join(dir, "main.sla")
			if rc := runMain([]string{"emit", path, "-o", target}); rc != 1 {
				t.Errorf("gosla emit exit = %d; want 1", rc)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("failed translation left an output at %s: stat error %v", target, err)
			}
		})
	}
}

// TestStructChanFieldLiteralRefuses pins the G8 fix (task 170, Muse DM
// 48011) as narrowed by G6 (task 170, Muse DM 48204): compositeLit
// pre-filled every struct field with its zero value while discarding
// zeroValue's ok flag, so `S{}` with a *T field emitted `S { p:  }` —
// an empty value that fails at build time with a syntax error. A field
// whose type has no SLA zero rendering is now a positioned refusal
// instead. G6 landed the pointer zero value, so a missing *T field
// now emits `p: ptr::null::<T>()` (see TestPointerZeroValueOracle);
// only fields with genuinely no zero rendering — e.g. chan — still
// refuse here.
func TestStructChanFieldLiteralRefuses(t *testing.T) {
	cases := []struct {
		name        string
		source      string
		fingerprint string
	}{
		{
			name: "struct_literal_chan_field_empty_refuses",
			source: goPrintProgram + `
type S struct {
	C chan int
}
func main() {
	s := S{}
	_ = s
	fmt.Println(1)
}
`,
			fingerprint: "of unrenderable type",
		},
		{
			name: "struct_literal_keyed_omitting_chan_field_refuses",
			source: goPrintProgram + `
type S struct {
	A int
	C chan int
}
func main() {
	s := S{A: 1}
	_ = s
	fmt.Println(1)
}
`,
			fingerprint: "of unrenderable type",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			_, err := gosla.Transpile(path)
			var refuse *gosla.Refusal
			if !errors.As(err, &refuse) || !refuse.Pos.IsValid() || !strings.Contains(refuse.Msg, tc.fingerprint) {
				t.Errorf("wanted a positioned refusal containing %q; got %v", tc.fingerprint, err)
			}
			target := filepath.Join(dir, "main.sla")
			if rc := runMain([]string{"emit", path, "-o", target}); rc != 1 {
				t.Errorf("gosla emit exit = %d; want 1", rc)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("failed translation left an output at %s: stat error %v", target, err)
			}
		})
	}
}

// TestNewBuiltinRefuses pins the G2 fix (task 170, Muse 48081): the
// gosla emitter had no `new` case in call(), so new(T) fell through to
// the generic call path and was emitted verbatim as `new(<type>)` —
// which SLA rejects at build time with UndefinedVariable (SLA has no
// `new` builtin). The predeclared builtin is now a positioned refusal
// instead (Muse DM 48011: new() is a loud refusal, never a verbatim
// mistranslation). Every position that reaches call() is covered:
// assignment RHS, call argument, return, named struct type, and
// composite-literal field. (A bare `new(int);` statement never reaches
// the emitter: go/types rejects it as an unused value.)
func TestNewBuiltinRefuses(t *testing.T) {
	cases := []struct {
		name        string
		source      string
		fingerprint string
	}{
		{
			name: "assign_rhs_new_int_refuses",
			source: goPrintProgram + `
func main() {
	p := new(int)
	_ = p
	fmt.Println("done")
}
`,
			fingerprint: "new(int) is not yet supported",
		},
		{
			name: "call_arg_new_int_refuses",
			source: goPrintProgram + `
func use(p *int) {
	fmt.Println("done")
}
func main() {
	use(new(int))
}
`,
			fingerprint: "new(int) is not yet supported",
		},
		{
			name: "return_new_int_refuses",
			source: goPrintProgram + `
func mk() *int {
	return new(int)
}
func main() {
	_ = mk
	fmt.Println("done")
}
`,
			fingerprint: "new(int) is not yet supported",
		},
		{
			name: "new_named_struct_type_refuses",
			source: goPrintProgram + `
type T struct{ B int }
func main() {
	p := new(T)
	p.B = 20
	fmt.Println(p.B)
}
`,
			fingerprint: "new(main.T) is not yet supported",
		},
		{
			name: "composite_literal_field_new_refuses",
			source: goPrintProgram + `
type S struct {
	P *int
	A int
}
func main() {
	s := S{P: new(int), A: 1}
	_ = s
	fmt.Println("done")
}
`,
			fingerprint: "new(int) is not yet supported",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			_, err := gosla.Transpile(path)
			var refuse *gosla.Refusal
			if !errors.As(err, &refuse) || !refuse.Pos.IsValid() || !strings.Contains(refuse.Msg, tc.fingerprint) {
				t.Errorf("wanted a positioned refusal containing %q; got %v", tc.fingerprint, err)
			}
			target := filepath.Join(dir, "main.sla")
			if rc := runMain([]string{"emit", path, "-o", target}); rc != 1 {
				t.Errorf("gosla emit exit = %d; want 1", rc)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("failed translation left an output at %s: stat error %v", target, err)
			}
		})
	}
}

// TestUserDefinedNewStillEmits pins the G2 shadowing boundary (task
// 170, Muse 48081): only the predeclared builtin `new` (resolving to
// *types.Builtin) is refused. A user-defined function named `new`
// resolves to *types.Func and still goes through the generic call path,
// emitting a normal `fn new` definition and call.
func TestUserDefinedNewStillEmits(t *testing.T) {
	source := goPrintProgram + `
func new(x int) int {
	return x + 1
}
func main() {
	fmt.Println(new(41))
}
`
	dir := t.TempDir()
	path := writeSemanticInput(t, dir, "main.go", source)
	sla := emitSemanticInput(t, path, filepath.Join(dir, "main.sla"))
	for _, fragment := range []string{
		"fn new(x: i64) -> i64 {",
		"new(41)",
	} {
		if !strings.Contains(sla, fragment) {
			t.Errorf("missing %q in emitted SLA:\n%s", fragment, sla)
		}
	}
	if strings.Contains(sla, "not yet supported") {
		t.Errorf("user-defined new() must not be refused; emitted SLA:\n%s", sla)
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
		cmd := exec.Command(filepath.Join(dir, exe))
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("native run failed: %v", err)
		}
		if !bytes.Equal(out, []byte("42\n")) {
			t.Errorf("native stdout = %q, want %q", out, "42\n")
		}
	})
}

// TestAddrOfRefusals pins the G1 refusal boundaries (task 170, Muse DM
// 48204): SLA native address-of has no lowering for these shapes, so
// the emitter refuses loudly instead of emitting broken code. The
// boundaries come from raw probes r1-r50 (pinned sa dd853f20):
//   - &T{...} has no stable storage: the temporary dies and the
//     pointer dangles (r21 segfaults at runtime).
//   - An aggregate address (struct/array/slice/map/chan) cannot be
//     materialised: PTR_ADDR returns the storage address, but a *T
//     must hold the aggregate HOME address (r41-r49); only a call
//     argument to a *T parameter accepts the bare borrow (r8/r24).
//   - &p where p is *T would be **T: out of scope.
//   - A place with side effects cannot be bound to the round-trip
//     temp without reordering observable effects (F1/F2 rule).
func TestAddrOfRefusals(t *testing.T) {
	cases := []struct {
		name        string
		source      string
		fingerprint string
	}{
		{
			name: "addr_of_composite_literal_refuses",
			source: goPrintProgram + `
type T struct{ B int }
func main() {
	p := &T{B: 20}
	_ = p
	fmt.Println("done")
}
`,
			fingerprint: "address of a composite literal value not yet supported",
		},
		{
			name: "addr_of_struct_bind_refuses",
			source: goPrintProgram + `
type T struct{ B int }
func main() {
	t := T{B: 20}
	p := &t
	_ = p
	fmt.Println("done")
}
`,
			fingerprint: "only supported as a call argument",
		},
		{
			name: "addr_of_struct_return_refuses",
			source: goPrintProgram + `
type T struct{ B int }
func f() *T {
	t := T{B: 20}
	return &t
}
func main() {
	_ = f
	fmt.Println("done")
}
`,
			fingerprint: "only supported as a call argument",
		},
		{
			name: "addr_of_pointer_refuses",
			source: goPrintProgram + `
func main() {
	x := 20
	p := &x
	q := &p
	_ = q
	fmt.Println("done")
}
`,
			fingerprint: "(**T) not yet supported",
		},
		{
			name: "addr_of_side_effect_place_refuses",
			source: goPrintProgram + `
func marker(n int) int { fmt.Println(n); return n }
func main() {
	a := [3]int{10, 20, 30}
	p := &a[marker(1)]
	_ = p
	fmt.Println("done")
}
`,
			fingerprint: "address of a place with side effects not yet supported",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			_, err := gosla.Transpile(path)
			var refuse *gosla.Refusal
			if !errors.As(err, &refuse) || !refuse.Pos.IsValid() || !strings.Contains(refuse.Msg, tc.fingerprint) {
				t.Errorf("wanted a positioned refusal containing %q; got %v", tc.fingerprint, err)
			}
			target := filepath.Join(dir, "main.sla")
			if rc := runMain([]string{"emit", path, "-o", target}); rc != 1 {
				t.Errorf("gosla emit exit = %d; want 1", rc)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("failed translation left an output at %s: stat error %v", target, err)
			}
		})
	}
}

// TestDerefRefusals pins the G3 aggregate gate (task 170, Muse DM
// 48554): deref of an aggregate value stays a loud refusal. SLA-side
// evidence (raw probes s-g3*, pinned sa dd853f20): struct deref
// returns the value but double-frees at drop (s-g3b/s-g3c vs
// plain-copy control s-g3c1), Vec deref panics (s-g3d, code 32),
// array deref segfaults (s-g3j, rc=139), map deref hits
// BorrowUseAfterInvalidation (s-g3k2).
func TestDerefRefusals(t *testing.T) {
	cases := []struct {
		name        string
		source      string
		fingerprint string
	}{
		{
			name: "deref_struct_value_refuses",
			source: goPrintProgram + `
type T struct{ B int }
func get(p *T) T {
	return *p
}
func main() {
	_ = get
	fmt.Println("done")
}
`,
			fingerprint: "deref of main.T value not yet supported",
		},
		{
			name: "deref_slice_value_refuses",
			source: goPrintProgram + `
func get(p *[]int) []int {
	return *p
}
func main() {
	_ = get
	fmt.Println("done")
}
`,
			fingerprint: "deref of []int value not yet supported",
		},
		{
			name: "deref_map_value_refuses",
			source: goPrintProgram + `
func get(p *map[int]int) map[int]int {
	return *p
}
func main() {
	_ = get
	fmt.Println("done")
}
`,
			fingerprint: "deref of map[int]int value not yet supported",
		},
		{
			name: "deref_array_value_refuses",
			source: goPrintProgram + `
func get(p *[3]int) [3]int {
	return *p
}
func main() {
	_ = get
	fmt.Println("done")
}
`,
			fingerprint: "deref of [3]int value not yet supported",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			_, err := gosla.Transpile(path)
			var refuse *gosla.Refusal
			if !errors.As(err, &refuse) || !refuse.Pos.IsValid() || !strings.Contains(refuse.Msg, tc.fingerprint) {
				t.Errorf("wanted a positioned refusal containing %q; got %v", tc.fingerprint, err)
			}
			target := filepath.Join(dir, "main.sla")
			if rc := runMain([]string{"emit", path, "-o", target}); rc != 1 {
				t.Errorf("gosla emit exit = %d; want 1", rc)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("failed translation left an output at %s: stat error %v", target, err)
			}
		})
	}
}

// TestIOUnlockRefusals pins the IO-surface unlock boundaries (task 170,
// Muse DM 49053): os.ReadDir and fmt.Scan stay loud refusals, os.Exit
// outside main stays a loud refusal (sa_sys_exit is not implemented in
// the pinned toolchain), error values may only be compared to nil, and
// the synthesised __gosla_* helper names are reserved.
func TestIOUnlockRefusals(t *testing.T) {
	cases := []struct {
		name        string
		source      string
		fingerprint string
	}{
		{
			name:        "walk_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\"; \"path/filepath\")\nfunc main() { err := filepath.Walk(\".\", func(path string, info os.FileInfo, err error) error { fmt.Println(path); return nil }); if err != nil { fmt.Println(\"err\") } }\n",
			fingerprint: "filepath.Walk is not yet supported",
		},
		{
			name:        "walkdir_refuses",
			source:      "package main\nimport (\"fmt\"; \"io/fs\"; \"path/filepath\")\nfunc main() { err := filepath.WalkDir(\".\", func(path string, d fs.DirEntry, err error) error { fmt.Println(path); return nil }); if err != nil { fmt.Println(\"err\") } }\n",
			fingerprint: "filepath.WalkDir is not yet supported",
		},
		{
			name:        "filemode_string_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { es, _ := os.ReadDir(\".\"); fmt.Println(es[0].Type().String()) }\n",
			fingerprint: "FileMode.String is not yet supported",
		},
		{
			name:        "direntry_info_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { es, _ := os.ReadDir(\".\"); info, _ := es[0].Info(); fmt.Println(info.Name()) }\n",
			fingerprint: "DirEntry.Info is not yet supported",
		},
		{
			name:        "fileinfo_modtime_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { info, _ := os.Stat(\".\"); fmt.Println(info.ModTime()) }\n",
			fingerprint: "FileInfo.ModTime is not yet supported",
		},
		{
			name:        "fprint_writer_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Fprintln(os.Stdin, \"hi\") }\n",
			fingerprint: "only supported for os.Stderr and os.Stdout",
		},
		{
			name:        "fprintf_verb_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Fprintf(os.Stderr, \"%f\\n\", 1.5) }\n",
			fingerprint: "fmt.Fprintf verb %f not yet supported",
		},
		{
			name:        "readdir_expr_position_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Println(os.ReadDir(\".\")) }\n",
			fingerprint: "only supported in assignment position",
		},
		{
			name:        "stat_expr_position_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Println(os.Stat(\".\")) }\n",
			fingerprint: "only supported in assignment position",
		},
		{
			name:        "scan_refuses",
			source:      "package main\nimport \"fmt\"\nfunc main() { var s string; fmt.Scan(&s); fmt.Println(s) }\n",
			fingerprint: "fmt.Scan is not yet supported",
		},
		{
			name:        "exit_outside_main_refuses",
			source:      "package main\nimport \"os\"\nfunc f() { os.Exit(1) }\nfunc main() { f() }\n",
			fingerprint: "os.Exit outside main is not yet supported",
		},
		{
			name:        "error_print_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { b, err := os.ReadFile(\"x\"); fmt.Println(err); fmt.Println(len(b)) }\n",
			fingerprint: "error value \"err\" cannot be used here",
		},
		{
			name:        "readfile_expr_position_refuses",
			source:      "package main\nimport (\"fmt\"; \"os\")\nfunc main() { fmt.Println(os.ReadFile(\"x\")) }\n",
			fingerprint: "only supported in assignment position",
		},
		{
			name:        "readall_expr_position_refuses",
			source:      "package main\nimport (\"fmt\"; \"io\"; \"os\")\nfunc main() { fmt.Println(io.ReadAll(os.Stdin)) }\n",
			fingerprint: "only supported in assignment position",
		},
		{
			name:        "slice_literal_side_effect_refuses",
			source:      "package main\nimport (\"bytes\"; \"fmt\")\nfunc marker() int { return 65 }\nfunc main() { fmt.Println(bytes.Contains([]byte{byte(marker())}, []byte{65})) }\n",
			fingerprint: "bind this slice literal before using it in an expression",
		},
		{
			name:        "helper_name_collision_refuses",
			source:      "package main\nimport \"fmt\"\nfunc __gosla_os_args() { fmt.Println(\"x\") }\nfunc main() { fmt.Println(\"done\") }\n",
			fingerprint: "reserved for the gosla IO helpers",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeSemanticInput(t, dir, "main.go", tc.source)
			_, err := gosla.Transpile(path)
			var refuse *gosla.Refusal
			if !errors.As(err, &refuse) || !refuse.Pos.IsValid() || !strings.Contains(refuse.Msg, tc.fingerprint) {
				t.Errorf("wanted a positioned refusal containing %q; got %v", tc.fingerprint, err)
			}
			target := filepath.Join(dir, "main.sla")
			if rc := runMain([]string{"emit", path, "-o", target}); rc != 1 {
				t.Errorf("gosla emit exit = %d; want 1", rc)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("failed translation left an output at %s: stat error %v", target, err)
			}
		})
	}
}
