// Muse 53229 probe: write_concat writev shapes vs go run oracle.
package main

import (
	"fmt"
	"os"
)

func main() {
	a := "alpha"
	b := ""
	c := "gamma-delta"
	os.Stdout.WriteString(a + b + c + "\n")
	os.Stdout.WriteString("" + "" + "" + "empty3\n")
	s := "0123456789"
	os.Stdout.WriteString(s[2:5] + "|" + s[:3] + "|" + s[7:] + "\n")
	fmt.Fprintln(os.Stderr, "err" + "-" + "line")
	parts := []string{}
	i := 0
	for i < 64 {
		parts = append(parts, "x")
		i = i + 1
	}
	os.Stdout.WriteString(parts[0]+parts[1]+parts[2]+parts[3]+parts[4]+parts[5]+parts[6]+parts[7]+parts[8]+parts[9]+parts[10]+parts[11]+parts[12]+parts[13]+parts[14]+parts[15]+parts[16]+parts[17]+parts[18]+parts[19]+parts[20]+parts[21]+parts[22]+parts[23]+parts[24]+parts[25]+parts[26]+parts[27]+parts[28]+parts[29]+parts[30]+parts[31]+parts[32]+parts[33]+parts[34]+parts[35]+parts[36]+parts[37]+parts[38]+parts[39]+parts[40]+parts[41]+parts[42]+parts[43]+parts[44]+parts[45]+parts[46]+parts[47]+parts[48]+parts[49]+parts[50]+parts[51]+parts[52]+parts[53]+parts[54]+parts[55]+parts[56]+parts[57]+parts[58]+parts[59]+parts[60]+parts[61]+parts[62]+parts[63] + "\n")
	os.Stdout.WriteString(a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + "\n")
	fmt.Println("done")
}
