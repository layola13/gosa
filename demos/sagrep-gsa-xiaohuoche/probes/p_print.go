package main

import (
	"fmt"
	"os"
	"strings"
)

// Print + walk-back decomposition probe. Usage: p_print MODE FILE
// Corpus: 80B lines, high = every 2nd line hit, needle at col 0
// (high10) or col 40 (high10mid). 10MB -> 62.5k matches.
// Modes:
//  scan:  -c shape (Index needle + Index \n, jump line)
//  wb:    scan + walk-back byte loop, no appends/print
//  wbfwd: scan + forward Index("\n") line-start tracking
//  app:   scan + wb + appends starts/ends (grow)
//  (make 3-arg cap form: gosla refuses, probed 50426)
//  cur:   app + WriteString per line (current main.go shape)
//  chunk16: app + WriteString of concat16 line slices
//  chunk4:  app + WriteString of concat4 line slices
//  join:  app + []string lines + tree concat16 join + 1 write
//  (buf += in loop: LoopConditionalConsume checker refusal, probed 50426)
//  printf: app + fmt.Printf("%s:%s\n", name, line) per line
//  pfx:   app + []string name+":"+line+"\n" + chunk16 write
//  slice: 62.5k substring slices only (sum lens)
//  ws:    WriteString same 80B slice x62500
//  big:   one WriteString of hay[:5000000] (output floor)
func main() {
	mode := os.Args[1]
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		os.Exit(2)
	}
	hay := string(data)
	needle := "needle-xyz"
	total := 0
	count := 0
	if mode == "big" {
		os.Stdout.WriteString(hay[:5000000])
		count = 1
	} else if mode == "ws" {
		i := 0
		for i < 62500 {
			os.Stdout.WriteString(hay[:80])
			i = i + 1
		}
		count = i
	} else if mode == "slice" {
		i := 0
		pos := 0
		for i < 62500 {
			s := hay[pos : pos+80]
			total = total + len(s)
			pos = pos + 160
			i = i + 1
		}
		count = i
	} else {
		starts := []int{}
		ends := []int{}
		pos := 0
		lnStart := 0
		for {
			rel := strings.Index(hay[pos:], needle)
			if rel < 0 {
				break
			}
			m := pos + rel
			count = count + 1
			nl := strings.Index(hay[m:], "\n")
			end := len(hay)
			if nl >= 0 {
				end = m + nl
			}
			if mode != "scan" {
				start := m
				if mode == "wbhyb" {
					start = m
					steps := 0
					found := false
					for start > 0 {
						if hay[start-1] == 10 {
							found = true
							break
						}
						start = start - 1
						steps = steps + 1
						if steps >= 8 {
							break
						}
					}
					if !found && start > 0 {
						cur := lnStart
						for cur < m {
							r2 := strings.Index(hay[cur:m], "\n")
							if r2 < 0 {
								break
							}
							cur = cur + r2 + 1
						}
						start = cur
					}
				} else if mode == "wbfwd" {
					cur := lnStart
					for cur < m {
						r2 := strings.Index(hay[cur:m], "\n")
						if r2 < 0 {
							break
						}
						cur = cur + r2 + 1
					}
					start = cur
				} else {
					for start > 0 {
						if hay[start-1] == 10 {
							break
						}
						start = start - 1
					}
				}
				if mode == "wb" || mode == "wbfwd" || mode == "wbhyb" {
					total = total + start
				} else {
					starts = append(starts, start)
					ends = append(ends, end)
				}
			}
			if nl < 0 {
				break
			}
			pos = end + 1
			lnStart = pos
		}
		total = total + len(starts) + len(ends)
		if mode == "cur" {
			mi := 0
			for mi < len(starts) {
				os.Stdout.WriteString(hay[starts[mi] : ends[mi]+1])
				mi = mi + 1
			}
		} else if mode == "chunk16" || mode == "chunk4" {
			step := 16
			if mode == "chunk4" {
				step = 4
			}
			mi := 0
			for mi+step <= len(starts) {
				if step == 16 {
					os.Stdout.WriteString(hay[starts[mi]:ends[mi]+1] + hay[starts[mi+1]:ends[mi+1]+1] + hay[starts[mi+2]:ends[mi+2]+1] + hay[starts[mi+3]:ends[mi+3]+1] + hay[starts[mi+4]:ends[mi+4]+1] + hay[starts[mi+5]:ends[mi+5]+1] + hay[starts[mi+6]:ends[mi+6]+1] + hay[starts[mi+7]:ends[mi+7]+1] + hay[starts[mi+8]:ends[mi+8]+1] + hay[starts[mi+9]:ends[mi+9]+1] + hay[starts[mi+10]:ends[mi+10]+1] + hay[starts[mi+11]:ends[mi+11]+1] + hay[starts[mi+12]:ends[mi+12]+1] + hay[starts[mi+13]:ends[mi+13]+1] + hay[starts[mi+14]:ends[mi+14]+1] + hay[starts[mi+15]:ends[mi+15]+1])
				} else {
					os.Stdout.WriteString(hay[starts[mi]:ends[mi]+1] + hay[starts[mi+1]:ends[mi+1]+1] + hay[starts[mi+2]:ends[mi+2]+1] + hay[starts[mi+3]:ends[mi+3]+1])
				}
				mi = mi + step
			}
			for mi < len(starts) {
				os.Stdout.WriteString(hay[starts[mi] : ends[mi]+1])
				mi = mi + 1
			}
		} else if mode == "join" {
			parts := []string{}
			mi := 0
			for mi < len(starts) {
				parts = append(parts, hay[starts[mi]:ends[mi]+1])
				mi = mi + 1
			}
			for len(parts) > 16 {
				nxt := []string{}
				i := 0
				for i+16 <= len(parts) {
					nxt = append(nxt, parts[i]+parts[i+1]+parts[i+2]+parts[i+3]+parts[i+4]+parts[i+5]+parts[i+6]+parts[i+7]+parts[i+8]+parts[i+9]+parts[i+10]+parts[i+11]+parts[i+12]+parts[i+13]+parts[i+14]+parts[i+15])
					i = i + 16
				}
				for i < len(parts) {
					nxt = append(nxt, parts[i])
					i = i + 1
				}
				parts = nxt
			}
			i2 := 0
			for i2 < len(parts) {
				os.Stdout.WriteString(parts[i2])
				i2 = i2 + 1
			}
		} else if mode == "lines16" {
			parts := []string{}
			mi := 0
			for mi < len(starts) {
				parts = append(parts, hay[starts[mi]:ends[mi]+1])
				mi = mi + 1
			}
			i := 0
			for i+16 <= len(parts) {
				os.Stdout.WriteString(parts[i] + parts[i+1] + parts[i+2] + parts[i+3] + parts[i+4] + parts[i+5] + parts[i+6] + parts[i+7] + parts[i+8] + parts[i+9] + parts[i+10] + parts[i+11] + parts[i+12] + parts[i+13] + parts[i+14] + parts[i+15])
				i = i + 16
			}
			for i < len(parts) {
				os.Stdout.WriteString(parts[i])
				i = i + 1
			}
		} else if mode == "pfx5" {
			prefix := "input.txt" + ":"
			mi := 0
			for mi+5 <= len(starts) {
				os.Stdout.WriteString(prefix + hay[starts[mi]:ends[mi]] + "\n" + prefix + hay[starts[mi+1]:ends[mi+1]] + "\n" + prefix + hay[starts[mi+2]:ends[mi+2]] + "\n" + prefix + hay[starts[mi+3]:ends[mi+3]] + "\n" + prefix + hay[starts[mi+4]:ends[mi+4]] + "\n")
				mi = mi + 5
			}
			for mi < len(starts) {
				os.Stdout.WriteString(prefix + hay[starts[mi]:ends[mi]] + "\n")
				mi = mi + 1
			}
		} else if mode == "printf" {
			mi := 0
			for mi < len(starts) {
				fmt.Printf("%s:%s\n", "input.txt", hay[starts[mi]:ends[mi]])
				mi = mi + 1
			}
		} else if mode == "pfx" {
			parts := []string{}
			mi := 0
			for mi < len(starts) {
				parts = append(parts, "input.txt"+":"+hay[starts[mi]:ends[mi]]+"\n")
				mi = mi + 1
			}
			i := 0
			for i+16 <= len(parts) {
				os.Stdout.WriteString(parts[i] + parts[i+1] + parts[i+2] + parts[i+3] + parts[i+4] + parts[i+5] + parts[i+6] + parts[i+7] + parts[i+8] + parts[i+9] + parts[i+10] + parts[i+11] + parts[i+12] + parts[i+13] + parts[i+14] + parts[i+15])
				i = i + 16
			}
			for i < len(parts) {
				os.Stdout.WriteString(parts[i])
				i = i + 1
			}
		}
	}
	fmt.Fprintf(os.Stderr, "%s %d %d\n", mode, count, total)
}
