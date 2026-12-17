package main

// det23 gosla-side low/sci-r pricing (Muse 56985):
// parts/print per-match layers + walk concat layers.
// Tree modes: collect (prefix+name append), collectnp
// (name append only), collectpre (prefix slice append),
// gather (main.go names/texts/binaries), streamc
// (count), streamfull (scanMulti parts, no write),
// streamtail (tail slot only, no write), streamse
// (int start/end pairs, no write), streamconcat
// (prefix+tail concat slot, no write), streamwrite
// (parts + 64-piece flush write), streamwrite2 (tail
// slots + prefix-interleaved flush write).
// Big modes: bigread, bignul, bigscanc, bigparts,
// bigse, bigwrite (plain se + slice-chain flush).
import (
	"fmt"
	"os"
	"strings"
)

func scanCount(text string, needle string) int {
	count := 0
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		count = count + 1
		m := pos + rel
		nl := strings.Index(text[m:], "\n")
		if nl < 0 {
			break
		}
		pos = m + nl + 1
	}
	return count
}

func scanParts(text string, needle string, prefix string) int {
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	pos := 0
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
		tail := text[start:end]
		if end < len(text) {
			tail = text[start : end+1]
		} else {
			tail = text[start:end] + "\n"
		}
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = tail
		} else {
			parts = append(parts, tail)
		}
		pn = pn + 1
		if pn == 64 {
			pn = 0
			pfull = 1
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	return count + pn
}

func scanTail(text string, needle string) int {
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	pos := 0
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
		tail := text[start:end]
		if end < len(text) {
			tail = text[start : end+1]
		} else {
			tail = text[start:end] + "\n"
		}
		if pfull == 1 {
			parts[pn] = tail
		} else {
			parts = append(parts, tail)
		}
		pn = pn + 1
		if pn == 32 {
			pn = 0
			pfull = 1
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	return count + pn
}

func scanSE(text string, needle string) int {
	count := 0
	se := []int{}
	pos := 0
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
		if len(se) == 512 {
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	return count + len(se)
}

func scanConcat(text string, needle string, prefix string) int {
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	pos := 0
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
		if pfull == 1 {
			parts[pn] = prefix + text[start:end] + "\n"
		} else {
			parts = append(parts, prefix+text[start:end]+"\n")
		}
		pn = pn + 1
		if pn == 64 {
			pn = 0
			pfull = 1
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	return count + pn
}

func scanWrite(text string, needle string, prefix string) int {
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	pos := 0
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
		tail := text[start:end]
		if end < len(text) {
			tail = text[start : end+1]
		} else {
			tail = text[start:end] + "\n"
		}
		if pfull == 1 {
			parts[pn] = prefix[0:len(prefix)]
		} else {
			parts = append(parts, prefix[0:len(prefix)])
		}
		pn = pn + 1
		if pfull == 1 {
			parts[pn] = tail
		} else {
			parts = append(parts, tail)
		}
		pn = pn + 1
		if pn == 64 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
			pn = 0
			pfull = 1
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	mi := 0
	for mi+4 <= pn {
		os.Stdout.WriteString(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3])
		mi = mi + 4
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	return count
}

func scanWrite2(text string, needle string, prefix string) int {
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	pos := 0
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
		tail := text[start:end]
		if end < len(text) {
			tail = text[start : end+1]
		} else {
			tail = text[start:end] + "\n"
		}
		if pfull == 1 {
			parts[pn] = tail
		} else {
			parts = append(parts, tail)
		}
		pn = pn + 1
		if pn == 32 {
			os.Stdout.WriteString(prefix + parts[0] + prefix + parts[1] + prefix + parts[2] + prefix + parts[3] + prefix + parts[4] + prefix + parts[5] + prefix + parts[6] + prefix + parts[7] + prefix + parts[8] + prefix + parts[9] + prefix + parts[10] + prefix + parts[11] + prefix + parts[12] + prefix + parts[13] + prefix + parts[14] + prefix + parts[15] + prefix + parts[16] + prefix + parts[17] + prefix + parts[18] + prefix + parts[19] + prefix + parts[20] + prefix + parts[21] + prefix + parts[22] + prefix + parts[23] + prefix + parts[24] + prefix + parts[25] + prefix + parts[26] + prefix + parts[27] + prefix + parts[28] + prefix + parts[29] + prefix + parts[30] + prefix + parts[31])
			pn = 0
			pfull = 1
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	mi := 0
	for mi < pn {
		os.Stdout.WriteString(prefix + parts[mi])
		mi = mi + 1
	}
	return count
}

func fReadStr(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	return len(txt)
}

func fGather(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	txt := string(data)
	return txt
}

func fStreamC(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	return scanCount(txt, needle)
}

func fStreamFull(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return 1
	}
	return scanParts(txt, needle, path+":")
}

func fStreamTail(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return 1
	}
	return scanTail(txt, needle)
}

func fStreamSE(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return 1
	}
	return scanSE(txt, needle)
}

func fStreamConcat(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return 1
	}
	return scanConcat(txt, needle, path+":")
}

func fStreamWrite(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return 1
	}
	return scanWrite(txt, needle, path+":")
}

func fStreamWrite2(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return 1
	}
	return scanWrite2(txt, needle, path+":")
}

