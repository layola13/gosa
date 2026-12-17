package main

// p_new17 55321: itoa []byte shape edge values, byte-compared
// against go run oracle.
import (
	"fmt"
	"os"
)

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := "0123456789"
	b := []byte{}
	for n > 0 {
		d := n - (n/10)*10
		b = append(b, digits[d])
		n = n / 10
	}
	i := 0
	j := len(b) - 1
	for i < j {
		t := b[i]
		b[i] = b[j]
		b[j] = t
		i = i + 1
		j = j - 1
	}
	return string(b)
}

func main() {
	vals := []int{}
	vals = append(vals, 0)
	vals = append(vals, 1)
	vals = append(vals, 9)
	vals = append(vals, 10)
	vals = append(vals, 11)
	vals = append(vals, 99)
	vals = append(vals, 100)
	vals = append(vals, 101)
	vals = append(vals, 999)
	vals = append(vals, 1000)
	vals = append(vals, 9999)
	vals = append(vals, 10000)
	vals = append(vals, 99999)
	vals = append(vals, 100000)
	vals = append(vals, 999999)
	vals = append(vals, 1000000)
	vals = append(vals, 1234567)
	vals = append(vals, 9999999)
	vals = append(vals, 10000000)
	vals = append(vals, 123456789)
	vals = append(vals, 1234567890123)
	i := 0
	for i < len(vals) {
		os.Stdout.WriteString("f.txt:" + itoa(vals[i]) + ":needle-xyz line\n")
		os.Stdout.WriteString(itoa(vals[i]) + ":needle-xyz line\n")
		os.Stdout.WriteString(itoa(vals[i]) + "\n")
		i = i + 1
	}
	// dense sweep across digit boundaries
	n := 0
	for n < 200000 {
		if n < 20 || (n >= 90 && n < 110) || (n >= 990 && n < 1010) || (n >= 9990 && n < 10010) || (n >= 99990 && n < 100010) || n >= 199990 {
			os.Stdout.WriteString(itoa(n) + "\n")
		}
		n = n + 1
	}
	fmt.Fprintln(os.Stderr, "done", len(vals))
}
