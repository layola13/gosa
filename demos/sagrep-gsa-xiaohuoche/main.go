// sagrep (gsa end) — fixed-string grep over the gosla IO surface
// (IO unlock + ReadDir/stderr/Contains unlock, gosa main d7e9d40b).
// Supports -r -n -i -c -l -F, --files, `--`, files or stdin
// (`-` = stdin), binary detection, GNU grep exit codes 0/1/2.
// Errors and the binary-match message go to stderr. Recursion is an
// explicit stack over os.ReadDir (filepath.Walk callbacks cannot be
// lowered). The scan is a strings.Index (Horspool) loop over the
// whole text, jumping past each matched line end; -i searches a
// lower-view of the text (fold-index, no lowered copy, 53716).
// Binary detection is
// strings.Index(text, string([]byte{0})) on the converted text (50710
// profiling: bytes.IndexByte lowers to an emitted Vec byte loop,
// ~25% of the low cell; native index_of NUL scan is ~4x cheaper).
// Print path (50426): matching lines are collected as strings
// during the scan (prefix built by concat, not fmt.Printf) and
// written in concat16 batches; per-line WriteString/Printf was
// 1.33/5.2us per line. Walk-back to line start stays a byte
// loop (bench shape ~1 check; mid-line needle ~47ns/byte).
// Remaining gaps (recorded in RESULT-SAGREP-GSA-170.md): empty argv
// elements are dropped by the sci args surface; in-tree file
// symlinks are searched and listed (grep -r / rg --files skip
// them; DirEntry exposes no kind, os.Stat is lstat, and
// os.Readlink is not wired, so they cannot be told from files;
// unreadable in-tree files are skipped silently);
// -i folding is ASCII-only (non-ASCII bytes compare exact). Helpers take
// only scalar/string parameters: slice-typed helper signatures are
// not yet supported, and main is split to stay under the fn-size
// guard.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func hasPrefix(s string, p string) bool {
	if len(s) < len(p) {
		return false
	}
	return s[:len(p)] == p
}

func errPath(name string, msg string) {
	fmt.Fprintf(os.Stderr, "sagrep: %s: %s\n", name, msg)
}

// statKind: 0 = absent (or broken symlink; os.Stat is lstat),
// 1 = directory, 2 = other (file or symlink).
func statKind(p string) int {
	info, err := os.Stat(p)
	if err != nil {
		return 0
	}
	if info.IsDir() {
		return 1
	}
	return 2
}

// readDirOK reports whether p can be listed as a directory;
// follows symlink-to-dir, fails on regular files.
func readDirOK(p string) bool {
	_, err := os.ReadDir(p)
	return err == nil
}

// scanSource searches one source, prints matching lines (unless
// -c/-l/binary), returns the matching-line count, negated when
// the source is binary with a match (caller prints the binary
// message). text is the original content (printed and searched;
// under -i the needle Index runs on a lower-view of text, 53716:
// alias + conditional ToLower in this function so the emitter
// fuses it into fold-index and no lowered copy is materialised;
// newline/length uses read text directly, ASCII lowering
// preserves both). binary
// is precomputed by the caller with strings.Index(text, string([]byte{0}))
// (only when !flagC && !flagL). The scan jumps pos past each
// matched line end, so same-line matches are deduped by
// construction; line end is found with strings.Index("\n")
// instead of a byte walk (49743 profiling: walks +3.18s/100MB
// high, Index-call overhead ~3.6us). A needle containing a
// newline byte is not given GNU grep's multi-pattern semantics.
// itoa renders a non-negative int (strconv.Itoa is not wired).
// 55321: []byte append + reverse + string(b) instead of
// per-digit concat (det17: itoa concat ~1.67s/100MB high -n,
// byte shape saves ~1.10s; byte() conversion is not wired in
// gosla, digits[d] indexes the byte). Retained-scratch reuse
// crashes the sa plugin codegen (countIdentifierUsesExcept
// recursion overflow), so the buffer is fresh per call.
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

// 55488 mixed writev: -n/multi lines store pieces as separate
// parts slots (prefix-view / itoa / colon-view / line slice
// incl newline) and flush as one gather-write chain, instead
// of a per-line concat alloc+copy (det18 probe: multi 0.44x,
// -n 0.69x, -n-multi 0.75x vs concat). Piece count per line is
// fixed per shape (2/3/4); an unterminated final line keeps
// the count via slice+"\n" concat (once per source). Plain
// var/literal slot stores fail the type check (primitive vs
// Str handle), so prefix/colon go through slice views. Each
// shape gets its own loop: piece stores inside scanSource
// regressed in situ (big-fn register pressure).

