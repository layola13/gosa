// Muse 52861 skip-cache correctness probe: alternating needles
// (cache thrash), >64B needle (local-table path), fold shape,
// LastIndex. Output compared byte-for-byte vs go run oracle.
package main

import (
	"fmt"
	"strings"
)

func main() {
	hay := "xx needle-xyz yy abc zz needle-xyz ww xyz needle-xyz abc"
	needles := []string{"needle-xyz", "abc", "needle-xyz", "xyz", "absent", "abc", "needle-xyz", "x", "needle-xyz"}
	for _, n := range needles {
		fmt.Println(strings.Index(hay, n))
	}
	long := ""
	for i := 0; i < 70; i++ {
		long = long + "q"
	}
	long = long + "tail"
	hay2 := "pre " + long + " mid " + long + " post"
	fmt.Println(strings.Index(hay2, long))
	fmt.Println(strings.Index(hay2, "tail"))
	fmt.Println(strings.Index(hay, "needle-xyz"))
	// periodic / adversarial shapes
	adv := ""
	for i := 0; i < 500; i++ {
		adv = adv + "a"
	}
	adv = adv + "b"
	a99 := ""
	for i := 0; i < 99; i++ {
		a99 = a99 + "a"
	}
	fmt.Println(strings.Index(adv, a99+"b"))
	fmt.Println(strings.Index(adv, a99+"c"))
	// fold shape: hay2lower defined by ToLower, Index-only use
	mixed := "XX Needle-XYZ yy ABC zz NEEDLE-xyz"
	lower := strings.ToLower(mixed)
	fmt.Println(strings.Index(lower, "needle-xyz"))
	fmt.Println(strings.Index(lower, "abc"))
	fmt.Println(strings.Index(lower, "needle-xyz"))
	// empty needle / needle longer than hay
	fmt.Println(strings.Index(hay, ""))
	fmt.Println(strings.Index("ab", "abcdef"))
}
