package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