func scanMulti(text string, needle string, prefix string, flagI bool) int {
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	// 56985 prefix-pairs print: se int pairs + prefix/slice
	// chains fuse into the runtime prefix-pairs gather-write
	// (det23: parts slots ~390ns/match + flush index-read
	// clones ~340ns on flat5000; se pairs ~7ms/250k over
	// count). An unterminated final line keeps pair
	// (start, len) and the missing newline is written after
	// the remainder flush (it is the last line).
	se := []int{}
	pos := 0
	needNL := false
	for {
		rel := strings.Index(search[pos:], needle)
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
			needNL = true
		}
		if len(se) == 512 {
			os.Stdout.WriteString(prefix + text[se[0]:se[1]] + prefix + text[se[2]:se[3]] + prefix + text[se[4]:se[5]] + prefix + text[se[6]:se[7]] + prefix + text[se[8]:se[9]] + prefix + text[se[10]:se[11]] + prefix + text[se[12]:se[13]] + prefix + text[se[14]:se[15]] + prefix + text[se[16]:se[17]] + prefix + text[se[18]:se[19]] + prefix + text[se[20]:se[21]] + prefix + text[se[22]:se[23]] + prefix + text[se[24]:se[25]] + prefix + text[se[26]:se[27]] + prefix + text[se[28]:se[29]] + prefix + text[se[30]:se[31]] + prefix + text[se[32]:se[33]] + prefix + text[se[34]:se[35]] + prefix + text[se[36]:se[37]] + prefix + text[se[38]:se[39]] + prefix + text[se[40]:se[41]] + prefix + text[se[42]:se[43]] + prefix + text[se[44]:se[45]] + prefix + text[se[46]:se[47]] + prefix + text[se[48]:se[49]] + prefix + text[se[50]:se[51]] + prefix + text[se[52]:se[53]] + prefix + text[se[54]:se[55]] + prefix + text[se[56]:se[57]] + prefix + text[se[58]:se[59]] + prefix + text[se[60]:se[61]] + prefix + text[se[62]:se[63]] + prefix + text[se[64]:se[65]] + prefix + text[se[66]:se[67]] + prefix + text[se[68]:se[69]] + prefix + text[se[70]:se[71]] + prefix + text[se[72]:se[73]] + prefix + text[se[74]:se[75]] + prefix + text[se[76]:se[77]] + prefix + text[se[78]:se[79]] + prefix + text[se[80]:se[81]] + prefix + text[se[82]:se[83]] + prefix + text[se[84]:se[85]] + prefix + text[se[86]:se[87]] + prefix + text[se[88]:se[89]] + prefix + text[se[90]:se[91]] + prefix + text[se[92]:se[93]] + prefix + text[se[94]:se[95]] + prefix + text[se[96]:se[97]] + prefix + text[se[98]:se[99]] + prefix + text[se[100]:se[101]] + prefix + text[se[102]:se[103]] + prefix + text[se[104]:se[105]] + prefix + text[se[106]:se[107]] + prefix + text[se[108]:se[109]] + prefix + text[se[110]:se[111]] + prefix + text[se[112]:se[113]] + prefix + text[se[114]:se[115]] + prefix + text[se[116]:se[117]] + prefix + text[se[118]:se[119]] + prefix + text[se[120]:se[121]] + prefix + text[se[122]:se[123]] + prefix + text[se[124]:se[125]] + prefix + text[se[126]:se[127]] + prefix + text[se[128]:se[129]] + prefix + text[se[130]:se[131]] + prefix + text[se[132]:se[133]] + prefix + text[se[134]:se[135]] + prefix + text[se[136]:se[137]] + prefix + text[se[138]:se[139]] + prefix + text[se[140]:se[141]] + prefix + text[se[142]:se[143]] + prefix + text[se[144]:se[145]] + prefix + text[se[146]:se[147]] + prefix + text[se[148]:se[149]] + prefix + text[se[150]:se[151]] + prefix + text[se[152]:se[153]] + prefix + text[se[154]:se[155]] + prefix + text[se[156]:se[157]] + prefix + text[se[158]:se[159]] + prefix + text[se[160]:se[161]] + prefix + text[se[162]:se[163]] + prefix + text[se[164]:se[165]] + prefix + text[se[166]:se[167]] + prefix + text[se[168]:se[169]] + prefix + text[se[170]:se[171]] + prefix + text[se[172]:se[173]] + prefix + text[se[174]:se[175]] + prefix + text[se[176]:se[177]] + prefix + text[se[178]:se[179]] + prefix + text[se[180]:se[181]] + prefix + text[se[182]:se[183]] + prefix + text[se[184]:se[185]] + prefix + text[se[186]:se[187]] + prefix + text[se[188]:se[189]] + prefix + text[se[190]:se[191]] + prefix + text[se[192]:se[193]] + prefix + text[se[194]:se[195]] + prefix + text[se[196]:se[197]] + prefix + text[se[198]:se[199]] + prefix + text[se[200]:se[201]] + prefix + text[se[202]:se[203]] + prefix + text[se[204]:se[205]] + prefix + text[se[206]:se[207]] + prefix + text[se[208]:se[209]] + prefix + text[se[210]:se[211]] + prefix + text[se[212]:se[213]] + prefix + text[se[214]:se[215]] + prefix + text[se[216]:se[217]] + prefix + text[se[218]:se[219]] + prefix + text[se[220]:se[221]] + prefix + text[se[222]:se[223]] + prefix + text[se[224]:se[225]] + prefix + text[se[226]:se[227]] + prefix + text[se[228]:se[229]] + prefix + text[se[230]:se[231]] + prefix + text[se[232]:se[233]] + prefix + text[se[234]:se[235]] + prefix + text[se[236]:se[237]] + prefix + text[se[238]:se[239]] + prefix + text[se[240]:se[241]] + prefix + text[se[242]:se[243]] + prefix + text[se[244]:se[245]] + prefix + text[se[246]:se[247]] + prefix + text[se[248]:se[249]] + prefix + text[se[250]:se[251]] + prefix + text[se[252]:se[253]] + prefix + text[se[254]:se[255]] + prefix + text[se[256]:se[257]] + prefix + text[se[258]:se[259]] + prefix + text[se[260]:se[261]] + prefix + text[se[262]:se[263]] + prefix + text[se[264]:se[265]] + prefix + text[se[266]:se[267]] + prefix + text[se[268]:se[269]] + prefix + text[se[270]:se[271]] + prefix + text[se[272]:se[273]] + prefix + text[se[274]:se[275]] + prefix + text[se[276]:se[277]] + prefix + text[se[278]:se[279]] + prefix + text[se[280]:se[281]] + prefix + text[se[282]:se[283]] + prefix + text[se[284]:se[285]] + prefix + text[se[286]:se[287]] + prefix + text[se[288]:se[289]] + prefix + text[se[290]:se[291]] + prefix + text[se[292]:se[293]] + prefix + text[se[294]:se[295]] + prefix + text[se[296]:se[297]] + prefix + text[se[298]:se[299]] + prefix + text[se[300]:se[301]] + prefix + text[se[302]:se[303]] + prefix + text[se[304]:se[305]] + prefix + text[se[306]:se[307]] + prefix + text[se[308]:se[309]] + prefix + text[se[310]:se[311]] + prefix + text[se[312]:se[313]] + prefix + text[se[314]:se[315]] + prefix + text[se[316]:se[317]] + prefix + text[se[318]:se[319]] + prefix + text[se[320]:se[321]] + prefix + text[se[322]:se[323]] + prefix + text[se[324]:se[325]] + prefix + text[se[326]:se[327]] + prefix + text[se[328]:se[329]] + prefix + text[se[330]:se[331]] + prefix + text[se[332]:se[333]] + prefix + text[se[334]:se[335]] + prefix + text[se[336]:se[337]] + prefix + text[se[338]:se[339]] + prefix + text[se[340]:se[341]] + prefix + text[se[342]:se[343]] + prefix + text[se[344]:se[345]] + prefix + text[se[346]:se[347]] + prefix + text[se[348]:se[349]] + prefix + text[se[350]:se[351]] + prefix + text[se[352]:se[353]] + prefix + text[se[354]:se[355]] + prefix + text[se[356]:se[357]] + prefix + text[se[358]:se[359]] + prefix + text[se[360]:se[361]] + prefix + text[se[362]:se[363]] + prefix + text[se[364]:se[365]] + prefix + text[se[366]:se[367]] + prefix + text[se[368]:se[369]] + prefix + text[se[370]:se[371]] + prefix + text[se[372]:se[373]] + prefix + text[se[374]:se[375]] + prefix + text[se[376]:se[377]] + prefix + text[se[378]:se[379]] + prefix + text[se[380]:se[381]] + prefix + text[se[382]:se[383]] + prefix + text[se[384]:se[385]] + prefix + text[se[386]:se[387]] + prefix + text[se[388]:se[389]] + prefix + text[se[390]:se[391]] + prefix + text[se[392]:se[393]] + prefix + text[se[394]:se[395]] + prefix + text[se[396]:se[397]] + prefix + text[se[398]:se[399]] + prefix + text[se[400]:se[401]] + prefix + text[se[402]:se[403]] + prefix + text[se[404]:se[405]] + prefix + text[se[406]:se[407]] + prefix + text[se[408]:se[409]] + prefix + text[se[410]:se[411]] + prefix + text[se[412]:se[413]] + prefix + text[se[414]:se[415]] + prefix + text[se[416]:se[417]] + prefix + text[se[418]:se[419]] + prefix + text[se[420]:se[421]] + prefix + text[se[422]:se[423]] + prefix + text[se[424]:se[425]] + prefix + text[se[426]:se[427]] + prefix + text[se[428]:se[429]] + prefix + text[se[430]:se[431]] + prefix + text[se[432]:se[433]] + prefix + text[se[434]:se[435]] + prefix + text[se[436]:se[437]] + prefix + text[se[438]:se[439]] + prefix + text[se[440]:se[441]] + prefix + text[se[442]:se[443]] + prefix + text[se[444]:se[445]] + prefix + text[se[446]:se[447]] + prefix + text[se[448]:se[449]] + prefix + text[se[450]:se[451]] + prefix + text[se[452]:se[453]] + prefix + text[se[454]:se[455]] + prefix + text[se[456]:se[457]] + prefix + text[se[458]:se[459]] + prefix + text[se[460]:se[461]] + prefix + text[se[462]:se[463]] + prefix + text[se[464]:se[465]] + prefix + text[se[466]:se[467]] + prefix + text[se[468]:se[469]] + prefix + text[se[470]:se[471]] + prefix + text[se[472]:se[473]] + prefix + text[se[474]:se[475]] + prefix + text[se[476]:se[477]] + prefix + text[se[478]:se[479]] + prefix + text[se[480]:se[481]] + prefix + text[se[482]:se[483]] + prefix + text[se[484]:se[485]] + prefix + text[se[486]:se[487]] + prefix + text[se[488]:se[489]] + prefix + text[se[490]:se[491]] + prefix + text[se[492]:se[493]] + prefix + text[se[494]:se[495]] + prefix + text[se[496]:se[497]] + prefix + text[se[498]:se[499]] + prefix + text[se[500]:se[501]] + prefix + text[se[502]:se[503]] + prefix + text[se[504]:se[505]] + prefix + text[se[506]:se[507]] + prefix + text[se[508]:se[509]] + prefix + text[se[510]:se[511]])
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	si := 0
	for si+64 <= len(se) {
		os.Stdout.WriteString(prefix + text[se[si+0]:se[si+1]] + prefix + text[se[si+2]:se[si+3]] + prefix + text[se[si+4]:se[si+5]] + prefix + text[se[si+6]:se[si+7]] + prefix + text[se[si+8]:se[si+9]] + prefix + text[se[si+10]:se[si+11]] + prefix + text[se[si+12]:se[si+13]] + prefix + text[se[si+14]:se[si+15]] + prefix + text[se[si+16]:se[si+17]] + prefix + text[se[si+18]:se[si+19]] + prefix + text[se[si+20]:se[si+21]] + prefix + text[se[si+22]:se[si+23]] + prefix + text[se[si+24]:se[si+25]] + prefix + text[se[si+26]:se[si+27]] + prefix + text[se[si+28]:se[si+29]] + prefix + text[se[si+30]:se[si+31]] + prefix + text[se[si+32]:se[si+33]] + prefix + text[se[si+34]:se[si+35]] + prefix + text[se[si+36]:se[si+37]] + prefix + text[se[si+38]:se[si+39]] + prefix + text[se[si+40]:se[si+41]] + prefix + text[se[si+42]:se[si+43]] + prefix + text[se[si+44]:se[si+45]] + prefix + text[se[si+46]:se[si+47]] + prefix + text[se[si+48]:se[si+49]] + prefix + text[se[si+50]:se[si+51]] + prefix + text[se[si+52]:se[si+53]] + prefix + text[se[si+54]:se[si+55]] + prefix + text[se[si+56]:se[si+57]] + prefix + text[se[si+58]:se[si+59]] + prefix + text[se[si+60]:se[si+61]] + prefix + text[se[si+62]:se[si+63]])
		si = si + 64
	}
	for si+32 <= len(se) {
		os.Stdout.WriteString(prefix + text[se[si+0]:se[si+1]] + prefix + text[se[si+2]:se[si+3]] + prefix + text[se[si+4]:se[si+5]] + prefix + text[se[si+6]:se[si+7]] + prefix + text[se[si+8]:se[si+9]] + prefix + text[se[si+10]:se[si+11]] + prefix + text[se[si+12]:se[si+13]] + prefix + text[se[si+14]:se[si+15]] + prefix + text[se[si+16]:se[si+17]] + prefix + text[se[si+18]:se[si+19]] + prefix + text[se[si+20]:se[si+21]] + prefix + text[se[si+22]:se[si+23]] + prefix + text[se[si+24]:se[si+25]] + prefix + text[se[si+26]:se[si+27]] + prefix + text[se[si+28]:se[si+29]] + prefix + text[se[si+30]:se[si+31]])
		si = si + 32
	}
	for si+16 <= len(se) {
		os.Stdout.WriteString(prefix + text[se[si+0]:se[si+1]] + prefix + text[se[si+2]:se[si+3]] + prefix + text[se[si+4]:se[si+5]] + prefix + text[se[si+6]:se[si+7]] + prefix + text[se[si+8]:se[si+9]] + prefix + text[se[si+10]:se[si+11]] + prefix + text[se[si+12]:se[si+13]] + prefix + text[se[si+14]:se[si+15]])
		si = si + 16
	}
	for si+8 <= len(se) {
		os.Stdout.WriteString(prefix + text[se[si+0]:se[si+1]] + prefix + text[se[si+2]:se[si+3]] + prefix + text[se[si+4]:se[si+5]] + prefix + text[se[si+6]:se[si+7]])
		si = si + 8
	}
	for si+4 <= len(se) {
		os.Stdout.WriteString(prefix + text[se[si+0]:se[si+1]] + prefix + text[se[si+2]:se[si+3]])
		si = si + 4
	}
	for si+2 <= len(se) {
		os.Stdout.WriteString(prefix + text[se[si+0]:se[si+1]])
		si = si + 2
	}
	if needNL {
		os.Stdout.WriteString("\n")
	}
	return count
}
func scanN(text string, needle string, flagI bool) int {
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	colon := ":"
	ln := 1
	lnPos := 0
	pos := 0
	for {
		rel := strings.Index(search[pos:], needle)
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
		for lnPos < start {
			r2 := strings.Index(text[lnPos:], "\n")
			if r2 < 0 {
				lnPos = start
			} else if lnPos+r2 < start {
				ln = ln + 1
				lnPos = lnPos + r2 + 1
			} else {
				lnPos = start
			}
		}
		tail := text[start:end]
		if end < len(text) {
			tail = text[start : end+1]
		} else {
			tail = text[start:end] + "\n"
		}
			if pfull == 1 {
				parts[pn] = itoa(ln)
			} else {
				parts = append(parts, itoa(ln))
			}
			pn = pn + 1
			if pfull == 1 {
				parts[pn] = colon[0:1]
			} else {
				parts = append(parts, colon[0:1])
			}
			pn = pn + 1
			if pfull == 1 {
				parts[pn] = tail
			} else {
				parts = append(parts, tail)
			}
			pn = pn + 1
		if pn == 48 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47])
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

func scanNMulti(text string, needle string, prefix string, flagI bool) int {
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	parts := []string{}
	pn := 0
	pfull := 0
	colon := ":"
	ln := 1
	lnPos := 0
	pos := 0
	for {
		rel := strings.Index(search[pos:], needle)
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
		for lnPos < start {
			r2 := strings.Index(text[lnPos:], "\n")
			if r2 < 0 {
				lnPos = start
			} else if lnPos+r2 < start {
				ln = ln + 1
				lnPos = lnPos + r2 + 1
			} else {
				lnPos = start
			}
		}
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
				parts[pn] = itoa(ln)
			} else {
				parts = append(parts, itoa(ln))
			}
			pn = pn + 1
			if pfull == 1 {
				parts[pn] = colon[0:1]
			} else {
				parts = append(parts, colon[0:1])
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

// indexNulPacked is the fused index/NUL helper idiom
// (57358): the Go body is the exact two-traversal semantics
// (needle Index + NUL IndexByte over the scanned region);
// the gosla emitter recognises this shape and lowers calls
// to the runtime sa_string_index_rel_nul packed extern,
// which tracks NUL bytes inside the needle scan windows.
// Packed: rel+1 in the low bits (0 = absent), plus
// 4294967296 when a NUL exists in [pos, match end) on a
// hit or [pos, len(text)) on a miss.
func indexNulPacked(text string, needle string, pos int, fold bool) int {
	search := text
	if fold {
		search = strings.ToLower(text)
	}
	rel := strings.Index(search[pos:], needle)
	end := len(search)
	if rel >= 0 {
		end = pos + rel + len(needle)
	}
	packed := rel + 1
	if strings.IndexByte(search[pos:end], 0) >= 0 {
		packed = packed + 4294967296
	}
	return packed
}

// scanPlain is the single-source no -n shape (57358 fused
// NUL): det24 priced low as two full traversals (caller
// binary precheck + needle scan) and chunked interleaving
// no better under load, so the binary check rides the
// needle scan windows via indexNulPacked and the caller no
// longer precomputes binary for this shape. se pairs are
// retained until binary is resolved (a NUL anywhere plus a
// match suppresses all line output); past one 512-line
// flush batch the remaining NUL check completes immediately
// and flushing resumes -- dense shapes priced worse with
// full deferral (gap IndexByte per match + se retention,
// samewindow high 1.13x / -i 1.46x median at load 24->38),
// while sparse low (125 matches) never reaches the cap and
// keeps the single fused traversal (0.60x median). The matched-line gap
// past the needle end is the only region the fused scan
// does not cover, checked per line until resolved. Binary
// with a match returns the negated count at once; a NUL
// found only in the final miss scan still suppresses.
func scanPlain(text string, needle string, flagI bool) int {
	count := 0
	se := []int{}
	pos := 0
	bin := false
	resolved := false
	needNL := false
	for {
		packed := indexNulPacked(text, needle, pos, flagI)
		if packed >= 4294967296 {
			bin = true
			packed = packed - 4294967296
		}
		rel := packed - 1
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		if bin {
			return -count
		}
		nl := strings.Index(text[m:], "\n")
		end := len(text)
		if nl >= 0 {
			end = m + nl
		}
		start := strings.LastIndexByte(text[:m], 10) + 1
		if !resolved {
			gap := m + len(needle)
			if strings.IndexByte(text[gap:end], 0) >= 0 {
				return -count
			}
		}
		if end < len(text) {
			se = append(se, start)
			se = append(se, end+1)
		} else {
			se = append(se, start)
			se = append(se, end)
			needNL = true
		}
		if resolved {
			if len(se) == 512 {
					si := 0
					for si+128 <= len(se) {
						os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]] + text[se[si+32]:se[si+33]] + text[se[si+34]:se[si+35]] + text[se[si+36]:se[si+37]] + text[se[si+38]:se[si+39]] + text[se[si+40]:se[si+41]] + text[se[si+42]:se[si+43]] + text[se[si+44]:se[si+45]] + text[se[si+46]:se[si+47]] + text[se[si+48]:se[si+49]] + text[se[si+50]:se[si+51]] + text[se[si+52]:se[si+53]] + text[se[si+54]:se[si+55]] + text[se[si+56]:se[si+57]] + text[se[si+58]:se[si+59]] + text[se[si+60]:se[si+61]] + text[se[si+62]:se[si+63]] + text[se[si+64]:se[si+65]] + text[se[si+66]:se[si+67]] + text[se[si+68]:se[si+69]] + text[se[si+70]:se[si+71]] + text[se[si+72]:se[si+73]] + text[se[si+74]:se[si+75]] + text[se[si+76]:se[si+77]] + text[se[si+78]:se[si+79]] + text[se[si+80]:se[si+81]] + text[se[si+82]:se[si+83]] + text[se[si+84]:se[si+85]] + text[se[si+86]:se[si+87]] + text[se[si+88]:se[si+89]] + text[se[si+90]:se[si+91]] + text[se[si+92]:se[si+93]] + text[se[si+94]:se[si+95]] + text[se[si+96]:se[si+97]] + text[se[si+98]:se[si+99]] + text[se[si+100]:se[si+101]] + text[se[si+102]:se[si+103]] + text[se[si+104]:se[si+105]] + text[se[si+106]:se[si+107]] + text[se[si+108]:se[si+109]] + text[se[si+110]:se[si+111]] + text[se[si+112]:se[si+113]] + text[se[si+114]:se[si+115]] + text[se[si+116]:se[si+117]] + text[se[si+118]:se[si+119]] + text[se[si+120]:se[si+121]] + text[se[si+122]:se[si+123]] + text[se[si+124]:se[si+125]] + text[se[si+126]:se[si+127]])
						si = si + 128
					}
					for si+64 <= len(se) {
						os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]] + text[se[si+32]:se[si+33]] + text[se[si+34]:se[si+35]] + text[se[si+36]:se[si+37]] + text[se[si+38]:se[si+39]] + text[se[si+40]:se[si+41]] + text[se[si+42]:se[si+43]] + text[se[si+44]:se[si+45]] + text[se[si+46]:se[si+47]] + text[se[si+48]:se[si+49]] + text[se[si+50]:se[si+51]] + text[se[si+52]:se[si+53]] + text[se[si+54]:se[si+55]] + text[se[si+56]:se[si+57]] + text[se[si+58]:se[si+59]] + text[se[si+60]:se[si+61]] + text[se[si+62]:se[si+63]])
						si = si + 64
					}
					for si+32 <= len(se) {
						os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]])
						si = si + 32
					}
					for si+16 <= len(se) {
						os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]])
						si = si + 16
					}
					for si+8 <= len(se) {
						os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]])
						si = si + 8
					}
					for si+4 <= len(se) {
						os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]])
						si = si + 4
					}
					for si+2 <= len(se) {
						os.Stdout.WriteString(text[se[si+0]:se[si+1]])
						si = si + 2
					}
				se = se[:0]
			}
		} else if len(se) >= 1024 && nl >= 0 {
			rest := end + 1
			if strings.IndexByte(text[rest:], 0) >= 0 {
				return -count
			}
			resolved = true
				si := 0
				for si+128 <= len(se) {
					os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]] + text[se[si+32]:se[si+33]] + text[se[si+34]:se[si+35]] + text[se[si+36]:se[si+37]] + text[se[si+38]:se[si+39]] + text[se[si+40]:se[si+41]] + text[se[si+42]:se[si+43]] + text[se[si+44]:se[si+45]] + text[se[si+46]:se[si+47]] + text[se[si+48]:se[si+49]] + text[se[si+50]:se[si+51]] + text[se[si+52]:se[si+53]] + text[se[si+54]:se[si+55]] + text[se[si+56]:se[si+57]] + text[se[si+58]:se[si+59]] + text[se[si+60]:se[si+61]] + text[se[si+62]:se[si+63]] + text[se[si+64]:se[si+65]] + text[se[si+66]:se[si+67]] + text[se[si+68]:se[si+69]] + text[se[si+70]:se[si+71]] + text[se[si+72]:se[si+73]] + text[se[si+74]:se[si+75]] + text[se[si+76]:se[si+77]] + text[se[si+78]:se[si+79]] + text[se[si+80]:se[si+81]] + text[se[si+82]:se[si+83]] + text[se[si+84]:se[si+85]] + text[se[si+86]:se[si+87]] + text[se[si+88]:se[si+89]] + text[se[si+90]:se[si+91]] + text[se[si+92]:se[si+93]] + text[se[si+94]:se[si+95]] + text[se[si+96]:se[si+97]] + text[se[si+98]:se[si+99]] + text[se[si+100]:se[si+101]] + text[se[si+102]:se[si+103]] + text[se[si+104]:se[si+105]] + text[se[si+106]:se[si+107]] + text[se[si+108]:se[si+109]] + text[se[si+110]:se[si+111]] + text[se[si+112]:se[si+113]] + text[se[si+114]:se[si+115]] + text[se[si+116]:se[si+117]] + text[se[si+118]:se[si+119]] + text[se[si+120]:se[si+121]] + text[se[si+122]:se[si+123]] + text[se[si+124]:se[si+125]] + text[se[si+126]:se[si+127]])
					si = si + 128
				}
				for si+64 <= len(se) {
					os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]] + text[se[si+32]:se[si+33]] + text[se[si+34]:se[si+35]] + text[se[si+36]:se[si+37]] + text[se[si+38]:se[si+39]] + text[se[si+40]:se[si+41]] + text[se[si+42]:se[si+43]] + text[se[si+44]:se[si+45]] + text[se[si+46]:se[si+47]] + text[se[si+48]:se[si+49]] + text[se[si+50]:se[si+51]] + text[se[si+52]:se[si+53]] + text[se[si+54]:se[si+55]] + text[se[si+56]:se[si+57]] + text[se[si+58]:se[si+59]] + text[se[si+60]:se[si+61]] + text[se[si+62]:se[si+63]])
					si = si + 64
				}
				for si+32 <= len(se) {
					os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]])
					si = si + 32
				}
				for si+16 <= len(se) {
					os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]])
					si = si + 16
				}
				for si+8 <= len(se) {
					os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]])
					si = si + 8
				}
				for si+4 <= len(se) {
					os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]])
					si = si + 4
				}
				for si+2 <= len(se) {
					os.Stdout.WriteString(text[se[si+0]:se[si+1]])
					si = si + 2
				}
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	if bin && count > 0 {
		return -count
	}
	si := 0
	for si+128 <= len(se) {
		os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]] + text[se[si+32]:se[si+33]] + text[se[si+34]:se[si+35]] + text[se[si+36]:se[si+37]] + text[se[si+38]:se[si+39]] + text[se[si+40]:se[si+41]] + text[se[si+42]:se[si+43]] + text[se[si+44]:se[si+45]] + text[se[si+46]:se[si+47]] + text[se[si+48]:se[si+49]] + text[se[si+50]:se[si+51]] + text[se[si+52]:se[si+53]] + text[se[si+54]:se[si+55]] + text[se[si+56]:se[si+57]] + text[se[si+58]:se[si+59]] + text[se[si+60]:se[si+61]] + text[se[si+62]:se[si+63]] + text[se[si+64]:se[si+65]] + text[se[si+66]:se[si+67]] + text[se[si+68]:se[si+69]] + text[se[si+70]:se[si+71]] + text[se[si+72]:se[si+73]] + text[se[si+74]:se[si+75]] + text[se[si+76]:se[si+77]] + text[se[si+78]:se[si+79]] + text[se[si+80]:se[si+81]] + text[se[si+82]:se[si+83]] + text[se[si+84]:se[si+85]] + text[se[si+86]:se[si+87]] + text[se[si+88]:se[si+89]] + text[se[si+90]:se[si+91]] + text[se[si+92]:se[si+93]] + text[se[si+94]:se[si+95]] + text[se[si+96]:se[si+97]] + text[se[si+98]:se[si+99]] + text[se[si+100]:se[si+101]] + text[se[si+102]:se[si+103]] + text[se[si+104]:se[si+105]] + text[se[si+106]:se[si+107]] + text[se[si+108]:se[si+109]] + text[se[si+110]:se[si+111]] + text[se[si+112]:se[si+113]] + text[se[si+114]:se[si+115]] + text[se[si+116]:se[si+117]] + text[se[si+118]:se[si+119]] + text[se[si+120]:se[si+121]] + text[se[si+122]:se[si+123]] + text[se[si+124]:se[si+125]] + text[se[si+126]:se[si+127]])
		si = si + 128
	}
	for si+64 <= len(se) {
		os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]] + text[se[si+32]:se[si+33]] + text[se[si+34]:se[si+35]] + text[se[si+36]:se[si+37]] + text[se[si+38]:se[si+39]] + text[se[si+40]:se[si+41]] + text[se[si+42]:se[si+43]] + text[se[si+44]:se[si+45]] + text[se[si+46]:se[si+47]] + text[se[si+48]:se[si+49]] + text[se[si+50]:se[si+51]] + text[se[si+52]:se[si+53]] + text[se[si+54]:se[si+55]] + text[se[si+56]:se[si+57]] + text[se[si+58]:se[si+59]] + text[se[si+60]:se[si+61]] + text[se[si+62]:se[si+63]])
		si = si + 64
	}
	for si+32 <= len(se) {
		os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]] + text[se[si+16]:se[si+17]] + text[se[si+18]:se[si+19]] + text[se[si+20]:se[si+21]] + text[se[si+22]:se[si+23]] + text[se[si+24]:se[si+25]] + text[se[si+26]:se[si+27]] + text[se[si+28]:se[si+29]] + text[se[si+30]:se[si+31]])
		si = si + 32
	}
	for si+16 <= len(se) {
		os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]] + text[se[si+8]:se[si+9]] + text[se[si+10]:se[si+11]] + text[se[si+12]:se[si+13]] + text[se[si+14]:se[si+15]])
		si = si + 16
	}
	for si+8 <= len(se) {
		os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]] + text[se[si+4]:se[si+5]] + text[se[si+6]:se[si+7]])
		si = si + 8
	}
	for si+4 <= len(se) {
		os.Stdout.WriteString(text[se[si+0]:se[si+1]] + text[se[si+2]:se[si+3]])
		si = si + 4
	}
	for si+2 <= len(se) {
		os.Stdout.WriteString(text[se[si+0]:se[si+1]])
		si = si + 2
	}
	if needNL {
		os.Stdout.WriteString("\n")
	}
	return count
}

