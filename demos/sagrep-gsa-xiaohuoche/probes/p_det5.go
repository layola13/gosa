// Muse 53229 determination probe: print concat Vec copy vs writev shape.
// Usage: p_det5 <mode> <path>   (stdout -> /dev/null in timing)
package main

import (
	"fmt"
	"os"
	"strings"
)

func scanMode(mode string, text string, needle string) int {
	count := 0
	parts := []string{}
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		nl := strings.Index(text[m:], "\n")
		if nl < 0 {
			break
		}
		end := m + nl
		if mode != "pair" {
			start := strings.LastIndexByte(text[:m], 10) + 1
			if end < len(text) {
				parts = append(parts, text[start:end+1])
			} else {
				parts = append(parts, text[start:end]+"\n")
			}
			if mode == "scanconcat16" && len(parts) == 16 {
				os.Stdout.WriteString(parts[0]+parts[1]+parts[2]+parts[3]+parts[4]+parts[5]+parts[6]+parts[7]+parts[8]+parts[9]+parts[10]+parts[11]+parts[12]+parts[13]+parts[14]+parts[15])
				parts = []string{}
			}
			if len(parts) == 64 {
				if mode == "scanconcat" {
					os.Stdout.WriteString(parts[0]+parts[1]+parts[2]+parts[3]+parts[4]+parts[5]+parts[6]+parts[7]+parts[8]+parts[9]+parts[10]+parts[11]+parts[12]+parts[13]+parts[14]+parts[15]+parts[16]+parts[17]+parts[18]+parts[19]+parts[20]+parts[21]+parts[22]+parts[23]+parts[24]+parts[25]+parts[26]+parts[27]+parts[28]+parts[29]+parts[30]+parts[31]+parts[32]+parts[33]+parts[34]+parts[35]+parts[36]+parts[37]+parts[38]+parts[39]+parts[40]+parts[41]+parts[42]+parts[43]+parts[44]+parts[45]+parts[46]+parts[47]+parts[48]+parts[49]+parts[50]+parts[51]+parts[52]+parts[53]+parts[54]+parts[55]+parts[56]+parts[57]+parts[58]+parts[59]+parts[60]+parts[61]+parts[62]+parts[63])
				} else if mode == "scanperpart" {
					j := 0
					for j < 64 {
						os.Stdout.WriteString(parts[j])
						j = j + 1
					}
				}
				parts = []string{}
			}
		}
		pos = end + 1
	}
	return count + len(parts)
}

func flushMode(mode string, text string) int {
	parts := []string{}
	p := 0
	for p < 64 {
		parts = append(parts, text[p*160:p*160+80])
		p = p + 1
	}
	sum := 0
	p = 0
	for p < 9766 {
		if mode == "concatonly" {
			os.Stdout.WriteString(parts[0]+parts[1]+parts[2]+parts[3]+parts[4]+parts[5]+parts[6]+parts[7]+parts[8]+parts[9]+parts[10]+parts[11]+parts[12]+parts[13]+parts[14]+parts[15]+parts[16]+parts[17]+parts[18]+parts[19]+parts[20]+parts[21]+parts[22]+parts[23]+parts[24]+parts[25]+parts[26]+parts[27]+parts[28]+parts[29]+parts[30]+parts[31]+parts[32]+parts[33]+parts[34]+parts[35]+parts[36]+parts[37]+parts[38]+parts[39]+parts[40]+parts[41]+parts[42]+parts[43]+parts[44]+parts[45]+parts[46]+parts[47]+parts[48]+parts[49]+parts[50]+parts[51]+parts[52]+parts[53]+parts[54]+parts[55]+parts[56]+parts[57]+parts[58]+parts[59]+parts[60]+parts[61]+parts[62]+parts[63])
		} else {
			s := parts[0]+parts[1]+parts[2]+parts[3]+parts[4]+parts[5]+parts[6]+parts[7]+parts[8]+parts[9]+parts[10]+parts[11]+parts[12]+parts[13]+parts[14]+parts[15]+parts[16]+parts[17]+parts[18]+parts[19]+parts[20]+parts[21]+parts[22]+parts[23]+parts[24]+parts[25]+parts[26]+parts[27]+parts[28]+parts[29]+parts[30]+parts[31]+parts[32]+parts[33]+parts[34]+parts[35]+parts[36]+parts[37]+parts[38]+parts[39]+parts[40]+parts[41]+parts[42]+parts[43]+parts[44]+parts[45]+parts[46]+parts[47]+parts[48]+parts[49]+parts[50]+parts[51]+parts[52]+parts[53]+parts[54]+parts[55]+parts[56]+parts[57]+parts[58]+parts[59]+parts[60]+parts[61]+parts[62]+parts[63]
			sum = sum + len(s)
		}
		p = p + 1
	}
	return sum + p*64
}

func writeMode(mode string, text string) int {
	count := 0
	if mode == "writeonly" {
		p := 0
		for p < 9766 {
			os.Stdout.WriteString(text[0:5120])
			count = count + 64
			p = p + 1
		}
	} else {
		p := 0
		for p < 625000 {
			os.Stdout.WriteString(text[p*160 : p*160+80])
			count = count + 1
			p = p + 1
		}
	}
	return count
}

func main() {
	mode := os.Args[1]
	path := os.Args[2]
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read err")
		os.Exit(2)
	}
	text := string(data)
	nul := string([]byte{0})
	if strings.Index(text, nul) >= 0 {
		fmt.Fprintln(os.Stderr, "binary?!")
	}
	sum := 0
	if mode == "read" {
		sum = len(text)
	} else if mode == "concatonly" || mode == "strconcat" {
		sum = flushMode(mode, text)
	} else if mode == "writeonly" || mode == "perpartonly" {
		sum = writeMode(mode, text)
	} else {
		sum = scanMode(mode, text, "needle-xyz")
	}
	fmt.Fprintln(os.Stderr, mode, sum)
}
