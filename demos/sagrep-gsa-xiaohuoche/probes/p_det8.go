// Muse 53484 determination probe: Fprint string-operand fusion.
// Usage: p_det8 <mode> <path>   (stdout -> /dev/null in timing)
// 625k iterations, line = 80B slice of high corpus at advancing
// pos, name = "high.txt". Shapes mirror sagrep main.go
// Fprint/Fprintln/Fprintf uses plus WriteString controls.
package main

import (
	"fmt"
	"os"
)

func looponlyMode(text string, name string) int {
	acc := 0
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		acc = acc + len(line) + 8
		pos = pos + 160
		p = p + 1
	}
	return acc
}

func ws1Mode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		os.Stdout.WriteString(line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func ws2chainMode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		nm := "high.txt"
		os.Stdout.WriteString(nm + line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func ws3chainMode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		nm := "high.txt"
		os.Stdout.WriteString(nm + ":" + line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func fprint1Mode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		fmt.Fprint(os.Stdout, line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func fprintln1Mode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		fmt.Fprintln(os.Stdout, line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func fprint2Mode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		nm := "high.txt"
		fmt.Fprint(os.Stdout, nm, line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func fprintf2Mode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		nm := "high.txt"
		fmt.Fprintf(os.Stdout, "%s: %s\n", nm, line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func fprintintMode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		nm := "high.txt"
		fmt.Fprintln(os.Stdout, nm, p)
		acc := len(line)
		pos = pos + 160 + acc - 80
		p = p + 1
	}
	return p
}

func fprintfintMode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		nm := "high.txt"
		fmt.Fprintf(os.Stdout, "%s:%d\n", nm, p)
		acc := len(line)
		pos = pos + 160 + acc - 80
		p = p + 1
	}
	return p
}

func fprintchainMode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		nm := "high.txt"
		fmt.Fprint(os.Stdout, nm+":"+line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func fprintlnchainMode(text string, name string) int {
	pos := 0
	p := 0
	for p < 625000 {
		line := text[pos : pos+80]
		nm := "high.txt"
		fmt.Fprintln(os.Stdout, nm+":"+line)
		pos = pos + 160
		p = p + 1
	}
	return p
}

func main() {
	mode := os.Args[1]
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "read fail")
		os.Exit(1)
	}
	text := string(data)
	name := "high.txt"
	sum := 0
	switch mode {
	case "looponly":
		sum = looponlyMode(text, name)
	case "ws1":
		sum = ws1Mode(text, name)
	case "ws2chain":
		sum = ws2chainMode(text, name)
	case "ws3chain":
		sum = ws3chainMode(text, name)
	case "fprint1":
		sum = fprint1Mode(text, name)
	case "fprintln1":
		sum = fprintln1Mode(text, name)
	case "fprint2":
		sum = fprint2Mode(text, name)
	case "fprintf2":
		sum = fprintf2Mode(text, name)
	case "fprintint":
		sum = fprintintMode(text, name)
	case "fprintfint":
		sum = fprintfintMode(text, name)
	case "fprintchain":
		sum = fprintchainMode(text, name)
	case "fprintlnchain":
		sum = fprintlnchainMode(text, name)
	}
	fmt.Fprintln(os.Stderr, sum)
}
