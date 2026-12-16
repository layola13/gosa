package main

// det20 gosla-side -i fold pricing (Muse 55870): count-only
// scan loops over a file, shapes mirroring sagrep scanSource
// (lowerView alias + conditional ToLower so emitter fuses
// fold-index). Modes: plain, fold, tolower (materialise +
// len), foldc (count only, no line work either way).
import (
	"fmt"
	"os"
	"strings"
)

func scanPlain(text string, needle string) int {
	search := text
	count := 0
	pos := 0
	for {
		rel := strings.Index(search[pos:], needle)
		if rel < 0 {
			break
		}
		count++
		pos += rel + 1
	}
	return count
}

func scanFold(text string, needle string, flagI bool) int {
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	pos := 0
	for {
		rel := strings.Index(search[pos:], needle)
		if rel < 0 {
			break
		}
		count++
		pos += rel + 1
	}
	return count
}

func main() {
	mode := os.Args[1]
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Println("read error")
		return
	}
	text := string(data)
	needle := os.Args[3]
	switch mode {
	case "plain":
		fmt.Println(scanPlain(text, needle))
	case "fold":
		fmt.Println(scanFold(text, strings.ToLower(needle), true))
	case "tolower":
		lowered := strings.ToLower(text)
		fmt.Println(len(lowered))
	default:
		fmt.Println("bad mode")
	}
}