func walk(mode string, root string, needle string) int {
	total := 0
	stack := []string{root}
	stackTop := 1
	paths := []string{}
	texts := []string{}
	binaries := []bool{}
	nul := string([]byte{0})
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		entries, err := os.ReadDir(dir)
		if err != nil {
			total = total + 1
		} else {
			prefix := dir + "/"
			subdirs := []string{}
			ei := 0
			for ei < len(entries) {
				if entries[ei].IsDir() {
					subdirs = append(subdirs, prefix+entries[ei].Name())
				} else if mode == "collect" {
					paths = append(paths, prefix+entries[ei].Name())
				} else if mode == "collectnp" {
					paths = append(paths, entries[ei].Name())
				} else if mode == "collectpre" {
					paths = append(paths, prefix[0:len(prefix)])
				} else if entries[ei].Type().IsRegular() {
					path := prefix + entries[ei].Name()
					if mode == "readstr" {
						total = total + fReadStr(path)
					} else if mode == "gather" {
						txt := fGather(path)
						bin := strings.Index(txt, nul) >= 0
						paths = append(paths, path)
						texts = append(texts, txt)
						binaries = append(binaries, bin)
					} else if mode == "streamc" {
						total = total + fStreamC(path, needle)
					} else if mode == "streamfull" {
						total = total + fStreamFull(path, needle, nul)
					} else if mode == "streamtail" {
						total = total + fStreamTail(path, needle, nul)
					} else if mode == "streamse" {
						total = total + fStreamSE(path, needle, nul)
					} else if mode == "streamconcat" {
						total = total + fStreamConcat(path, needle, nul)
					} else if mode == "streamwrite" {
						total = total + fStreamWrite(path, needle, nul)
					} else if mode == "streamwrite2" {
						total = total + fStreamWrite2(path, needle, nul)
					} else if mode == "streamwrite3" {
						total = total + fStreamWrite3(path, needle, nul)
					}
				}
				ei = ei + 1
			}
			si := len(subdirs)
			for si > 0 {
				si = si - 1
				if stackTop < len(stack) {
					stack[stackTop] = subdirs[si]
				} else {
					stack = append(stack, subdirs[si])
				}
				stackTop = stackTop + 1
			}
		}
	}
	return total + len(paths) + len(texts) + len(binaries)
}

func bigRead(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return len(txt)
}

func bigNul(path string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return strings.Index(txt, nul) + len(txt)
}

func bigScanC(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return scanCount(txt, needle)
}

func bigParts(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return scanParts(txt, needle, path+":")
}

func bigSE(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return scanSE(txt, needle)
}


func scanWrite3(text string, needle string, prefix string) int {
	count := 0
	se := []int{}
	pos := 0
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
		if end < len(text) {
			se = append(se, end+1)
		} else {
			se = append(se, end)
		}
		if len(se) == 64 {
			os.Stdout.WriteString(prefix + text[se[0]:se[1]] + prefix + text[se[2]:se[3]] + prefix + text[se[4]:se[5]] + prefix + text[se[6]:se[7]] + prefix + text[se[8]:se[9]] + prefix + text[se[10]:se[11]] + prefix + text[se[12]:se[13]] + prefix + text[se[14]:se[15]] + prefix + text[se[16]:se[17]] + prefix + text[se[18]:se[19]] + prefix + text[se[20]:se[21]] + prefix + text[se[22]:se[23]] + prefix + text[se[24]:se[25]] + prefix + text[se[26]:se[27]] + prefix + text[se[28]:se[29]] + prefix + text[se[30]:se[31]] + prefix + text[se[32]:se[33]] + prefix + text[se[34]:se[35]] + prefix + text[se[36]:se[37]] + prefix + text[se[38]:se[39]] + prefix + text[se[40]:se[41]] + prefix + text[se[42]:se[43]] + prefix + text[se[44]:se[45]] + prefix + text[se[46]:se[47]] + prefix + text[se[48]:se[49]] + prefix + text[se[50]:se[51]] + prefix + text[se[52]:se[53]] + prefix + text[se[54]:se[55]] + prefix + text[se[56]:se[57]] + prefix + text[se[58]:se[59]] + prefix + text[se[60]:se[61]] + prefix + text[se[62]:se[63]])
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	si := 0
	for si+1 < len(se) {
		os.Stdout.WriteString(prefix + text[se[si]:se[si+1]])
		si = si + 2
	}
	return count
}

func fStreamWrite3(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	txt := string(data)
	if strings.Index(txt, nul) >= 0 {
		return 1
	}
	return scanWrite3(txt, needle, path+":")
}

func bigNulScan(path string, needle string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	n := strings.Index(txt, nul)
	return n + scanCount(txt, needle)
}

func bigNul2(path string, nul string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return strings.Index(txt, nul) + strings.Index(txt, nul)
}

func bigScan2(path string, needle string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	txt := string(data)
	return scanCount(txt, needle) + scanCount(txt, needle)
}

func main() {
	mode := os.Args[1]
	if mode == "empty" {
		fmt.Println(0)
		return
	}
	needle := os.Args[3]
	nul := string([]byte{0})
	if mode == "bigread" {
		fmt.Println(bigRead(os.Args[2]))
		return
	}
	if mode == "bignul" {
		fmt.Println(bigNul(os.Args[2], nul))
		return
	}
	if mode == "bigscanc" {
		fmt.Println(bigScanC(os.Args[2], needle))
		return
	}
	if mode == "bigparts" {
		fmt.Println(bigParts(os.Args[2], needle))
		return
	}
	if mode == "bignulscan" {
		fmt.Println(bigNulScan(os.Args[2], needle, nul))
		return
	}
	if mode == "bignul2" {
		fmt.Println(bigNul2(os.Args[2], nul))
		return
	}
	if mode == "bigscan2" {
		fmt.Println(bigScan2(os.Args[2], needle))
		return
	}
	if mode == "bigse" {
		fmt.Println(bigSE(os.Args[2], needle))
		return
	}
	fmt.Println(walk(mode, os.Args[2], needle))
}
