package main

import (
	"path/filepath"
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