func scanSource(text string, needle string, nameLines string, multi bool, flagN bool, flagC bool, flagL bool, binary bool, flagI bool) int {
	if !flagC && !flagL && !multi && !flagN {
		return scanPlain(text, needle, flagI)
	}
	if !flagC && !flagL && !binary {
		if flagN && multi {
			return scanNMulti(text, needle, nameLines+":", flagI)
		}
		if flagN {
			return scanN(text, needle, flagI)
		}
		if multi {
			return scanMulti(text, needle, nameLines+":", flagI)
		}
	}
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	parts := []string{}
	// 55148 parts hybrid: pn counts live parts; once the first
	// 64 flush lands (pfull=1) the 64 Str slots are retained and
	// later lines index-store parts[pn] instead of append +
	// fresh-Vec reset (det16: -93..-113ms/100MB multi shape;
	// concat ~854ns/line remains the parts residual). Small
	// sources never reach 64 and keep plain append.
	pn := 0
	pfull := 0
	// 53794 high scan kernel: the plain shape (no -n, single
	// source) collects (start, end) int pairs instead of line
	// strings, and flushes as a slice chain over text, so the
	// emitter builds iovecs from the text buffer directly
	// (__gosla_write_slice_pairs, 54889) with no per-line str_slice
	// copy or Str append. -n/multi shapes keep parts (prefix
	// concat). A final line without newline keeps the parts
	// path (it needs the appended newline).
	se := []int{}
	prefix := nameLines + ":"
	pos := 0
	ln := 1
	lnPos := 0
	for {
		rel := strings.Index(search[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		if flagL || binary {
			break
		}
		nl := strings.Index(text[m:], "\n")
		end := len(text)
		if nl >= 0 {
			end = m + nl
		}
		if !flagC {
			start := strings.LastIndexByte(text[:m], 10) + 1
			if flagN {
				for lnPos < start {
					r2 := strings.Index(text[lnPos:], "\n")
					if r2 < 0 {
						lnPos = start
					} else if lnPos+r2 < start {
						ln = ln + 1
						lnPos = lnPos + r2 + 1
					} else {
						lnPos = start
					}
				}
				if multi {
					if pfull == 1 {
						parts[pn] = prefix+itoa(ln)+":"+text[start:end]+"\n"
					} else {
						parts = append(parts, prefix+itoa(ln)+":"+text[start:end]+"\n")
					}
					pn = pn + 1
				} else {
					if pfull == 1 {
						parts[pn] = itoa(ln)+":"+text[start:end]+"\n"
					} else {
						parts = append(parts, itoa(ln)+":"+text[start:end]+"\n")
					}
					pn = pn + 1
				}
			} else if multi {
				if pfull == 1 {
					parts[pn] = prefix+text[start:end]+"\n"
				} else {
					parts = append(parts, prefix+text[start:end]+"\n")
				}
				pn = pn + 1
			} else if end < len(text) {
				se = append(se, start)
				se = append(se, end+1)
			} else {
				if pfull == 1 {
					parts[pn] = text[start:end]+"\n"
				} else {
					parts = append(parts, text[start:end]+"\n")
				}
				pn = pn + 1
			}
		}
		// 52726 high print concat: flush every 64 parts as one
		// fused write-concat (emitter __gosla_write_concat64);
		// the plain se shape flushes 256 lines via the emitter
		// __gosla_write_slice_pairs loop helper (54889, C floor
		// wv256 beat wv64 both det windows; unrolled concat256
		// blew the fn-size guard). Remainders keep concat16 (fn-size guard).
		if len(se) == 512 {
			os.Stdout.WriteString(text[se[0]:se[1]] + text[se[2]:se[3]] + text[se[4]:se[5]] + text[se[6]:se[7]] + text[se[8]:se[9]] + text[se[10]:se[11]] + text[se[12]:se[13]] + text[se[14]:se[15]] + text[se[16]:se[17]] + text[se[18]:se[19]] + text[se[20]:se[21]] + text[se[22]:se[23]] + text[se[24]:se[25]] + text[se[26]:se[27]] + text[se[28]:se[29]] + text[se[30]:se[31]] + text[se[32]:se[33]] + text[se[34]:se[35]] + text[se[36]:se[37]] + text[se[38]:se[39]] + text[se[40]:se[41]] + text[se[42]:se[43]] + text[se[44]:se[45]] + text[se[46]:se[47]] + text[se[48]:se[49]] + text[se[50]:se[51]] + text[se[52]:se[53]] + text[se[54]:se[55]] + text[se[56]:se[57]] + text[se[58]:se[59]] + text[se[60]:se[61]] + text[se[62]:se[63]] + text[se[64]:se[65]] + text[se[66]:se[67]] + text[se[68]:se[69]] + text[se[70]:se[71]] + text[se[72]:se[73]] + text[se[74]:se[75]] + text[se[76]:se[77]] + text[se[78]:se[79]] + text[se[80]:se[81]] + text[se[82]:se[83]] + text[se[84]:se[85]] + text[se[86]:se[87]] + text[se[88]:se[89]] + text[se[90]:se[91]] + text[se[92]:se[93]] + text[se[94]:se[95]] + text[se[96]:se[97]] + text[se[98]:se[99]] + text[se[100]:se[101]] + text[se[102]:se[103]] + text[se[104]:se[105]] + text[se[106]:se[107]] + text[se[108]:se[109]] + text[se[110]:se[111]] + text[se[112]:se[113]] + text[se[114]:se[115]] + text[se[116]:se[117]] + text[se[118]:se[119]] + text[se[120]:se[121]] + text[se[122]:se[123]] + text[se[124]:se[125]] + text[se[126]:se[127]] + text[se[128]:se[129]] + text[se[130]:se[131]] + text[se[132]:se[133]] + text[se[134]:se[135]] + text[se[136]:se[137]] + text[se[138]:se[139]] + text[se[140]:se[141]] + text[se[142]:se[143]] + text[se[144]:se[145]] + text[se[146]:se[147]] + text[se[148]:se[149]] + text[se[150]:se[151]] + text[se[152]:se[153]] + text[se[154]:se[155]] + text[se[156]:se[157]] + text[se[158]:se[159]] + text[se[160]:se[161]] + text[se[162]:se[163]] + text[se[164]:se[165]] + text[se[166]:se[167]] + text[se[168]:se[169]] + text[se[170]:se[171]] + text[se[172]:se[173]] + text[se[174]:se[175]] + text[se[176]:se[177]] + text[se[178]:se[179]] + text[se[180]:se[181]] + text[se[182]:se[183]] + text[se[184]:se[185]] + text[se[186]:se[187]] + text[se[188]:se[189]] + text[se[190]:se[191]] + text[se[192]:se[193]] + text[se[194]:se[195]] + text[se[196]:se[197]] + text[se[198]:se[199]] + text[se[200]:se[201]] + text[se[202]:se[203]] + text[se[204]:se[205]] + text[se[206]:se[207]] + text[se[208]:se[209]] + text[se[210]:se[211]] + text[se[212]:se[213]] + text[se[214]:se[215]] + text[se[216]:se[217]] + text[se[218]:se[219]] + text[se[220]:se[221]] + text[se[222]:se[223]] + text[se[224]:se[225]] + text[se[226]:se[227]] + text[se[228]:se[229]] + text[se[230]:se[231]] + text[se[232]:se[233]] + text[se[234]:se[235]] + text[se[236]:se[237]] + text[se[238]:se[239]] + text[se[240]:se[241]] + text[se[242]:se[243]] + text[se[244]:se[245]] + text[se[246]:se[247]] + text[se[248]:se[249]] + text[se[250]:se[251]] + text[se[252]:se[253]] + text[se[254]:se[255]] + text[se[256]:se[257]] + text[se[258]:se[259]] + text[se[260]:se[261]] + text[se[262]:se[263]] + text[se[264]:se[265]] + text[se[266]:se[267]] + text[se[268]:se[269]] + text[se[270]:se[271]] + text[se[272]:se[273]] + text[se[274]:se[275]] + text[se[276]:se[277]] + text[se[278]:se[279]] + text[se[280]:se[281]] + text[se[282]:se[283]] + text[se[284]:se[285]] + text[se[286]:se[287]] + text[se[288]:se[289]] + text[se[290]:se[291]] + text[se[292]:se[293]] + text[se[294]:se[295]] + text[se[296]:se[297]] + text[se[298]:se[299]] + text[se[300]:se[301]] + text[se[302]:se[303]] + text[se[304]:se[305]] + text[se[306]:se[307]] + text[se[308]:se[309]] + text[se[310]:se[311]] + text[se[312]:se[313]] + text[se[314]:se[315]] + text[se[316]:se[317]] + text[se[318]:se[319]] + text[se[320]:se[321]] + text[se[322]:se[323]] + text[se[324]:se[325]] + text[se[326]:se[327]] + text[se[328]:se[329]] + text[se[330]:se[331]] + text[se[332]:se[333]] + text[se[334]:se[335]] + text[se[336]:se[337]] + text[se[338]:se[339]] + text[se[340]:se[341]] + text[se[342]:se[343]] + text[se[344]:se[345]] + text[se[346]:se[347]] + text[se[348]:se[349]] + text[se[350]:se[351]] + text[se[352]:se[353]] + text[se[354]:se[355]] + text[se[356]:se[357]] + text[se[358]:se[359]] + text[se[360]:se[361]] + text[se[362]:se[363]] + text[se[364]:se[365]] + text[se[366]:se[367]] + text[se[368]:se[369]] + text[se[370]:se[371]] + text[se[372]:se[373]] + text[se[374]:se[375]] + text[se[376]:se[377]] + text[se[378]:se[379]] + text[se[380]:se[381]] + text[se[382]:se[383]] + text[se[384]:se[385]] + text[se[386]:se[387]] + text[se[388]:se[389]] + text[se[390]:se[391]] + text[se[392]:se[393]] + text[se[394]:se[395]] + text[se[396]:se[397]] + text[se[398]:se[399]] + text[se[400]:se[401]] + text[se[402]:se[403]] + text[se[404]:se[405]] + text[se[406]:se[407]] + text[se[408]:se[409]] + text[se[410]:se[411]] + text[se[412]:se[413]] + text[se[414]:se[415]] + text[se[416]:se[417]] + text[se[418]:se[419]] + text[se[420]:se[421]] + text[se[422]:se[423]] + text[se[424]:se[425]] + text[se[426]:se[427]] + text[se[428]:se[429]] + text[se[430]:se[431]] + text[se[432]:se[433]] + text[se[434]:se[435]] + text[se[436]:se[437]] + text[se[438]:se[439]] + text[se[440]:se[441]] + text[se[442]:se[443]] + text[se[444]:se[445]] + text[se[446]:se[447]] + text[se[448]:se[449]] + text[se[450]:se[451]] + text[se[452]:se[453]] + text[se[454]:se[455]] + text[se[456]:se[457]] + text[se[458]:se[459]] + text[se[460]:se[461]] + text[se[462]:se[463]] + text[se[464]:se[465]] + text[se[466]:se[467]] + text[se[468]:se[469]] + text[se[470]:se[471]] + text[se[472]:se[473]] + text[se[474]:se[475]] + text[se[476]:se[477]] + text[se[478]:se[479]] + text[se[480]:se[481]] + text[se[482]:se[483]] + text[se[484]:se[485]] + text[se[486]:se[487]] + text[se[488]:se[489]] + text[se[490]:se[491]] + text[se[492]:se[493]] + text[se[494]:se[495]] + text[se[496]:se[497]] + text[se[498]:se[499]] + text[se[500]:se[501]] + text[se[502]:se[503]] + text[se[504]:se[505]] + text[se[506]:se[507]] + text[se[508]:se[509]] + text[se[510]:se[511]])
			se = se[:0] // 54671: retained-cap clear, append pair -11ms/100MB high vs fresh Vec
		}
		if pn == 64 {
			os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
			pn = 0 // 55148: retain slots, index-store from here
			pfull = 1
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	// Plain-shape remainder flushes before parts: the only parts
	// entry in that shape is a final unterminated line, which
	// follows every se line in the source.
	si2 := 0
	for si2+32 <= len(se) {
		os.Stdout.WriteString(text[se[si2+0]:se[si2+1]] + text[se[si2+2]:se[si2+3]] + text[se[si2+4]:se[si2+5]] + text[se[si2+6]:se[si2+7]] + text[se[si2+8]:se[si2+9]] + text[se[si2+10]:se[si2+11]] + text[se[si2+12]:se[si2+13]] + text[se[si2+14]:se[si2+15]] + text[se[si2+16]:se[si2+17]] + text[se[si2+18]:se[si2+19]] + text[se[si2+20]:se[si2+21]] + text[se[si2+22]:se[si2+23]] + text[se[si2+24]:se[si2+25]] + text[se[si2+26]:se[si2+27]] + text[se[si2+28]:se[si2+29]] + text[se[si2+30]:se[si2+31]])
		si2 = si2 + 32
	}
	for si2+1 < len(se) {
		os.Stdout.WriteString(text[se[si2]:se[si2+1]])
		si2 = si2 + 2
	}
	mi := 0
	for mi+16 <= pn {
		os.Stdout.WriteString(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
		mi = mi + 16
	}
	for mi < pn {
		os.Stdout.WriteString(parts[mi])
		mi = mi + 1
	}
	if binary && count > 0 {
		return -count
	}
	return count
}

func main() {
	args := os.Args
	flagN := false
	flagI := false
	flagC := false
	flagL := false
	flagR := false
	flagFiles := false
	endOpts := false
	// Pattern and files are tracked by argv index: conditionally
	// moving a string loop variable fails the .sla build with
	// UseAfterMove (r15 minim), so `a` is only ever read here.
	patternIdx := -1
	fileIdxs := []int{}
	i := 1
	for i < len(args) {
		a := args[i]
		if !endOpts && a == "--" {
			endOpts = true
		} else if patternIdx < 0 && !endOpts && a == "--files" {
			flagFiles = true
		} else if patternIdx < 0 && !flagFiles && !endOpts && hasPrefix(a, "-") && len(a) > 1 {
			j := 1
			for j < len(a) {
				ch := a[j]
				if ch == 110 { // n
					flagN = true
				} else if ch == 105 { // i
					flagI = true
				} else if ch == 99 { // c
					flagC = true
				} else if ch == 108 { // l
					flagL = true
				} else if ch == 70 { // F
					// fixed-string is the only mode
				} else if ch == 114 { // r
					flagR = true
				} else {
					fmt.Fprintln(os.Stderr, "sagrep: unsupported option")
					os.Exit(2)
				}
				j = j + 1
			}
		} else if patternIdx < 0 && !flagFiles {
			patternIdx = i
		} else {
			fileIdxs = append(fileIdxs, i)
		}
		i = i + 1
	}
	// os.Args[0] gives needle a Str-typed initial value; a
	// literal-declared string variable cannot be assigned a Str.
	needle := os.Args[0]
	if !flagFiles {
		if patternIdx < 0 {
			fmt.Fprintln(os.Stderr, "usage: sagrep [-rniclF] pattern [file...]")
			os.Exit(2)
		}
		needle = args[patternIdx]
		if len(needle) == 0 {
			fmt.Fprintln(os.Stderr, "sagrep: empty pattern")
			os.Exit(2)
		}
		if flagI {
			needle = strings.ToLower(needle)
		}
	}
	nulNeedle := string([]byte{0})
	// 57358: the plain shape (single source, no -n) resolves
	// binary inside its fused scan; other shapes keep the
	// caller precheck.
	needBinary := !flagC && !flagL && (flagN || flagR || len(fileIdxs) > 1)
	// Gather sources first so the scan exists once. names[k] is the
	// display name ("" for implicit stdin), texts[k] the content.
	names := []string{}
	texts := []string{}
	binaries := []bool{}
	hadError := false
	stdinDone := false
	// Directory stack for -r / --files expansion. Slice
	// expressions on []string are not supported, so the stack
	// is an index pointer into a grow-only slice.
	stack := []string{}
	stackTop := 0
	if flagFiles || flagR {
		if len(fileIdxs) == 0 {
			stack = append(stack, ".")
			stackTop = stackTop + 1
		} else {
			fi := 0
			for fi < len(fileIdxs) {
				root := args[fileIdxs[fi]]
				kind := statKind(root)
				if kind == 0 {
					errPath(root, "No such file or directory")
					hadError = true
				} else if kind == 1 {
					stack = append(stack, root)
					stackTop = stackTop + 1
				} else if readDirOK(root) {
					// Symlink-to-dir root: follow it.
					stack = append(stack, root)
					stackTop = stackTop + 1
				} else if flagFiles {
					fmt.Println(root)
				} else {
					data, ferr := os.ReadFile(root)
					if ferr != nil {
						errPath(root, "Permission denied")
						hadError = true
					} else {
						names = append(names, root)
						txt := string(data)
						bin := false
						if needBinary {
							bin = strings.Index(txt, nulNeedle) >= 0
						}
						texts = append(texts, txt)
						binaries = append(binaries, bin)
					}
				}
				fi = fi + 1
			}
		}
		// --files lines batched like -c/-l (per-file Println
		// was ~10us/line, 52243).
		fparts := []string{}
		// Expand directories depth-first. Entries arrive sorted.
		for stackTop > 0 {
			stackTop = stackTop - 1
			dir := stack[stackTop]
			entries, err := os.ReadDir(dir)
			if err != nil {
				errPath(dir, "Permission denied")
				hadError = true
			} else {
				// Hoist the path prefix: one concat per
				// entry instead of nested concat (49743
				// profiling: nested str_concat ~172us/op,
				// single ~44us/op on locals). Strip one
				// trailing slash from roots like
				// "link-root/". Root "." yields "./name".
				prefix := dir + "/"
				if len(dir) > 1 {
					if dir[len(dir)-1] == 47 {
						prefix = dir[:len(dir)-1] + "/"
					}
				}
				if dir == "/" {
					prefix = "/"
				}
				subdirs := []string{}
				ei := 0
				for ei < len(entries) {
					if entries[ei].IsDir() {
						subdirs = append(subdirs, prefix+entries[ei].Name())
					} else if flagFiles {
						// List regular files only, by DirEntry
						// kind: symlinks (incl. dir/broken),
						// fifos and other non-regular entries
						// are skipped, unreadable regular
						// files list (rg --files parity).
						// The old readDirOK+ReadFile test read
						// every file in full (52243: 71% of
						// the --files cell).
						if entries[ei].Type().IsRegular() {
							// One flattened 3-chain concat
							// (56246): path+"\n" paid a
							// second str_concat per entry
							// (~712ns, det21).
							fparts = append(fparts, prefix+entries[ei].Name()+"\n")
						}
					} else {
						path := prefix + entries[ei].Name()
						data, ferr := os.ReadFile(path)
						if ferr == nil {
							names = append(names, path)
							txt := string(data)
							bin := false
							if needBinary {
								bin = strings.Index(txt, nulNeedle) >= 0
							}
							texts = append(texts, txt)
							binaries = append(binaries, bin)
						}
						// ReadFile failure in recursion:
						// broken/dir symlink or unreadable
						// file; grep -r skips symlinks
						// silently, so skip silently.
					}
					ei = ei + 1
				}
				// Push subdirs reversed so they pop in sorted order.
				si2 := len(subdirs)
				for si2 > 0 {
					si2 = si2 - 1
					if stackTop < len(stack) {
						stack[stackTop] = subdirs[si2]
					} else {
						stack = append(stack, subdirs[si2])
					}
					stackTop = stackTop + 1
				}
			}
		}
		if flagFiles {
			fi2 := 0
			for fi2+16 <= len(fparts) {
				os.Stdout.WriteString(fparts[fi2] + fparts[fi2+1] + fparts[fi2+2] + fparts[fi2+3] + fparts[fi2+4] + fparts[fi2+5] + fparts[fi2+6] + fparts[fi2+7] + fparts[fi2+8] + fparts[fi2+9] + fparts[fi2+10] + fparts[fi2+11] + fparts[fi2+12] + fparts[fi2+13] + fparts[fi2+14] + fparts[fi2+15])
				fi2 = fi2 + 16
			}
			for fi2 < len(fparts) {
				os.Stdout.WriteString(fparts[fi2])
				fi2 = fi2 + 1
			}
			if hadError {
				os.Exit(2)
			}
			os.Exit(0)
		}
	} else if len(fileIdxs) == 0 {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			os.Exit(2)
		}
		names = append(names, "")
		txt := string(data)
		bin := false
		if needBinary {
			bin = strings.Index(txt, nulNeedle) >= 0
		}
		texts = append(texts, txt)
		binaries = append(binaries, bin)
	} else {
		fi := 0
		for fi < len(fileIdxs) {
			name := args[fileIdxs[fi]]
			if name == "-" {
				if stdinDone {
					names = append(names, "(standard input)")
					texts = append(texts, "")
					binaries = append(binaries, false)
				} else {
					data, err := io.ReadAll(os.Stdin)
					if err != nil {
						os.Exit(2)
					}
					stdinDone = true
					names = append(names, "(standard input)")
					txt := string(data)
					bin := false
					if needBinary {
						bin = strings.Index(txt, nulNeedle) >= 0
					}
					texts = append(texts, txt)
					binaries = append(binaries, bin)
				}
			} else {
				kind := statKind(name)
				if kind == 0 {
					errPath(name, "No such file or directory")
					hadError = true
				} else if kind == 1 {
					errPath(name, "Is a directory")
					hadError = true
				} else {
					data, ferr := os.ReadFile(name)
					if ferr != nil {
						if readDirOK(name) {
							errPath(name, "Is a directory")
						} else {
							errPath(name, "Permission denied")
						}
						hadError = true
					} else {
						names = append(names, name)
						txt := string(data)
						bin := false
						if needBinary {
							bin = strings.Index(txt, nulNeedle) >= 0
						}
						texts = append(texts, txt)
						binaries = append(binaries, bin)
					}
				}
			}
			fi = fi + 1
		}
	}
	multi := flagR || len(fileIdxs) > 1
	anyMatch := false
	// -c/-l lines are batched like scanSource parts: per-file
	// fmt.Printf/Println dominated 5000-small -c (52143).
	cparts := []string{}
	si := 0
	for si < len(names) {
		r := scanSource(texts[si], needle, names[si], multi, flagN, flagC, flagL, binaries[si], flagI)
		count := r
		if r < 0 {
			count = -r
			if len(names[si]) == 0 {
				fmt.Fprintln(os.Stderr, "Binary file (standard input) matches")
			} else {
				fmt.Fprintf(os.Stderr, "Binary file %s matches\n", names[si])
			}
		}
		if count > 0 {
			anyMatch = true
		}
		if flagC {
			if multi {
				cparts = append(cparts, names[si]+":"+itoa(count)+"\n")
			} else {
				cparts = append(cparts, itoa(count)+"\n")
			}
		}
		if flagL && count > 0 {
			if len(names[si]) == 0 {
				cparts = append(cparts, "(standard input)\n")
			} else {
				cparts = append(cparts, names[si]+"\n")
			}
		}
		si = si + 1
	}
	ci := 0
	for ci+16 <= len(cparts) {
		os.Stdout.WriteString(cparts[ci] + cparts[ci+1] + cparts[ci+2] + cparts[ci+3] + cparts[ci+4] + cparts[ci+5] + cparts[ci+6] + cparts[ci+7] + cparts[ci+8] + cparts[ci+9] + cparts[ci+10] + cparts[ci+11] + cparts[ci+12] + cparts[ci+13] + cparts[ci+14] + cparts[ci+15])
		ci = ci + 16
	}
	for ci < len(cparts) {
		os.Stdout.WriteString(cparts[ci])
		ci = ci + 1
	}
	if hadError {
		os.Exit(2)
	}
	if anyMatch {
		os.Exit(0)
	}
	os.Exit(1)
}
