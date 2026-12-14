package main

import (
	"fmt"
	"os"
	"strings"
)

// Muse 53794 determination variants: int-pair collection,
// slice-at-flush, IndexByte candidate location.
func main() {
	mode := os.Args[1]
	path := os.Args[2]
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read err")
		os.Exit(2)
	}
	text := string(data)
	needle := "needle-xyz"
	count := 0
	pos := 0
	if mode == "pairint" {
		se := []int{}
		for {
			rel := strings.Index(text[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			nl := strings.Index(text[m:], "\n")
			end := len(text)
			if nl >= 0 {
				end = m + nl
			}
			start := strings.LastIndexByte(text[:m], 10) + 1
			se = append(se, start)
			se = append(se, end+1)
			if len(se) == 128 {
				se = []int{}
			}
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		fmt.Println(count)
		return
	}
	if mode == "pairintflush" {
		se := []int{}
		for {
			rel := strings.Index(text[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			nl := strings.Index(text[m:], "\n")
			end := len(text)
			if nl >= 0 {
				end = m + nl
			}
			start := strings.LastIndexByte(text[:m], 10) + 1
			se = append(se, start)
			se = append(se, end+1)
			if len(se) == 128 {
				os.Stdout.WriteString(text[se[0]:se[1]] + text[se[2]:se[3]] + text[se[4]:se[5]] + text[se[6]:se[7]] + text[se[8]:se[9]] + text[se[10]:se[11]] + text[se[12]:se[13]] + text[se[14]:se[15]] + text[se[16]:se[17]] + text[se[18]:se[19]] + text[se[20]:se[21]] + text[se[22]:se[23]] + text[se[24]:se[25]] + text[se[26]:se[27]] + text[se[28]:se[29]] + text[se[30]:se[31]] + text[se[32]:se[33]] + text[se[34]:se[35]] + text[se[36]:se[37]] + text[se[38]:se[39]] + text[se[40]:se[41]] + text[se[42]:se[43]] + text[se[44]:se[45]] + text[se[46]:se[47]] + text[se[48]:se[49]] + text[se[50]:se[51]] + text[se[52]:se[53]] + text[se[54]:se[55]] + text[se[56]:se[57]] + text[se[58]:se[59]] + text[se[60]:se[61]] + text[se[62]:se[63]] + text[se[64]:se[65]] + text[se[66]:se[67]] + text[se[68]:se[69]] + text[se[70]:se[71]] + text[se[72]:se[73]] + text[se[74]:se[75]] + text[se[76]:se[77]] + text[se[78]:se[79]] + text[se[80]:se[81]] + text[se[82]:se[83]] + text[se[84]:se[85]] + text[se[86]:se[87]] + text[se[88]:se[89]] + text[se[90]:se[91]] + text[se[92]:se[93]] + text[se[94]:se[95]] + text[se[96]:se[97]] + text[se[98]:se[99]] + text[se[100]:se[101]] + text[se[102]:se[103]] + text[se[104]:se[105]] + text[se[106]:se[107]] + text[se[108]:se[109]] + text[se[110]:se[111]] + text[se[112]:se[113]] + text[se[114]:se[115]] + text[se[116]:se[117]] + text[se[118]:se[119]] + text[se[120]:se[121]] + text[se[122]:se[123]] + text[se[124]:se[125]] + text[se[126]:se[127]])
				se = []int{}
			}
			if nl < 0 {
				break
			}
			pos = end + 1
		}
		fmt.Println(count)
		return
	}
	fmt.Fprintln(os.Stderr, "bad mode")
	os.Exit(2)
}
