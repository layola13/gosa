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
	"strconv"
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
	// 57880 num-pairs print: se [ln, start, end] triples +
	// strconv.Itoa chains fuse into the runtime num-pairs
	// gather-write (itoa into stack buffers), replacing the
	// fresh []byte itoa alloc + parts slots per match.
	se := []int{}
	ln := 1
	lnPos := 0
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
		se = append(se, ln)
		se = append(se, start)
		if end < len(text) {
			se = append(se, end+1)
		} else {
			se = append(se, end)
			needNL = true
		}
		if len(se) == 768 {
			os.Stdout.WriteString(strconv.Itoa(se[0]) + ":" + text[se[1]:se[2]] + strconv.Itoa(se[3]) + ":" + text[se[4]:se[5]] + strconv.Itoa(se[6]) + ":" + text[se[7]:se[8]] + strconv.Itoa(se[9]) + ":" + text[se[10]:se[11]] + strconv.Itoa(se[12]) + ":" + text[se[13]:se[14]] + strconv.Itoa(se[15]) + ":" + text[se[16]:se[17]] + strconv.Itoa(se[18]) + ":" + text[se[19]:se[20]] + strconv.Itoa(se[21]) + ":" + text[se[22]:se[23]] + strconv.Itoa(se[24]) + ":" + text[se[25]:se[26]] + strconv.Itoa(se[27]) + ":" + text[se[28]:se[29]] + strconv.Itoa(se[30]) + ":" + text[se[31]:se[32]] + strconv.Itoa(se[33]) + ":" + text[se[34]:se[35]] + strconv.Itoa(se[36]) + ":" + text[se[37]:se[38]] + strconv.Itoa(se[39]) + ":" + text[se[40]:se[41]] + strconv.Itoa(se[42]) + ":" + text[se[43]:se[44]] + strconv.Itoa(se[45]) + ":" + text[se[46]:se[47]] + strconv.Itoa(se[48]) + ":" + text[se[49]:se[50]] + strconv.Itoa(se[51]) + ":" + text[se[52]:se[53]] + strconv.Itoa(se[54]) + ":" + text[se[55]:se[56]] + strconv.Itoa(se[57]) + ":" + text[se[58]:se[59]] + strconv.Itoa(se[60]) + ":" + text[se[61]:se[62]] + strconv.Itoa(se[63]) + ":" + text[se[64]:se[65]] + strconv.Itoa(se[66]) + ":" + text[se[67]:se[68]] + strconv.Itoa(se[69]) + ":" + text[se[70]:se[71]] + strconv.Itoa(se[72]) + ":" + text[se[73]:se[74]] + strconv.Itoa(se[75]) + ":" + text[se[76]:se[77]] + strconv.Itoa(se[78]) + ":" + text[se[79]:se[80]] + strconv.Itoa(se[81]) + ":" + text[se[82]:se[83]] + strconv.Itoa(se[84]) + ":" + text[se[85]:se[86]] + strconv.Itoa(se[87]) + ":" + text[se[88]:se[89]] + strconv.Itoa(se[90]) + ":" + text[se[91]:se[92]] + strconv.Itoa(se[93]) + ":" + text[se[94]:se[95]] + strconv.Itoa(se[96]) + ":" + text[se[97]:se[98]] + strconv.Itoa(se[99]) + ":" + text[se[100]:se[101]] + strconv.Itoa(se[102]) + ":" + text[se[103]:se[104]] + strconv.Itoa(se[105]) + ":" + text[se[106]:se[107]] + strconv.Itoa(se[108]) + ":" + text[se[109]:se[110]] + strconv.Itoa(se[111]) + ":" + text[se[112]:se[113]] + strconv.Itoa(se[114]) + ":" + text[se[115]:se[116]] + strconv.Itoa(se[117]) + ":" + text[se[118]:se[119]] + strconv.Itoa(se[120]) + ":" + text[se[121]:se[122]] + strconv.Itoa(se[123]) + ":" + text[se[124]:se[125]] + strconv.Itoa(se[126]) + ":" + text[se[127]:se[128]] + strconv.Itoa(se[129]) + ":" + text[se[130]:se[131]] + strconv.Itoa(se[132]) + ":" + text[se[133]:se[134]] + strconv.Itoa(se[135]) + ":" + text[se[136]:se[137]] + strconv.Itoa(se[138]) + ":" + text[se[139]:se[140]] + strconv.Itoa(se[141]) + ":" + text[se[142]:se[143]] + strconv.Itoa(se[144]) + ":" + text[se[145]:se[146]] + strconv.Itoa(se[147]) + ":" + text[se[148]:se[149]] + strconv.Itoa(se[150]) + ":" + text[se[151]:se[152]] + strconv.Itoa(se[153]) + ":" + text[se[154]:se[155]] + strconv.Itoa(se[156]) + ":" + text[se[157]:se[158]] + strconv.Itoa(se[159]) + ":" + text[se[160]:se[161]] + strconv.Itoa(se[162]) + ":" + text[se[163]:se[164]] + strconv.Itoa(se[165]) + ":" + text[se[166]:se[167]] + strconv.Itoa(se[168]) + ":" + text[se[169]:se[170]] + strconv.Itoa(se[171]) + ":" + text[se[172]:se[173]] + strconv.Itoa(se[174]) + ":" + text[se[175]:se[176]] + strconv.Itoa(se[177]) + ":" + text[se[178]:se[179]] + strconv.Itoa(se[180]) + ":" + text[se[181]:se[182]] + strconv.Itoa(se[183]) + ":" + text[se[184]:se[185]] + strconv.Itoa(se[186]) + ":" + text[se[187]:se[188]] + strconv.Itoa(se[189]) + ":" + text[se[190]:se[191]] + strconv.Itoa(se[192]) + ":" + text[se[193]:se[194]] + strconv.Itoa(se[195]) + ":" + text[se[196]:se[197]] + strconv.Itoa(se[198]) + ":" + text[se[199]:se[200]] + strconv.Itoa(se[201]) + ":" + text[se[202]:se[203]] + strconv.Itoa(se[204]) + ":" + text[se[205]:se[206]] + strconv.Itoa(se[207]) + ":" + text[se[208]:se[209]] + strconv.Itoa(se[210]) + ":" + text[se[211]:se[212]] + strconv.Itoa(se[213]) + ":" + text[se[214]:se[215]] + strconv.Itoa(se[216]) + ":" + text[se[217]:se[218]] + strconv.Itoa(se[219]) + ":" + text[se[220]:se[221]] + strconv.Itoa(se[222]) + ":" + text[se[223]:se[224]] + strconv.Itoa(se[225]) + ":" + text[se[226]:se[227]] + strconv.Itoa(se[228]) + ":" + text[se[229]:se[230]] + strconv.Itoa(se[231]) + ":" + text[se[232]:se[233]] + strconv.Itoa(se[234]) + ":" + text[se[235]:se[236]] + strconv.Itoa(se[237]) + ":" + text[se[238]:se[239]] + strconv.Itoa(se[240]) + ":" + text[se[241]:se[242]] + strconv.Itoa(se[243]) + ":" + text[se[244]:se[245]] + strconv.Itoa(se[246]) + ":" + text[se[247]:se[248]] + strconv.Itoa(se[249]) + ":" + text[se[250]:se[251]] + strconv.Itoa(se[252]) + ":" + text[se[253]:se[254]] + strconv.Itoa(se[255]) + ":" + text[se[256]:se[257]] + strconv.Itoa(se[258]) + ":" + text[se[259]:se[260]] + strconv.Itoa(se[261]) + ":" + text[se[262]:se[263]] + strconv.Itoa(se[264]) + ":" + text[se[265]:se[266]] + strconv.Itoa(se[267]) + ":" + text[se[268]:se[269]] + strconv.Itoa(se[270]) + ":" + text[se[271]:se[272]] + strconv.Itoa(se[273]) + ":" + text[se[274]:se[275]] + strconv.Itoa(se[276]) + ":" + text[se[277]:se[278]] + strconv.Itoa(se[279]) + ":" + text[se[280]:se[281]] + strconv.Itoa(se[282]) + ":" + text[se[283]:se[284]] + strconv.Itoa(se[285]) + ":" + text[se[286]:se[287]] + strconv.Itoa(se[288]) + ":" + text[se[289]:se[290]] + strconv.Itoa(se[291]) + ":" + text[se[292]:se[293]] + strconv.Itoa(se[294]) + ":" + text[se[295]:se[296]] + strconv.Itoa(se[297]) + ":" + text[se[298]:se[299]] + strconv.Itoa(se[300]) + ":" + text[se[301]:se[302]] + strconv.Itoa(se[303]) + ":" + text[se[304]:se[305]] + strconv.Itoa(se[306]) + ":" + text[se[307]:se[308]] + strconv.Itoa(se[309]) + ":" + text[se[310]:se[311]] + strconv.Itoa(se[312]) + ":" + text[se[313]:se[314]] + strconv.Itoa(se[315]) + ":" + text[se[316]:se[317]] + strconv.Itoa(se[318]) + ":" + text[se[319]:se[320]] + strconv.Itoa(se[321]) + ":" + text[se[322]:se[323]] + strconv.Itoa(se[324]) + ":" + text[se[325]:se[326]] + strconv.Itoa(se[327]) + ":" + text[se[328]:se[329]] + strconv.Itoa(se[330]) + ":" + text[se[331]:se[332]] + strconv.Itoa(se[333]) + ":" + text[se[334]:se[335]] + strconv.Itoa(se[336]) + ":" + text[se[337]:se[338]] + strconv.Itoa(se[339]) + ":" + text[se[340]:se[341]] + strconv.Itoa(se[342]) + ":" + text[se[343]:se[344]] + strconv.Itoa(se[345]) + ":" + text[se[346]:se[347]] + strconv.Itoa(se[348]) + ":" + text[se[349]:se[350]] + strconv.Itoa(se[351]) + ":" + text[se[352]:se[353]] + strconv.Itoa(se[354]) + ":" + text[se[355]:se[356]] + strconv.Itoa(se[357]) + ":" + text[se[358]:se[359]] + strconv.Itoa(se[360]) + ":" + text[se[361]:se[362]] + strconv.Itoa(se[363]) + ":" + text[se[364]:se[365]] + strconv.Itoa(se[366]) + ":" + text[se[367]:se[368]] + strconv.Itoa(se[369]) + ":" + text[se[370]:se[371]] + strconv.Itoa(se[372]) + ":" + text[se[373]:se[374]] + strconv.Itoa(se[375]) + ":" + text[se[376]:se[377]] + strconv.Itoa(se[378]) + ":" + text[se[379]:se[380]] + strconv.Itoa(se[381]) + ":" + text[se[382]:se[383]] + strconv.Itoa(se[384]) + ":" + text[se[385]:se[386]] + strconv.Itoa(se[387]) + ":" + text[se[388]:se[389]] + strconv.Itoa(se[390]) + ":" + text[se[391]:se[392]] + strconv.Itoa(se[393]) + ":" + text[se[394]:se[395]] + strconv.Itoa(se[396]) + ":" + text[se[397]:se[398]] + strconv.Itoa(se[399]) + ":" + text[se[400]:se[401]] + strconv.Itoa(se[402]) + ":" + text[se[403]:se[404]] + strconv.Itoa(se[405]) + ":" + text[se[406]:se[407]] + strconv.Itoa(se[408]) + ":" + text[se[409]:se[410]] + strconv.Itoa(se[411]) + ":" + text[se[412]:se[413]] + strconv.Itoa(se[414]) + ":" + text[se[415]:se[416]] + strconv.Itoa(se[417]) + ":" + text[se[418]:se[419]] + strconv.Itoa(se[420]) + ":" + text[se[421]:se[422]] + strconv.Itoa(se[423]) + ":" + text[se[424]:se[425]] + strconv.Itoa(se[426]) + ":" + text[se[427]:se[428]] + strconv.Itoa(se[429]) + ":" + text[se[430]:se[431]] + strconv.Itoa(se[432]) + ":" + text[se[433]:se[434]] + strconv.Itoa(se[435]) + ":" + text[se[436]:se[437]] + strconv.Itoa(se[438]) + ":" + text[se[439]:se[440]] + strconv.Itoa(se[441]) + ":" + text[se[442]:se[443]] + strconv.Itoa(se[444]) + ":" + text[se[445]:se[446]] + strconv.Itoa(se[447]) + ":" + text[se[448]:se[449]] + strconv.Itoa(se[450]) + ":" + text[se[451]:se[452]] + strconv.Itoa(se[453]) + ":" + text[se[454]:se[455]] + strconv.Itoa(se[456]) + ":" + text[se[457]:se[458]] + strconv.Itoa(se[459]) + ":" + text[se[460]:se[461]] + strconv.Itoa(se[462]) + ":" + text[se[463]:se[464]] + strconv.Itoa(se[465]) + ":" + text[se[466]:se[467]] + strconv.Itoa(se[468]) + ":" + text[se[469]:se[470]] + strconv.Itoa(se[471]) + ":" + text[se[472]:se[473]] + strconv.Itoa(se[474]) + ":" + text[se[475]:se[476]] + strconv.Itoa(se[477]) + ":" + text[se[478]:se[479]] + strconv.Itoa(se[480]) + ":" + text[se[481]:se[482]] + strconv.Itoa(se[483]) + ":" + text[se[484]:se[485]] + strconv.Itoa(se[486]) + ":" + text[se[487]:se[488]] + strconv.Itoa(se[489]) + ":" + text[se[490]:se[491]] + strconv.Itoa(se[492]) + ":" + text[se[493]:se[494]] + strconv.Itoa(se[495]) + ":" + text[se[496]:se[497]] + strconv.Itoa(se[498]) + ":" + text[se[499]:se[500]] + strconv.Itoa(se[501]) + ":" + text[se[502]:se[503]] + strconv.Itoa(se[504]) + ":" + text[se[505]:se[506]] + strconv.Itoa(se[507]) + ":" + text[se[508]:se[509]] + strconv.Itoa(se[510]) + ":" + text[se[511]:se[512]] + strconv.Itoa(se[513]) + ":" + text[se[514]:se[515]] + strconv.Itoa(se[516]) + ":" + text[se[517]:se[518]] + strconv.Itoa(se[519]) + ":" + text[se[520]:se[521]] + strconv.Itoa(se[522]) + ":" + text[se[523]:se[524]] + strconv.Itoa(se[525]) + ":" + text[se[526]:se[527]] + strconv.Itoa(se[528]) + ":" + text[se[529]:se[530]] + strconv.Itoa(se[531]) + ":" + text[se[532]:se[533]] + strconv.Itoa(se[534]) + ":" + text[se[535]:se[536]] + strconv.Itoa(se[537]) + ":" + text[se[538]:se[539]] + strconv.Itoa(se[540]) + ":" + text[se[541]:se[542]] + strconv.Itoa(se[543]) + ":" + text[se[544]:se[545]] + strconv.Itoa(se[546]) + ":" + text[se[547]:se[548]] + strconv.Itoa(se[549]) + ":" + text[se[550]:se[551]] + strconv.Itoa(se[552]) + ":" + text[se[553]:se[554]] + strconv.Itoa(se[555]) + ":" + text[se[556]:se[557]] + strconv.Itoa(se[558]) + ":" + text[se[559]:se[560]] + strconv.Itoa(se[561]) + ":" + text[se[562]:se[563]] + strconv.Itoa(se[564]) + ":" + text[se[565]:se[566]] + strconv.Itoa(se[567]) + ":" + text[se[568]:se[569]] + strconv.Itoa(se[570]) + ":" + text[se[571]:se[572]] + strconv.Itoa(se[573]) + ":" + text[se[574]:se[575]] + strconv.Itoa(se[576]) + ":" + text[se[577]:se[578]] + strconv.Itoa(se[579]) + ":" + text[se[580]:se[581]] + strconv.Itoa(se[582]) + ":" + text[se[583]:se[584]] + strconv.Itoa(se[585]) + ":" + text[se[586]:se[587]] + strconv.Itoa(se[588]) + ":" + text[se[589]:se[590]] + strconv.Itoa(se[591]) + ":" + text[se[592]:se[593]] + strconv.Itoa(se[594]) + ":" + text[se[595]:se[596]] + strconv.Itoa(se[597]) + ":" + text[se[598]:se[599]] + strconv.Itoa(se[600]) + ":" + text[se[601]:se[602]] + strconv.Itoa(se[603]) + ":" + text[se[604]:se[605]] + strconv.Itoa(se[606]) + ":" + text[se[607]:se[608]] + strconv.Itoa(se[609]) + ":" + text[se[610]:se[611]] + strconv.Itoa(se[612]) + ":" + text[se[613]:se[614]] + strconv.Itoa(se[615]) + ":" + text[se[616]:se[617]] + strconv.Itoa(se[618]) + ":" + text[se[619]:se[620]] + strconv.Itoa(se[621]) + ":" + text[se[622]:se[623]] + strconv.Itoa(se[624]) + ":" + text[se[625]:se[626]] + strconv.Itoa(se[627]) + ":" + text[se[628]:se[629]] + strconv.Itoa(se[630]) + ":" + text[se[631]:se[632]] + strconv.Itoa(se[633]) + ":" + text[se[634]:se[635]] + strconv.Itoa(se[636]) + ":" + text[se[637]:se[638]] + strconv.Itoa(se[639]) + ":" + text[se[640]:se[641]] + strconv.Itoa(se[642]) + ":" + text[se[643]:se[644]] + strconv.Itoa(se[645]) + ":" + text[se[646]:se[647]] + strconv.Itoa(se[648]) + ":" + text[se[649]:se[650]] + strconv.Itoa(se[651]) + ":" + text[se[652]:se[653]] + strconv.Itoa(se[654]) + ":" + text[se[655]:se[656]] + strconv.Itoa(se[657]) + ":" + text[se[658]:se[659]] + strconv.Itoa(se[660]) + ":" + text[se[661]:se[662]] + strconv.Itoa(se[663]) + ":" + text[se[664]:se[665]] + strconv.Itoa(se[666]) + ":" + text[se[667]:se[668]] + strconv.Itoa(se[669]) + ":" + text[se[670]:se[671]] + strconv.Itoa(se[672]) + ":" + text[se[673]:se[674]] + strconv.Itoa(se[675]) + ":" + text[se[676]:se[677]] + strconv.Itoa(se[678]) + ":" + text[se[679]:se[680]] + strconv.Itoa(se[681]) + ":" + text[se[682]:se[683]] + strconv.Itoa(se[684]) + ":" + text[se[685]:se[686]] + strconv.Itoa(se[687]) + ":" + text[se[688]:se[689]] + strconv.Itoa(se[690]) + ":" + text[se[691]:se[692]] + strconv.Itoa(se[693]) + ":" + text[se[694]:se[695]] + strconv.Itoa(se[696]) + ":" + text[se[697]:se[698]] + strconv.Itoa(se[699]) + ":" + text[se[700]:se[701]] + strconv.Itoa(se[702]) + ":" + text[se[703]:se[704]] + strconv.Itoa(se[705]) + ":" + text[se[706]:se[707]] + strconv.Itoa(se[708]) + ":" + text[se[709]:se[710]] + strconv.Itoa(se[711]) + ":" + text[se[712]:se[713]] + strconv.Itoa(se[714]) + ":" + text[se[715]:se[716]] + strconv.Itoa(se[717]) + ":" + text[se[718]:se[719]] + strconv.Itoa(se[720]) + ":" + text[se[721]:se[722]] + strconv.Itoa(se[723]) + ":" + text[se[724]:se[725]] + strconv.Itoa(se[726]) + ":" + text[se[727]:se[728]] + strconv.Itoa(se[729]) + ":" + text[se[730]:se[731]] + strconv.Itoa(se[732]) + ":" + text[se[733]:se[734]] + strconv.Itoa(se[735]) + ":" + text[se[736]:se[737]] + strconv.Itoa(se[738]) + ":" + text[se[739]:se[740]] + strconv.Itoa(se[741]) + ":" + text[se[742]:se[743]] + strconv.Itoa(se[744]) + ":" + text[se[745]:se[746]] + strconv.Itoa(se[747]) + ":" + text[se[748]:se[749]] + strconv.Itoa(se[750]) + ":" + text[se[751]:se[752]] + strconv.Itoa(se[753]) + ":" + text[se[754]:se[755]] + strconv.Itoa(se[756]) + ":" + text[se[757]:se[758]] + strconv.Itoa(se[759]) + ":" + text[se[760]:se[761]] + strconv.Itoa(se[762]) + ":" + text[se[763]:se[764]] + strconv.Itoa(se[765]) + ":" + text[se[766]:se[767]])
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	si := 0
	for si+384 <= len(se) {
		os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]] + strconv.Itoa(se[si+24]) + ":" + text[se[si+25]:se[si+26]] + strconv.Itoa(se[si+27]) + ":" + text[se[si+28]:se[si+29]] + strconv.Itoa(se[si+30]) + ":" + text[se[si+31]:se[si+32]] + strconv.Itoa(se[si+33]) + ":" + text[se[si+34]:se[si+35]] + strconv.Itoa(se[si+36]) + ":" + text[se[si+37]:se[si+38]] + strconv.Itoa(se[si+39]) + ":" + text[se[si+40]:se[si+41]] + strconv.Itoa(se[si+42]) + ":" + text[se[si+43]:se[si+44]] + strconv.Itoa(se[si+45]) + ":" + text[se[si+46]:se[si+47]] + strconv.Itoa(se[si+48]) + ":" + text[se[si+49]:se[si+50]] + strconv.Itoa(se[si+51]) + ":" + text[se[si+52]:se[si+53]] + strconv.Itoa(se[si+54]) + ":" + text[se[si+55]:se[si+56]] + strconv.Itoa(se[si+57]) + ":" + text[se[si+58]:se[si+59]] + strconv.Itoa(se[si+60]) + ":" + text[se[si+61]:se[si+62]] + strconv.Itoa(se[si+63]) + ":" + text[se[si+64]:se[si+65]] + strconv.Itoa(se[si+66]) + ":" + text[se[si+67]:se[si+68]] + strconv.Itoa(se[si+69]) + ":" + text[se[si+70]:se[si+71]] + strconv.Itoa(se[si+72]) + ":" + text[se[si+73]:se[si+74]] + strconv.Itoa(se[si+75]) + ":" + text[se[si+76]:se[si+77]] + strconv.Itoa(se[si+78]) + ":" + text[se[si+79]:se[si+80]] + strconv.Itoa(se[si+81]) + ":" + text[se[si+82]:se[si+83]] + strconv.Itoa(se[si+84]) + ":" + text[se[si+85]:se[si+86]] + strconv.Itoa(se[si+87]) + ":" + text[se[si+88]:se[si+89]] + strconv.Itoa(se[si+90]) + ":" + text[se[si+91]:se[si+92]] + strconv.Itoa(se[si+93]) + ":" + text[se[si+94]:se[si+95]] + strconv.Itoa(se[si+96]) + ":" + text[se[si+97]:se[si+98]] + strconv.Itoa(se[si+99]) + ":" + text[se[si+100]:se[si+101]] + strconv.Itoa(se[si+102]) + ":" + text[se[si+103]:se[si+104]] + strconv.Itoa(se[si+105]) + ":" + text[se[si+106]:se[si+107]] + strconv.Itoa(se[si+108]) + ":" + text[se[si+109]:se[si+110]] + strconv.Itoa(se[si+111]) + ":" + text[se[si+112]:se[si+113]] + strconv.Itoa(se[si+114]) + ":" + text[se[si+115]:se[si+116]] + strconv.Itoa(se[si+117]) + ":" + text[se[si+118]:se[si+119]] + strconv.Itoa(se[si+120]) + ":" + text[se[si+121]:se[si+122]] + strconv.Itoa(se[si+123]) + ":" + text[se[si+124]:se[si+125]] + strconv.Itoa(se[si+126]) + ":" + text[se[si+127]:se[si+128]] + strconv.Itoa(se[si+129]) + ":" + text[se[si+130]:se[si+131]] + strconv.Itoa(se[si+132]) + ":" + text[se[si+133]:se[si+134]] + strconv.Itoa(se[si+135]) + ":" + text[se[si+136]:se[si+137]] + strconv.Itoa(se[si+138]) + ":" + text[se[si+139]:se[si+140]] + strconv.Itoa(se[si+141]) + ":" + text[se[si+142]:se[si+143]] + strconv.Itoa(se[si+144]) + ":" + text[se[si+145]:se[si+146]] + strconv.Itoa(se[si+147]) + ":" + text[se[si+148]:se[si+149]] + strconv.Itoa(se[si+150]) + ":" + text[se[si+151]:se[si+152]] + strconv.Itoa(se[si+153]) + ":" + text[se[si+154]:se[si+155]] + strconv.Itoa(se[si+156]) + ":" + text[se[si+157]:se[si+158]] + strconv.Itoa(se[si+159]) + ":" + text[se[si+160]:se[si+161]] + strconv.Itoa(se[si+162]) + ":" + text[se[si+163]:se[si+164]] + strconv.Itoa(se[si+165]) + ":" + text[se[si+166]:se[si+167]] + strconv.Itoa(se[si+168]) + ":" + text[se[si+169]:se[si+170]] + strconv.Itoa(se[si+171]) + ":" + text[se[si+172]:se[si+173]] + strconv.Itoa(se[si+174]) + ":" + text[se[si+175]:se[si+176]] + strconv.Itoa(se[si+177]) + ":" + text[se[si+178]:se[si+179]] + strconv.Itoa(se[si+180]) + ":" + text[se[si+181]:se[si+182]] + strconv.Itoa(se[si+183]) + ":" + text[se[si+184]:se[si+185]] + strconv.Itoa(se[si+186]) + ":" + text[se[si+187]:se[si+188]] + strconv.Itoa(se[si+189]) + ":" + text[se[si+190]:se[si+191]] + strconv.Itoa(se[si+192]) + ":" + text[se[si+193]:se[si+194]] + strconv.Itoa(se[si+195]) + ":" + text[se[si+196]:se[si+197]] + strconv.Itoa(se[si+198]) + ":" + text[se[si+199]:se[si+200]] + strconv.Itoa(se[si+201]) + ":" + text[se[si+202]:se[si+203]] + strconv.Itoa(se[si+204]) + ":" + text[se[si+205]:se[si+206]] + strconv.Itoa(se[si+207]) + ":" + text[se[si+208]:se[si+209]] + strconv.Itoa(se[si+210]) + ":" + text[se[si+211]:se[si+212]] + strconv.Itoa(se[si+213]) + ":" + text[se[si+214]:se[si+215]] + strconv.Itoa(se[si+216]) + ":" + text[se[si+217]:se[si+218]] + strconv.Itoa(se[si+219]) + ":" + text[se[si+220]:se[si+221]] + strconv.Itoa(se[si+222]) + ":" + text[se[si+223]:se[si+224]] + strconv.Itoa(se[si+225]) + ":" + text[se[si+226]:se[si+227]] + strconv.Itoa(se[si+228]) + ":" + text[se[si+229]:se[si+230]] + strconv.Itoa(se[si+231]) + ":" + text[se[si+232]:se[si+233]] + strconv.Itoa(se[si+234]) + ":" + text[se[si+235]:se[si+236]] + strconv.Itoa(se[si+237]) + ":" + text[se[si+238]:se[si+239]] + strconv.Itoa(se[si+240]) + ":" + text[se[si+241]:se[si+242]] + strconv.Itoa(se[si+243]) + ":" + text[se[si+244]:se[si+245]] + strconv.Itoa(se[si+246]) + ":" + text[se[si+247]:se[si+248]] + strconv.Itoa(se[si+249]) + ":" + text[se[si+250]:se[si+251]] + strconv.Itoa(se[si+252]) + ":" + text[se[si+253]:se[si+254]] + strconv.Itoa(se[si+255]) + ":" + text[se[si+256]:se[si+257]] + strconv.Itoa(se[si+258]) + ":" + text[se[si+259]:se[si+260]] + strconv.Itoa(se[si+261]) + ":" + text[se[si+262]:se[si+263]] + strconv.Itoa(se[si+264]) + ":" + text[se[si+265]:se[si+266]] + strconv.Itoa(se[si+267]) + ":" + text[se[si+268]:se[si+269]] + strconv.Itoa(se[si+270]) + ":" + text[se[si+271]:se[si+272]] + strconv.Itoa(se[si+273]) + ":" + text[se[si+274]:se[si+275]] + strconv.Itoa(se[si+276]) + ":" + text[se[si+277]:se[si+278]] + strconv.Itoa(se[si+279]) + ":" + text[se[si+280]:se[si+281]] + strconv.Itoa(se[si+282]) + ":" + text[se[si+283]:se[si+284]] + strconv.Itoa(se[si+285]) + ":" + text[se[si+286]:se[si+287]] + strconv.Itoa(se[si+288]) + ":" + text[se[si+289]:se[si+290]] + strconv.Itoa(se[si+291]) + ":" + text[se[si+292]:se[si+293]] + strconv.Itoa(se[si+294]) + ":" + text[se[si+295]:se[si+296]] + strconv.Itoa(se[si+297]) + ":" + text[se[si+298]:se[si+299]] + strconv.Itoa(se[si+300]) + ":" + text[se[si+301]:se[si+302]] + strconv.Itoa(se[si+303]) + ":" + text[se[si+304]:se[si+305]] + strconv.Itoa(se[si+306]) + ":" + text[se[si+307]:se[si+308]] + strconv.Itoa(se[si+309]) + ":" + text[se[si+310]:se[si+311]] + strconv.Itoa(se[si+312]) + ":" + text[se[si+313]:se[si+314]] + strconv.Itoa(se[si+315]) + ":" + text[se[si+316]:se[si+317]] + strconv.Itoa(se[si+318]) + ":" + text[se[si+319]:se[si+320]] + strconv.Itoa(se[si+321]) + ":" + text[se[si+322]:se[si+323]] + strconv.Itoa(se[si+324]) + ":" + text[se[si+325]:se[si+326]] + strconv.Itoa(se[si+327]) + ":" + text[se[si+328]:se[si+329]] + strconv.Itoa(se[si+330]) + ":" + text[se[si+331]:se[si+332]] + strconv.Itoa(se[si+333]) + ":" + text[se[si+334]:se[si+335]] + strconv.Itoa(se[si+336]) + ":" + text[se[si+337]:se[si+338]] + strconv.Itoa(se[si+339]) + ":" + text[se[si+340]:se[si+341]] + strconv.Itoa(se[si+342]) + ":" + text[se[si+343]:se[si+344]] + strconv.Itoa(se[si+345]) + ":" + text[se[si+346]:se[si+347]] + strconv.Itoa(se[si+348]) + ":" + text[se[si+349]:se[si+350]] + strconv.Itoa(se[si+351]) + ":" + text[se[si+352]:se[si+353]] + strconv.Itoa(se[si+354]) + ":" + text[se[si+355]:se[si+356]] + strconv.Itoa(se[si+357]) + ":" + text[se[si+358]:se[si+359]] + strconv.Itoa(se[si+360]) + ":" + text[se[si+361]:se[si+362]] + strconv.Itoa(se[si+363]) + ":" + text[se[si+364]:se[si+365]] + strconv.Itoa(se[si+366]) + ":" + text[se[si+367]:se[si+368]] + strconv.Itoa(se[si+369]) + ":" + text[se[si+370]:se[si+371]] + strconv.Itoa(se[si+372]) + ":" + text[se[si+373]:se[si+374]] + strconv.Itoa(se[si+375]) + ":" + text[se[si+376]:se[si+377]] + strconv.Itoa(se[si+378]) + ":" + text[se[si+379]:se[si+380]] + strconv.Itoa(se[si+381]) + ":" + text[se[si+382]:se[si+383]])
		si = si + 384
	}
	for si+192 <= len(se) {
		os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]] + strconv.Itoa(se[si+24]) + ":" + text[se[si+25]:se[si+26]] + strconv.Itoa(se[si+27]) + ":" + text[se[si+28]:se[si+29]] + strconv.Itoa(se[si+30]) + ":" + text[se[si+31]:se[si+32]] + strconv.Itoa(se[si+33]) + ":" + text[se[si+34]:se[si+35]] + strconv.Itoa(se[si+36]) + ":" + text[se[si+37]:se[si+38]] + strconv.Itoa(se[si+39]) + ":" + text[se[si+40]:se[si+41]] + strconv.Itoa(se[si+42]) + ":" + text[se[si+43]:se[si+44]] + strconv.Itoa(se[si+45]) + ":" + text[se[si+46]:se[si+47]] + strconv.Itoa(se[si+48]) + ":" + text[se[si+49]:se[si+50]] + strconv.Itoa(se[si+51]) + ":" + text[se[si+52]:se[si+53]] + strconv.Itoa(se[si+54]) + ":" + text[se[si+55]:se[si+56]] + strconv.Itoa(se[si+57]) + ":" + text[se[si+58]:se[si+59]] + strconv.Itoa(se[si+60]) + ":" + text[se[si+61]:se[si+62]] + strconv.Itoa(se[si+63]) + ":" + text[se[si+64]:se[si+65]] + strconv.Itoa(se[si+66]) + ":" + text[se[si+67]:se[si+68]] + strconv.Itoa(se[si+69]) + ":" + text[se[si+70]:se[si+71]] + strconv.Itoa(se[si+72]) + ":" + text[se[si+73]:se[si+74]] + strconv.Itoa(se[si+75]) + ":" + text[se[si+76]:se[si+77]] + strconv.Itoa(se[si+78]) + ":" + text[se[si+79]:se[si+80]] + strconv.Itoa(se[si+81]) + ":" + text[se[si+82]:se[si+83]] + strconv.Itoa(se[si+84]) + ":" + text[se[si+85]:se[si+86]] + strconv.Itoa(se[si+87]) + ":" + text[se[si+88]:se[si+89]] + strconv.Itoa(se[si+90]) + ":" + text[se[si+91]:se[si+92]] + strconv.Itoa(se[si+93]) + ":" + text[se[si+94]:se[si+95]] + strconv.Itoa(se[si+96]) + ":" + text[se[si+97]:se[si+98]] + strconv.Itoa(se[si+99]) + ":" + text[se[si+100]:se[si+101]] + strconv.Itoa(se[si+102]) + ":" + text[se[si+103]:se[si+104]] + strconv.Itoa(se[si+105]) + ":" + text[se[si+106]:se[si+107]] + strconv.Itoa(se[si+108]) + ":" + text[se[si+109]:se[si+110]] + strconv.Itoa(se[si+111]) + ":" + text[se[si+112]:se[si+113]] + strconv.Itoa(se[si+114]) + ":" + text[se[si+115]:se[si+116]] + strconv.Itoa(se[si+117]) + ":" + text[se[si+118]:se[si+119]] + strconv.Itoa(se[si+120]) + ":" + text[se[si+121]:se[si+122]] + strconv.Itoa(se[si+123]) + ":" + text[se[si+124]:se[si+125]] + strconv.Itoa(se[si+126]) + ":" + text[se[si+127]:se[si+128]] + strconv.Itoa(se[si+129]) + ":" + text[se[si+130]:se[si+131]] + strconv.Itoa(se[si+132]) + ":" + text[se[si+133]:se[si+134]] + strconv.Itoa(se[si+135]) + ":" + text[se[si+136]:se[si+137]] + strconv.Itoa(se[si+138]) + ":" + text[se[si+139]:se[si+140]] + strconv.Itoa(se[si+141]) + ":" + text[se[si+142]:se[si+143]] + strconv.Itoa(se[si+144]) + ":" + text[se[si+145]:se[si+146]] + strconv.Itoa(se[si+147]) + ":" + text[se[si+148]:se[si+149]] + strconv.Itoa(se[si+150]) + ":" + text[se[si+151]:se[si+152]] + strconv.Itoa(se[si+153]) + ":" + text[se[si+154]:se[si+155]] + strconv.Itoa(se[si+156]) + ":" + text[se[si+157]:se[si+158]] + strconv.Itoa(se[si+159]) + ":" + text[se[si+160]:se[si+161]] + strconv.Itoa(se[si+162]) + ":" + text[se[si+163]:se[si+164]] + strconv.Itoa(se[si+165]) + ":" + text[se[si+166]:se[si+167]] + strconv.Itoa(se[si+168]) + ":" + text[se[si+169]:se[si+170]] + strconv.Itoa(se[si+171]) + ":" + text[se[si+172]:se[si+173]] + strconv.Itoa(se[si+174]) + ":" + text[se[si+175]:se[si+176]] + strconv.Itoa(se[si+177]) + ":" + text[se[si+178]:se[si+179]] + strconv.Itoa(se[si+180]) + ":" + text[se[si+181]:se[si+182]] + strconv.Itoa(se[si+183]) + ":" + text[se[si+184]:se[si+185]] + strconv.Itoa(se[si+186]) + ":" + text[se[si+187]:se[si+188]] + strconv.Itoa(se[si+189]) + ":" + text[se[si+190]:se[si+191]])
		si = si + 192
	}
	for si+96 <= len(se) {
		os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]] + strconv.Itoa(se[si+24]) + ":" + text[se[si+25]:se[si+26]] + strconv.Itoa(se[si+27]) + ":" + text[se[si+28]:se[si+29]] + strconv.Itoa(se[si+30]) + ":" + text[se[si+31]:se[si+32]] + strconv.Itoa(se[si+33]) + ":" + text[se[si+34]:se[si+35]] + strconv.Itoa(se[si+36]) + ":" + text[se[si+37]:se[si+38]] + strconv.Itoa(se[si+39]) + ":" + text[se[si+40]:se[si+41]] + strconv.Itoa(se[si+42]) + ":" + text[se[si+43]:se[si+44]] + strconv.Itoa(se[si+45]) + ":" + text[se[si+46]:se[si+47]] + strconv.Itoa(se[si+48]) + ":" + text[se[si+49]:se[si+50]] + strconv.Itoa(se[si+51]) + ":" + text[se[si+52]:se[si+53]] + strconv.Itoa(se[si+54]) + ":" + text[se[si+55]:se[si+56]] + strconv.Itoa(se[si+57]) + ":" + text[se[si+58]:se[si+59]] + strconv.Itoa(se[si+60]) + ":" + text[se[si+61]:se[si+62]] + strconv.Itoa(se[si+63]) + ":" + text[se[si+64]:se[si+65]] + strconv.Itoa(se[si+66]) + ":" + text[se[si+67]:se[si+68]] + strconv.Itoa(se[si+69]) + ":" + text[se[si+70]:se[si+71]] + strconv.Itoa(se[si+72]) + ":" + text[se[si+73]:se[si+74]] + strconv.Itoa(se[si+75]) + ":" + text[se[si+76]:se[si+77]] + strconv.Itoa(se[si+78]) + ":" + text[se[si+79]:se[si+80]] + strconv.Itoa(se[si+81]) + ":" + text[se[si+82]:se[si+83]] + strconv.Itoa(se[si+84]) + ":" + text[se[si+85]:se[si+86]] + strconv.Itoa(se[si+87]) + ":" + text[se[si+88]:se[si+89]] + strconv.Itoa(se[si+90]) + ":" + text[se[si+91]:se[si+92]] + strconv.Itoa(se[si+93]) + ":" + text[se[si+94]:se[si+95]])
		si = si + 96
	}
	for si+48 <= len(se) {
		os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]] + strconv.Itoa(se[si+24]) + ":" + text[se[si+25]:se[si+26]] + strconv.Itoa(se[si+27]) + ":" + text[se[si+28]:se[si+29]] + strconv.Itoa(se[si+30]) + ":" + text[se[si+31]:se[si+32]] + strconv.Itoa(se[si+33]) + ":" + text[se[si+34]:se[si+35]] + strconv.Itoa(se[si+36]) + ":" + text[se[si+37]:se[si+38]] + strconv.Itoa(se[si+39]) + ":" + text[se[si+40]:se[si+41]] + strconv.Itoa(se[si+42]) + ":" + text[se[si+43]:se[si+44]] + strconv.Itoa(se[si+45]) + ":" + text[se[si+46]:se[si+47]])
		si = si + 48
	}
	for si+24 <= len(se) {
		os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]])
		si = si + 24
	}
	for si+12 <= len(se) {
		os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]])
		si = si + 12
	}
	for si+6 <= len(se) {
		os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]])
		si = si + 6
	}
	for si+3 <= len(se) {
		os.Stdout.WriteString(strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]])
		si = si + 3
	}
	if needNL {
		os.Stdout.WriteString("\n")
	}
	return count
}

func scanNMulti(text string, needle string, prefix string, flagI bool) int {
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	// 57880 num-pairs print: se [ln, start, end] triples +
	// strconv.Itoa chains fuse into the runtime num-pairs
	// gather-write (itoa into stack buffers), replacing the
	// fresh []byte itoa alloc + parts slots per match.
	se := []int{}
	ln := 1
	lnPos := 0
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
		se = append(se, ln)
		se = append(se, start)
		if end < len(text) {
			se = append(se, end+1)
		} else {
			se = append(se, end)
			needNL = true
		}
		if len(se) == 768 {
			os.Stdout.WriteString(prefix + strconv.Itoa(se[0]) + ":" + text[se[1]:se[2]] + prefix + strconv.Itoa(se[3]) + ":" + text[se[4]:se[5]] + prefix + strconv.Itoa(se[6]) + ":" + text[se[7]:se[8]] + prefix + strconv.Itoa(se[9]) + ":" + text[se[10]:se[11]] + prefix + strconv.Itoa(se[12]) + ":" + text[se[13]:se[14]] + prefix + strconv.Itoa(se[15]) + ":" + text[se[16]:se[17]] + prefix + strconv.Itoa(se[18]) + ":" + text[se[19]:se[20]] + prefix + strconv.Itoa(se[21]) + ":" + text[se[22]:se[23]] + prefix + strconv.Itoa(se[24]) + ":" + text[se[25]:se[26]] + prefix + strconv.Itoa(se[27]) + ":" + text[se[28]:se[29]] + prefix + strconv.Itoa(se[30]) + ":" + text[se[31]:se[32]] + prefix + strconv.Itoa(se[33]) + ":" + text[se[34]:se[35]] + prefix + strconv.Itoa(se[36]) + ":" + text[se[37]:se[38]] + prefix + strconv.Itoa(se[39]) + ":" + text[se[40]:se[41]] + prefix + strconv.Itoa(se[42]) + ":" + text[se[43]:se[44]] + prefix + strconv.Itoa(se[45]) + ":" + text[se[46]:se[47]] + prefix + strconv.Itoa(se[48]) + ":" + text[se[49]:se[50]] + prefix + strconv.Itoa(se[51]) + ":" + text[se[52]:se[53]] + prefix + strconv.Itoa(se[54]) + ":" + text[se[55]:se[56]] + prefix + strconv.Itoa(se[57]) + ":" + text[se[58]:se[59]] + prefix + strconv.Itoa(se[60]) + ":" + text[se[61]:se[62]] + prefix + strconv.Itoa(se[63]) + ":" + text[se[64]:se[65]] + prefix + strconv.Itoa(se[66]) + ":" + text[se[67]:se[68]] + prefix + strconv.Itoa(se[69]) + ":" + text[se[70]:se[71]] + prefix + strconv.Itoa(se[72]) + ":" + text[se[73]:se[74]] + prefix + strconv.Itoa(se[75]) + ":" + text[se[76]:se[77]] + prefix + strconv.Itoa(se[78]) + ":" + text[se[79]:se[80]] + prefix + strconv.Itoa(se[81]) + ":" + text[se[82]:se[83]] + prefix + strconv.Itoa(se[84]) + ":" + text[se[85]:se[86]] + prefix + strconv.Itoa(se[87]) + ":" + text[se[88]:se[89]] + prefix + strconv.Itoa(se[90]) + ":" + text[se[91]:se[92]] + prefix + strconv.Itoa(se[93]) + ":" + text[se[94]:se[95]] + prefix + strconv.Itoa(se[96]) + ":" + text[se[97]:se[98]] + prefix + strconv.Itoa(se[99]) + ":" + text[se[100]:se[101]] + prefix + strconv.Itoa(se[102]) + ":" + text[se[103]:se[104]] + prefix + strconv.Itoa(se[105]) + ":" + text[se[106]:se[107]] + prefix + strconv.Itoa(se[108]) + ":" + text[se[109]:se[110]] + prefix + strconv.Itoa(se[111]) + ":" + text[se[112]:se[113]] + prefix + strconv.Itoa(se[114]) + ":" + text[se[115]:se[116]] + prefix + strconv.Itoa(se[117]) + ":" + text[se[118]:se[119]] + prefix + strconv.Itoa(se[120]) + ":" + text[se[121]:se[122]] + prefix + strconv.Itoa(se[123]) + ":" + text[se[124]:se[125]] + prefix + strconv.Itoa(se[126]) + ":" + text[se[127]:se[128]] + prefix + strconv.Itoa(se[129]) + ":" + text[se[130]:se[131]] + prefix + strconv.Itoa(se[132]) + ":" + text[se[133]:se[134]] + prefix + strconv.Itoa(se[135]) + ":" + text[se[136]:se[137]] + prefix + strconv.Itoa(se[138]) + ":" + text[se[139]:se[140]] + prefix + strconv.Itoa(se[141]) + ":" + text[se[142]:se[143]] + prefix + strconv.Itoa(se[144]) + ":" + text[se[145]:se[146]] + prefix + strconv.Itoa(se[147]) + ":" + text[se[148]:se[149]] + prefix + strconv.Itoa(se[150]) + ":" + text[se[151]:se[152]] + prefix + strconv.Itoa(se[153]) + ":" + text[se[154]:se[155]] + prefix + strconv.Itoa(se[156]) + ":" + text[se[157]:se[158]] + prefix + strconv.Itoa(se[159]) + ":" + text[se[160]:se[161]] + prefix + strconv.Itoa(se[162]) + ":" + text[se[163]:se[164]] + prefix + strconv.Itoa(se[165]) + ":" + text[se[166]:se[167]] + prefix + strconv.Itoa(se[168]) + ":" + text[se[169]:se[170]] + prefix + strconv.Itoa(se[171]) + ":" + text[se[172]:se[173]] + prefix + strconv.Itoa(se[174]) + ":" + text[se[175]:se[176]] + prefix + strconv.Itoa(se[177]) + ":" + text[se[178]:se[179]] + prefix + strconv.Itoa(se[180]) + ":" + text[se[181]:se[182]] + prefix + strconv.Itoa(se[183]) + ":" + text[se[184]:se[185]] + prefix + strconv.Itoa(se[186]) + ":" + text[se[187]:se[188]] + prefix + strconv.Itoa(se[189]) + ":" + text[se[190]:se[191]] + prefix + strconv.Itoa(se[192]) + ":" + text[se[193]:se[194]] + prefix + strconv.Itoa(se[195]) + ":" + text[se[196]:se[197]] + prefix + strconv.Itoa(se[198]) + ":" + text[se[199]:se[200]] + prefix + strconv.Itoa(se[201]) + ":" + text[se[202]:se[203]] + prefix + strconv.Itoa(se[204]) + ":" + text[se[205]:se[206]] + prefix + strconv.Itoa(se[207]) + ":" + text[se[208]:se[209]] + prefix + strconv.Itoa(se[210]) + ":" + text[se[211]:se[212]] + prefix + strconv.Itoa(se[213]) + ":" + text[se[214]:se[215]] + prefix + strconv.Itoa(se[216]) + ":" + text[se[217]:se[218]] + prefix + strconv.Itoa(se[219]) + ":" + text[se[220]:se[221]] + prefix + strconv.Itoa(se[222]) + ":" + text[se[223]:se[224]] + prefix + strconv.Itoa(se[225]) + ":" + text[se[226]:se[227]] + prefix + strconv.Itoa(se[228]) + ":" + text[se[229]:se[230]] + prefix + strconv.Itoa(se[231]) + ":" + text[se[232]:se[233]] + prefix + strconv.Itoa(se[234]) + ":" + text[se[235]:se[236]] + prefix + strconv.Itoa(se[237]) + ":" + text[se[238]:se[239]] + prefix + strconv.Itoa(se[240]) + ":" + text[se[241]:se[242]] + prefix + strconv.Itoa(se[243]) + ":" + text[se[244]:se[245]] + prefix + strconv.Itoa(se[246]) + ":" + text[se[247]:se[248]] + prefix + strconv.Itoa(se[249]) + ":" + text[se[250]:se[251]] + prefix + strconv.Itoa(se[252]) + ":" + text[se[253]:se[254]] + prefix + strconv.Itoa(se[255]) + ":" + text[se[256]:se[257]] + prefix + strconv.Itoa(se[258]) + ":" + text[se[259]:se[260]] + prefix + strconv.Itoa(se[261]) + ":" + text[se[262]:se[263]] + prefix + strconv.Itoa(se[264]) + ":" + text[se[265]:se[266]] + prefix + strconv.Itoa(se[267]) + ":" + text[se[268]:se[269]] + prefix + strconv.Itoa(se[270]) + ":" + text[se[271]:se[272]] + prefix + strconv.Itoa(se[273]) + ":" + text[se[274]:se[275]] + prefix + strconv.Itoa(se[276]) + ":" + text[se[277]:se[278]] + prefix + strconv.Itoa(se[279]) + ":" + text[se[280]:se[281]] + prefix + strconv.Itoa(se[282]) + ":" + text[se[283]:se[284]] + prefix + strconv.Itoa(se[285]) + ":" + text[se[286]:se[287]] + prefix + strconv.Itoa(se[288]) + ":" + text[se[289]:se[290]] + prefix + strconv.Itoa(se[291]) + ":" + text[se[292]:se[293]] + prefix + strconv.Itoa(se[294]) + ":" + text[se[295]:se[296]] + prefix + strconv.Itoa(se[297]) + ":" + text[se[298]:se[299]] + prefix + strconv.Itoa(se[300]) + ":" + text[se[301]:se[302]] + prefix + strconv.Itoa(se[303]) + ":" + text[se[304]:se[305]] + prefix + strconv.Itoa(se[306]) + ":" + text[se[307]:se[308]] + prefix + strconv.Itoa(se[309]) + ":" + text[se[310]:se[311]] + prefix + strconv.Itoa(se[312]) + ":" + text[se[313]:se[314]] + prefix + strconv.Itoa(se[315]) + ":" + text[se[316]:se[317]] + prefix + strconv.Itoa(se[318]) + ":" + text[se[319]:se[320]] + prefix + strconv.Itoa(se[321]) + ":" + text[se[322]:se[323]] + prefix + strconv.Itoa(se[324]) + ":" + text[se[325]:se[326]] + prefix + strconv.Itoa(se[327]) + ":" + text[se[328]:se[329]] + prefix + strconv.Itoa(se[330]) + ":" + text[se[331]:se[332]] + prefix + strconv.Itoa(se[333]) + ":" + text[se[334]:se[335]] + prefix + strconv.Itoa(se[336]) + ":" + text[se[337]:se[338]] + prefix + strconv.Itoa(se[339]) + ":" + text[se[340]:se[341]] + prefix + strconv.Itoa(se[342]) + ":" + text[se[343]:se[344]] + prefix + strconv.Itoa(se[345]) + ":" + text[se[346]:se[347]] + prefix + strconv.Itoa(se[348]) + ":" + text[se[349]:se[350]] + prefix + strconv.Itoa(se[351]) + ":" + text[se[352]:se[353]] + prefix + strconv.Itoa(se[354]) + ":" + text[se[355]:se[356]] + prefix + strconv.Itoa(se[357]) + ":" + text[se[358]:se[359]] + prefix + strconv.Itoa(se[360]) + ":" + text[se[361]:se[362]] + prefix + strconv.Itoa(se[363]) + ":" + text[se[364]:se[365]] + prefix + strconv.Itoa(se[366]) + ":" + text[se[367]:se[368]] + prefix + strconv.Itoa(se[369]) + ":" + text[se[370]:se[371]] + prefix + strconv.Itoa(se[372]) + ":" + text[se[373]:se[374]] + prefix + strconv.Itoa(se[375]) + ":" + text[se[376]:se[377]] + prefix + strconv.Itoa(se[378]) + ":" + text[se[379]:se[380]] + prefix + strconv.Itoa(se[381]) + ":" + text[se[382]:se[383]] + prefix + strconv.Itoa(se[384]) + ":" + text[se[385]:se[386]] + prefix + strconv.Itoa(se[387]) + ":" + text[se[388]:se[389]] + prefix + strconv.Itoa(se[390]) + ":" + text[se[391]:se[392]] + prefix + strconv.Itoa(se[393]) + ":" + text[se[394]:se[395]] + prefix + strconv.Itoa(se[396]) + ":" + text[se[397]:se[398]] + prefix + strconv.Itoa(se[399]) + ":" + text[se[400]:se[401]] + prefix + strconv.Itoa(se[402]) + ":" + text[se[403]:se[404]] + prefix + strconv.Itoa(se[405]) + ":" + text[se[406]:se[407]] + prefix + strconv.Itoa(se[408]) + ":" + text[se[409]:se[410]] + prefix + strconv.Itoa(se[411]) + ":" + text[se[412]:se[413]] + prefix + strconv.Itoa(se[414]) + ":" + text[se[415]:se[416]] + prefix + strconv.Itoa(se[417]) + ":" + text[se[418]:se[419]] + prefix + strconv.Itoa(se[420]) + ":" + text[se[421]:se[422]] + prefix + strconv.Itoa(se[423]) + ":" + text[se[424]:se[425]] + prefix + strconv.Itoa(se[426]) + ":" + text[se[427]:se[428]] + prefix + strconv.Itoa(se[429]) + ":" + text[se[430]:se[431]] + prefix + strconv.Itoa(se[432]) + ":" + text[se[433]:se[434]] + prefix + strconv.Itoa(se[435]) + ":" + text[se[436]:se[437]] + prefix + strconv.Itoa(se[438]) + ":" + text[se[439]:se[440]] + prefix + strconv.Itoa(se[441]) + ":" + text[se[442]:se[443]] + prefix + strconv.Itoa(se[444]) + ":" + text[se[445]:se[446]] + prefix + strconv.Itoa(se[447]) + ":" + text[se[448]:se[449]] + prefix + strconv.Itoa(se[450]) + ":" + text[se[451]:se[452]] + prefix + strconv.Itoa(se[453]) + ":" + text[se[454]:se[455]] + prefix + strconv.Itoa(se[456]) + ":" + text[se[457]:se[458]] + prefix + strconv.Itoa(se[459]) + ":" + text[se[460]:se[461]] + prefix + strconv.Itoa(se[462]) + ":" + text[se[463]:se[464]] + prefix + strconv.Itoa(se[465]) + ":" + text[se[466]:se[467]] + prefix + strconv.Itoa(se[468]) + ":" + text[se[469]:se[470]] + prefix + strconv.Itoa(se[471]) + ":" + text[se[472]:se[473]] + prefix + strconv.Itoa(se[474]) + ":" + text[se[475]:se[476]] + prefix + strconv.Itoa(se[477]) + ":" + text[se[478]:se[479]] + prefix + strconv.Itoa(se[480]) + ":" + text[se[481]:se[482]] + prefix + strconv.Itoa(se[483]) + ":" + text[se[484]:se[485]] + prefix + strconv.Itoa(se[486]) + ":" + text[se[487]:se[488]] + prefix + strconv.Itoa(se[489]) + ":" + text[se[490]:se[491]] + prefix + strconv.Itoa(se[492]) + ":" + text[se[493]:se[494]] + prefix + strconv.Itoa(se[495]) + ":" + text[se[496]:se[497]] + prefix + strconv.Itoa(se[498]) + ":" + text[se[499]:se[500]] + prefix + strconv.Itoa(se[501]) + ":" + text[se[502]:se[503]] + prefix + strconv.Itoa(se[504]) + ":" + text[se[505]:se[506]] + prefix + strconv.Itoa(se[507]) + ":" + text[se[508]:se[509]] + prefix + strconv.Itoa(se[510]) + ":" + text[se[511]:se[512]] + prefix + strconv.Itoa(se[513]) + ":" + text[se[514]:se[515]] + prefix + strconv.Itoa(se[516]) + ":" + text[se[517]:se[518]] + prefix + strconv.Itoa(se[519]) + ":" + text[se[520]:se[521]] + prefix + strconv.Itoa(se[522]) + ":" + text[se[523]:se[524]] + prefix + strconv.Itoa(se[525]) + ":" + text[se[526]:se[527]] + prefix + strconv.Itoa(se[528]) + ":" + text[se[529]:se[530]] + prefix + strconv.Itoa(se[531]) + ":" + text[se[532]:se[533]] + prefix + strconv.Itoa(se[534]) + ":" + text[se[535]:se[536]] + prefix + strconv.Itoa(se[537]) + ":" + text[se[538]:se[539]] + prefix + strconv.Itoa(se[540]) + ":" + text[se[541]:se[542]] + prefix + strconv.Itoa(se[543]) + ":" + text[se[544]:se[545]] + prefix + strconv.Itoa(se[546]) + ":" + text[se[547]:se[548]] + prefix + strconv.Itoa(se[549]) + ":" + text[se[550]:se[551]] + prefix + strconv.Itoa(se[552]) + ":" + text[se[553]:se[554]] + prefix + strconv.Itoa(se[555]) + ":" + text[se[556]:se[557]] + prefix + strconv.Itoa(se[558]) + ":" + text[se[559]:se[560]] + prefix + strconv.Itoa(se[561]) + ":" + text[se[562]:se[563]] + prefix + strconv.Itoa(se[564]) + ":" + text[se[565]:se[566]] + prefix + strconv.Itoa(se[567]) + ":" + text[se[568]:se[569]] + prefix + strconv.Itoa(se[570]) + ":" + text[se[571]:se[572]] + prefix + strconv.Itoa(se[573]) + ":" + text[se[574]:se[575]] + prefix + strconv.Itoa(se[576]) + ":" + text[se[577]:se[578]] + prefix + strconv.Itoa(se[579]) + ":" + text[se[580]:se[581]] + prefix + strconv.Itoa(se[582]) + ":" + text[se[583]:se[584]] + prefix + strconv.Itoa(se[585]) + ":" + text[se[586]:se[587]] + prefix + strconv.Itoa(se[588]) + ":" + text[se[589]:se[590]] + prefix + strconv.Itoa(se[591]) + ":" + text[se[592]:se[593]] + prefix + strconv.Itoa(se[594]) + ":" + text[se[595]:se[596]] + prefix + strconv.Itoa(se[597]) + ":" + text[se[598]:se[599]] + prefix + strconv.Itoa(se[600]) + ":" + text[se[601]:se[602]] + prefix + strconv.Itoa(se[603]) + ":" + text[se[604]:se[605]] + prefix + strconv.Itoa(se[606]) + ":" + text[se[607]:se[608]] + prefix + strconv.Itoa(se[609]) + ":" + text[se[610]:se[611]] + prefix + strconv.Itoa(se[612]) + ":" + text[se[613]:se[614]] + prefix + strconv.Itoa(se[615]) + ":" + text[se[616]:se[617]] + prefix + strconv.Itoa(se[618]) + ":" + text[se[619]:se[620]] + prefix + strconv.Itoa(se[621]) + ":" + text[se[622]:se[623]] + prefix + strconv.Itoa(se[624]) + ":" + text[se[625]:se[626]] + prefix + strconv.Itoa(se[627]) + ":" + text[se[628]:se[629]] + prefix + strconv.Itoa(se[630]) + ":" + text[se[631]:se[632]] + prefix + strconv.Itoa(se[633]) + ":" + text[se[634]:se[635]] + prefix + strconv.Itoa(se[636]) + ":" + text[se[637]:se[638]] + prefix + strconv.Itoa(se[639]) + ":" + text[se[640]:se[641]] + prefix + strconv.Itoa(se[642]) + ":" + text[se[643]:se[644]] + prefix + strconv.Itoa(se[645]) + ":" + text[se[646]:se[647]] + prefix + strconv.Itoa(se[648]) + ":" + text[se[649]:se[650]] + prefix + strconv.Itoa(se[651]) + ":" + text[se[652]:se[653]] + prefix + strconv.Itoa(se[654]) + ":" + text[se[655]:se[656]] + prefix + strconv.Itoa(se[657]) + ":" + text[se[658]:se[659]] + prefix + strconv.Itoa(se[660]) + ":" + text[se[661]:se[662]] + prefix + strconv.Itoa(se[663]) + ":" + text[se[664]:se[665]] + prefix + strconv.Itoa(se[666]) + ":" + text[se[667]:se[668]] + prefix + strconv.Itoa(se[669]) + ":" + text[se[670]:se[671]] + prefix + strconv.Itoa(se[672]) + ":" + text[se[673]:se[674]] + prefix + strconv.Itoa(se[675]) + ":" + text[se[676]:se[677]] + prefix + strconv.Itoa(se[678]) + ":" + text[se[679]:se[680]] + prefix + strconv.Itoa(se[681]) + ":" + text[se[682]:se[683]] + prefix + strconv.Itoa(se[684]) + ":" + text[se[685]:se[686]] + prefix + strconv.Itoa(se[687]) + ":" + text[se[688]:se[689]] + prefix + strconv.Itoa(se[690]) + ":" + text[se[691]:se[692]] + prefix + strconv.Itoa(se[693]) + ":" + text[se[694]:se[695]] + prefix + strconv.Itoa(se[696]) + ":" + text[se[697]:se[698]] + prefix + strconv.Itoa(se[699]) + ":" + text[se[700]:se[701]] + prefix + strconv.Itoa(se[702]) + ":" + text[se[703]:se[704]] + prefix + strconv.Itoa(se[705]) + ":" + text[se[706]:se[707]] + prefix + strconv.Itoa(se[708]) + ":" + text[se[709]:se[710]] + prefix + strconv.Itoa(se[711]) + ":" + text[se[712]:se[713]] + prefix + strconv.Itoa(se[714]) + ":" + text[se[715]:se[716]] + prefix + strconv.Itoa(se[717]) + ":" + text[se[718]:se[719]] + prefix + strconv.Itoa(se[720]) + ":" + text[se[721]:se[722]] + prefix + strconv.Itoa(se[723]) + ":" + text[se[724]:se[725]] + prefix + strconv.Itoa(se[726]) + ":" + text[se[727]:se[728]] + prefix + strconv.Itoa(se[729]) + ":" + text[se[730]:se[731]] + prefix + strconv.Itoa(se[732]) + ":" + text[se[733]:se[734]] + prefix + strconv.Itoa(se[735]) + ":" + text[se[736]:se[737]] + prefix + strconv.Itoa(se[738]) + ":" + text[se[739]:se[740]] + prefix + strconv.Itoa(se[741]) + ":" + text[se[742]:se[743]] + prefix + strconv.Itoa(se[744]) + ":" + text[se[745]:se[746]] + prefix + strconv.Itoa(se[747]) + ":" + text[se[748]:se[749]] + prefix + strconv.Itoa(se[750]) + ":" + text[se[751]:se[752]] + prefix + strconv.Itoa(se[753]) + ":" + text[se[754]:se[755]] + prefix + strconv.Itoa(se[756]) + ":" + text[se[757]:se[758]] + prefix + strconv.Itoa(se[759]) + ":" + text[se[760]:se[761]] + prefix + strconv.Itoa(se[762]) + ":" + text[se[763]:se[764]] + prefix + strconv.Itoa(se[765]) + ":" + text[se[766]:se[767]])
			se = se[:0]
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	si := 0
	for si+384 <= len(se) {
		os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + prefix + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + prefix + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + prefix + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + prefix + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + prefix + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + prefix + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + prefix + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]] + prefix + strconv.Itoa(se[si+24]) + ":" + text[se[si+25]:se[si+26]] + prefix + strconv.Itoa(se[si+27]) + ":" + text[se[si+28]:se[si+29]] + prefix + strconv.Itoa(se[si+30]) + ":" + text[se[si+31]:se[si+32]] + prefix + strconv.Itoa(se[si+33]) + ":" + text[se[si+34]:se[si+35]] + prefix + strconv.Itoa(se[si+36]) + ":" + text[se[si+37]:se[si+38]] + prefix + strconv.Itoa(se[si+39]) + ":" + text[se[si+40]:se[si+41]] + prefix + strconv.Itoa(se[si+42]) + ":" + text[se[si+43]:se[si+44]] + prefix + strconv.Itoa(se[si+45]) + ":" + text[se[si+46]:se[si+47]] + prefix + strconv.Itoa(se[si+48]) + ":" + text[se[si+49]:se[si+50]] + prefix + strconv.Itoa(se[si+51]) + ":" + text[se[si+52]:se[si+53]] + prefix + strconv.Itoa(se[si+54]) + ":" + text[se[si+55]:se[si+56]] + prefix + strconv.Itoa(se[si+57]) + ":" + text[se[si+58]:se[si+59]] + prefix + strconv.Itoa(se[si+60]) + ":" + text[se[si+61]:se[si+62]] + prefix + strconv.Itoa(se[si+63]) + ":" + text[se[si+64]:se[si+65]] + prefix + strconv.Itoa(se[si+66]) + ":" + text[se[si+67]:se[si+68]] + prefix + strconv.Itoa(se[si+69]) + ":" + text[se[si+70]:se[si+71]] + prefix + strconv.Itoa(se[si+72]) + ":" + text[se[si+73]:se[si+74]] + prefix + strconv.Itoa(se[si+75]) + ":" + text[se[si+76]:se[si+77]] + prefix + strconv.Itoa(se[si+78]) + ":" + text[se[si+79]:se[si+80]] + prefix + strconv.Itoa(se[si+81]) + ":" + text[se[si+82]:se[si+83]] + prefix + strconv.Itoa(se[si+84]) + ":" + text[se[si+85]:se[si+86]] + prefix + strconv.Itoa(se[si+87]) + ":" + text[se[si+88]:se[si+89]] + prefix + strconv.Itoa(se[si+90]) + ":" + text[se[si+91]:se[si+92]] + prefix + strconv.Itoa(se[si+93]) + ":" + text[se[si+94]:se[si+95]] + prefix + strconv.Itoa(se[si+96]) + ":" + text[se[si+97]:se[si+98]] + prefix + strconv.Itoa(se[si+99]) + ":" + text[se[si+100]:se[si+101]] + prefix + strconv.Itoa(se[si+102]) + ":" + text[se[si+103]:se[si+104]] + prefix + strconv.Itoa(se[si+105]) + ":" + text[se[si+106]:se[si+107]] + prefix + strconv.Itoa(se[si+108]) + ":" + text[se[si+109]:se[si+110]] + prefix + strconv.Itoa(se[si+111]) + ":" + text[se[si+112]:se[si+113]] + prefix + strconv.Itoa(se[si+114]) + ":" + text[se[si+115]:se[si+116]] + prefix + strconv.Itoa(se[si+117]) + ":" + text[se[si+118]:se[si+119]] + prefix + strconv.Itoa(se[si+120]) + ":" + text[se[si+121]:se[si+122]] + prefix + strconv.Itoa(se[si+123]) + ":" + text[se[si+124]:se[si+125]] + prefix + strconv.Itoa(se[si+126]) + ":" + text[se[si+127]:se[si+128]] + prefix + strconv.Itoa(se[si+129]) + ":" + text[se[si+130]:se[si+131]] + prefix + strconv.Itoa(se[si+132]) + ":" + text[se[si+133]:se[si+134]] + prefix + strconv.Itoa(se[si+135]) + ":" + text[se[si+136]:se[si+137]] + prefix + strconv.Itoa(se[si+138]) + ":" + text[se[si+139]:se[si+140]] + prefix + strconv.Itoa(se[si+141]) + ":" + text[se[si+142]:se[si+143]] + prefix + strconv.Itoa(se[si+144]) + ":" + text[se[si+145]:se[si+146]] + prefix + strconv.Itoa(se[si+147]) + ":" + text[se[si+148]:se[si+149]] + prefix + strconv.Itoa(se[si+150]) + ":" + text[se[si+151]:se[si+152]] + prefix + strconv.Itoa(se[si+153]) + ":" + text[se[si+154]:se[si+155]] + prefix + strconv.Itoa(se[si+156]) + ":" + text[se[si+157]:se[si+158]] + prefix + strconv.Itoa(se[si+159]) + ":" + text[se[si+160]:se[si+161]] + prefix + strconv.Itoa(se[si+162]) + ":" + text[se[si+163]:se[si+164]] + prefix + strconv.Itoa(se[si+165]) + ":" + text[se[si+166]:se[si+167]] + prefix + strconv.Itoa(se[si+168]) + ":" + text[se[si+169]:se[si+170]] + prefix + strconv.Itoa(se[si+171]) + ":" + text[se[si+172]:se[si+173]] + prefix + strconv.Itoa(se[si+174]) + ":" + text[se[si+175]:se[si+176]] + prefix + strconv.Itoa(se[si+177]) + ":" + text[se[si+178]:se[si+179]] + prefix + strconv.Itoa(se[si+180]) + ":" + text[se[si+181]:se[si+182]] + prefix + strconv.Itoa(se[si+183]) + ":" + text[se[si+184]:se[si+185]] + prefix + strconv.Itoa(se[si+186]) + ":" + text[se[si+187]:se[si+188]] + prefix + strconv.Itoa(se[si+189]) + ":" + text[se[si+190]:se[si+191]] + prefix + strconv.Itoa(se[si+192]) + ":" + text[se[si+193]:se[si+194]] + prefix + strconv.Itoa(se[si+195]) + ":" + text[se[si+196]:se[si+197]] + prefix + strconv.Itoa(se[si+198]) + ":" + text[se[si+199]:se[si+200]] + prefix + strconv.Itoa(se[si+201]) + ":" + text[se[si+202]:se[si+203]] + prefix + strconv.Itoa(se[si+204]) + ":" + text[se[si+205]:se[si+206]] + prefix + strconv.Itoa(se[si+207]) + ":" + text[se[si+208]:se[si+209]] + prefix + strconv.Itoa(se[si+210]) + ":" + text[se[si+211]:se[si+212]] + prefix + strconv.Itoa(se[si+213]) + ":" + text[se[si+214]:se[si+215]] + prefix + strconv.Itoa(se[si+216]) + ":" + text[se[si+217]:se[si+218]] + prefix + strconv.Itoa(se[si+219]) + ":" + text[se[si+220]:se[si+221]] + prefix + strconv.Itoa(se[si+222]) + ":" + text[se[si+223]:se[si+224]] + prefix + strconv.Itoa(se[si+225]) + ":" + text[se[si+226]:se[si+227]] + prefix + strconv.Itoa(se[si+228]) + ":" + text[se[si+229]:se[si+230]] + prefix + strconv.Itoa(se[si+231]) + ":" + text[se[si+232]:se[si+233]] + prefix + strconv.Itoa(se[si+234]) + ":" + text[se[si+235]:se[si+236]] + prefix + strconv.Itoa(se[si+237]) + ":" + text[se[si+238]:se[si+239]] + prefix + strconv.Itoa(se[si+240]) + ":" + text[se[si+241]:se[si+242]] + prefix + strconv.Itoa(se[si+243]) + ":" + text[se[si+244]:se[si+245]] + prefix + strconv.Itoa(se[si+246]) + ":" + text[se[si+247]:se[si+248]] + prefix + strconv.Itoa(se[si+249]) + ":" + text[se[si+250]:se[si+251]] + prefix + strconv.Itoa(se[si+252]) + ":" + text[se[si+253]:se[si+254]] + prefix + strconv.Itoa(se[si+255]) + ":" + text[se[si+256]:se[si+257]] + prefix + strconv.Itoa(se[si+258]) + ":" + text[se[si+259]:se[si+260]] + prefix + strconv.Itoa(se[si+261]) + ":" + text[se[si+262]:se[si+263]] + prefix + strconv.Itoa(se[si+264]) + ":" + text[se[si+265]:se[si+266]] + prefix + strconv.Itoa(se[si+267]) + ":" + text[se[si+268]:se[si+269]] + prefix + strconv.Itoa(se[si+270]) + ":" + text[se[si+271]:se[si+272]] + prefix + strconv.Itoa(se[si+273]) + ":" + text[se[si+274]:se[si+275]] + prefix + strconv.Itoa(se[si+276]) + ":" + text[se[si+277]:se[si+278]] + prefix + strconv.Itoa(se[si+279]) + ":" + text[se[si+280]:se[si+281]] + prefix + strconv.Itoa(se[si+282]) + ":" + text[se[si+283]:se[si+284]] + prefix + strconv.Itoa(se[si+285]) + ":" + text[se[si+286]:se[si+287]] + prefix + strconv.Itoa(se[si+288]) + ":" + text[se[si+289]:se[si+290]] + prefix + strconv.Itoa(se[si+291]) + ":" + text[se[si+292]:se[si+293]] + prefix + strconv.Itoa(se[si+294]) + ":" + text[se[si+295]:se[si+296]] + prefix + strconv.Itoa(se[si+297]) + ":" + text[se[si+298]:se[si+299]] + prefix + strconv.Itoa(se[si+300]) + ":" + text[se[si+301]:se[si+302]] + prefix + strconv.Itoa(se[si+303]) + ":" + text[se[si+304]:se[si+305]] + prefix + strconv.Itoa(se[si+306]) + ":" + text[se[si+307]:se[si+308]] + prefix + strconv.Itoa(se[si+309]) + ":" + text[se[si+310]:se[si+311]] + prefix + strconv.Itoa(se[si+312]) + ":" + text[se[si+313]:se[si+314]] + prefix + strconv.Itoa(se[si+315]) + ":" + text[se[si+316]:se[si+317]] + prefix + strconv.Itoa(se[si+318]) + ":" + text[se[si+319]:se[si+320]] + prefix + strconv.Itoa(se[si+321]) + ":" + text[se[si+322]:se[si+323]] + prefix + strconv.Itoa(se[si+324]) + ":" + text[se[si+325]:se[si+326]] + prefix + strconv.Itoa(se[si+327]) + ":" + text[se[si+328]:se[si+329]] + prefix + strconv.Itoa(se[si+330]) + ":" + text[se[si+331]:se[si+332]] + prefix + strconv.Itoa(se[si+333]) + ":" + text[se[si+334]:se[si+335]] + prefix + strconv.Itoa(se[si+336]) + ":" + text[se[si+337]:se[si+338]] + prefix + strconv.Itoa(se[si+339]) + ":" + text[se[si+340]:se[si+341]] + prefix + strconv.Itoa(se[si+342]) + ":" + text[se[si+343]:se[si+344]] + prefix + strconv.Itoa(se[si+345]) + ":" + text[se[si+346]:se[si+347]] + prefix + strconv.Itoa(se[si+348]) + ":" + text[se[si+349]:se[si+350]] + prefix + strconv.Itoa(se[si+351]) + ":" + text[se[si+352]:se[si+353]] + prefix + strconv.Itoa(se[si+354]) + ":" + text[se[si+355]:se[si+356]] + prefix + strconv.Itoa(se[si+357]) + ":" + text[se[si+358]:se[si+359]] + prefix + strconv.Itoa(se[si+360]) + ":" + text[se[si+361]:se[si+362]] + prefix + strconv.Itoa(se[si+363]) + ":" + text[se[si+364]:se[si+365]] + prefix + strconv.Itoa(se[si+366]) + ":" + text[se[si+367]:se[si+368]] + prefix + strconv.Itoa(se[si+369]) + ":" + text[se[si+370]:se[si+371]] + prefix + strconv.Itoa(se[si+372]) + ":" + text[se[si+373]:se[si+374]] + prefix + strconv.Itoa(se[si+375]) + ":" + text[se[si+376]:se[si+377]] + prefix + strconv.Itoa(se[si+378]) + ":" + text[se[si+379]:se[si+380]] + prefix + strconv.Itoa(se[si+381]) + ":" + text[se[si+382]:se[si+383]])
		si = si + 384
	}
	for si+192 <= len(se) {
		os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + prefix + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + prefix + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + prefix + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + prefix + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + prefix + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + prefix + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + prefix + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]] + prefix + strconv.Itoa(se[si+24]) + ":" + text[se[si+25]:se[si+26]] + prefix + strconv.Itoa(se[si+27]) + ":" + text[se[si+28]:se[si+29]] + prefix + strconv.Itoa(se[si+30]) + ":" + text[se[si+31]:se[si+32]] + prefix + strconv.Itoa(se[si+33]) + ":" + text[se[si+34]:se[si+35]] + prefix + strconv.Itoa(se[si+36]) + ":" + text[se[si+37]:se[si+38]] + prefix + strconv.Itoa(se[si+39]) + ":" + text[se[si+40]:se[si+41]] + prefix + strconv.Itoa(se[si+42]) + ":" + text[se[si+43]:se[si+44]] + prefix + strconv.Itoa(se[si+45]) + ":" + text[se[si+46]:se[si+47]] + prefix + strconv.Itoa(se[si+48]) + ":" + text[se[si+49]:se[si+50]] + prefix + strconv.Itoa(se[si+51]) + ":" + text[se[si+52]:se[si+53]] + prefix + strconv.Itoa(se[si+54]) + ":" + text[se[si+55]:se[si+56]] + prefix + strconv.Itoa(se[si+57]) + ":" + text[se[si+58]:se[si+59]] + prefix + strconv.Itoa(se[si+60]) + ":" + text[se[si+61]:se[si+62]] + prefix + strconv.Itoa(se[si+63]) + ":" + text[se[si+64]:se[si+65]] + prefix + strconv.Itoa(se[si+66]) + ":" + text[se[si+67]:se[si+68]] + prefix + strconv.Itoa(se[si+69]) + ":" + text[se[si+70]:se[si+71]] + prefix + strconv.Itoa(se[si+72]) + ":" + text[se[si+73]:se[si+74]] + prefix + strconv.Itoa(se[si+75]) + ":" + text[se[si+76]:se[si+77]] + prefix + strconv.Itoa(se[si+78]) + ":" + text[se[si+79]:se[si+80]] + prefix + strconv.Itoa(se[si+81]) + ":" + text[se[si+82]:se[si+83]] + prefix + strconv.Itoa(se[si+84]) + ":" + text[se[si+85]:se[si+86]] + prefix + strconv.Itoa(se[si+87]) + ":" + text[se[si+88]:se[si+89]] + prefix + strconv.Itoa(se[si+90]) + ":" + text[se[si+91]:se[si+92]] + prefix + strconv.Itoa(se[si+93]) + ":" + text[se[si+94]:se[si+95]] + prefix + strconv.Itoa(se[si+96]) + ":" + text[se[si+97]:se[si+98]] + prefix + strconv.Itoa(se[si+99]) + ":" + text[se[si+100]:se[si+101]] + prefix + strconv.Itoa(se[si+102]) + ":" + text[se[si+103]:se[si+104]] + prefix + strconv.Itoa(se[si+105]) + ":" + text[se[si+106]:se[si+107]] + prefix + strconv.Itoa(se[si+108]) + ":" + text[se[si+109]:se[si+110]] + prefix + strconv.Itoa(se[si+111]) + ":" + text[se[si+112]:se[si+113]] + prefix + strconv.Itoa(se[si+114]) + ":" + text[se[si+115]:se[si+116]] + prefix + strconv.Itoa(se[si+117]) + ":" + text[se[si+118]:se[si+119]] + prefix + strconv.Itoa(se[si+120]) + ":" + text[se[si+121]:se[si+122]] + prefix + strconv.Itoa(se[si+123]) + ":" + text[se[si+124]:se[si+125]] + prefix + strconv.Itoa(se[si+126]) + ":" + text[se[si+127]:se[si+128]] + prefix + strconv.Itoa(se[si+129]) + ":" + text[se[si+130]:se[si+131]] + prefix + strconv.Itoa(se[si+132]) + ":" + text[se[si+133]:se[si+134]] + prefix + strconv.Itoa(se[si+135]) + ":" + text[se[si+136]:se[si+137]] + prefix + strconv.Itoa(se[si+138]) + ":" + text[se[si+139]:se[si+140]] + prefix + strconv.Itoa(se[si+141]) + ":" + text[se[si+142]:se[si+143]] + prefix + strconv.Itoa(se[si+144]) + ":" + text[se[si+145]:se[si+146]] + prefix + strconv.Itoa(se[si+147]) + ":" + text[se[si+148]:se[si+149]] + prefix + strconv.Itoa(se[si+150]) + ":" + text[se[si+151]:se[si+152]] + prefix + strconv.Itoa(se[si+153]) + ":" + text[se[si+154]:se[si+155]] + prefix + strconv.Itoa(se[si+156]) + ":" + text[se[si+157]:se[si+158]] + prefix + strconv.Itoa(se[si+159]) + ":" + text[se[si+160]:se[si+161]] + prefix + strconv.Itoa(se[si+162]) + ":" + text[se[si+163]:se[si+164]] + prefix + strconv.Itoa(se[si+165]) + ":" + text[se[si+166]:se[si+167]] + prefix + strconv.Itoa(se[si+168]) + ":" + text[se[si+169]:se[si+170]] + prefix + strconv.Itoa(se[si+171]) + ":" + text[se[si+172]:se[si+173]] + prefix + strconv.Itoa(se[si+174]) + ":" + text[se[si+175]:se[si+176]] + prefix + strconv.Itoa(se[si+177]) + ":" + text[se[si+178]:se[si+179]] + prefix + strconv.Itoa(se[si+180]) + ":" + text[se[si+181]:se[si+182]] + prefix + strconv.Itoa(se[si+183]) + ":" + text[se[si+184]:se[si+185]] + prefix + strconv.Itoa(se[si+186]) + ":" + text[se[si+187]:se[si+188]] + prefix + strconv.Itoa(se[si+189]) + ":" + text[se[si+190]:se[si+191]])
		si = si + 192
	}
	for si+96 <= len(se) {
		os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + prefix + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + prefix + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + prefix + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + prefix + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + prefix + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + prefix + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + prefix + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]] + prefix + strconv.Itoa(se[si+24]) + ":" + text[se[si+25]:se[si+26]] + prefix + strconv.Itoa(se[si+27]) + ":" + text[se[si+28]:se[si+29]] + prefix + strconv.Itoa(se[si+30]) + ":" + text[se[si+31]:se[si+32]] + prefix + strconv.Itoa(se[si+33]) + ":" + text[se[si+34]:se[si+35]] + prefix + strconv.Itoa(se[si+36]) + ":" + text[se[si+37]:se[si+38]] + prefix + strconv.Itoa(se[si+39]) + ":" + text[se[si+40]:se[si+41]] + prefix + strconv.Itoa(se[si+42]) + ":" + text[se[si+43]:se[si+44]] + prefix + strconv.Itoa(se[si+45]) + ":" + text[se[si+46]:se[si+47]] + prefix + strconv.Itoa(se[si+48]) + ":" + text[se[si+49]:se[si+50]] + prefix + strconv.Itoa(se[si+51]) + ":" + text[se[si+52]:se[si+53]] + prefix + strconv.Itoa(se[si+54]) + ":" + text[se[si+55]:se[si+56]] + prefix + strconv.Itoa(se[si+57]) + ":" + text[se[si+58]:se[si+59]] + prefix + strconv.Itoa(se[si+60]) + ":" + text[se[si+61]:se[si+62]] + prefix + strconv.Itoa(se[si+63]) + ":" + text[se[si+64]:se[si+65]] + prefix + strconv.Itoa(se[si+66]) + ":" + text[se[si+67]:se[si+68]] + prefix + strconv.Itoa(se[si+69]) + ":" + text[se[si+70]:se[si+71]] + prefix + strconv.Itoa(se[si+72]) + ":" + text[se[si+73]:se[si+74]] + prefix + strconv.Itoa(se[si+75]) + ":" + text[se[si+76]:se[si+77]] + prefix + strconv.Itoa(se[si+78]) + ":" + text[se[si+79]:se[si+80]] + prefix + strconv.Itoa(se[si+81]) + ":" + text[se[si+82]:se[si+83]] + prefix + strconv.Itoa(se[si+84]) + ":" + text[se[si+85]:se[si+86]] + prefix + strconv.Itoa(se[si+87]) + ":" + text[se[si+88]:se[si+89]] + prefix + strconv.Itoa(se[si+90]) + ":" + text[se[si+91]:se[si+92]] + prefix + strconv.Itoa(se[si+93]) + ":" + text[se[si+94]:se[si+95]])
		si = si + 96
	}
	for si+48 <= len(se) {
		os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + prefix + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + prefix + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + prefix + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + prefix + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + prefix + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + prefix + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + prefix + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]] + prefix + strconv.Itoa(se[si+24]) + ":" + text[se[si+25]:se[si+26]] + prefix + strconv.Itoa(se[si+27]) + ":" + text[se[si+28]:se[si+29]] + prefix + strconv.Itoa(se[si+30]) + ":" + text[se[si+31]:se[si+32]] + prefix + strconv.Itoa(se[si+33]) + ":" + text[se[si+34]:se[si+35]] + prefix + strconv.Itoa(se[si+36]) + ":" + text[se[si+37]:se[si+38]] + prefix + strconv.Itoa(se[si+39]) + ":" + text[se[si+40]:se[si+41]] + prefix + strconv.Itoa(se[si+42]) + ":" + text[se[si+43]:se[si+44]] + prefix + strconv.Itoa(se[si+45]) + ":" + text[se[si+46]:se[si+47]])
		si = si + 48
	}
	for si+24 <= len(se) {
		os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + prefix + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + prefix + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + prefix + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]] + prefix + strconv.Itoa(se[si+12]) + ":" + text[se[si+13]:se[si+14]] + prefix + strconv.Itoa(se[si+15]) + ":" + text[se[si+16]:se[si+17]] + prefix + strconv.Itoa(se[si+18]) + ":" + text[se[si+19]:se[si+20]] + prefix + strconv.Itoa(se[si+21]) + ":" + text[se[si+22]:se[si+23]])
		si = si + 24
	}
	for si+12 <= len(se) {
		os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + prefix + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]] + prefix + strconv.Itoa(se[si+6]) + ":" + text[se[si+7]:se[si+8]] + prefix + strconv.Itoa(se[si+9]) + ":" + text[se[si+10]:se[si+11]])
		si = si + 12
	}
	for si+6 <= len(se) {
		os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]] + prefix + strconv.Itoa(se[si+3]) + ":" + text[se[si+4]:se[si+5]])
		si = si + 6
	}
	for si+3 <= len(se) {
		os.Stdout.WriteString(prefix + strconv.Itoa(se[si]) + ":" + text[se[si+1]:se[si+2]])
		si = si + 3
	}
	if needNL {
		os.Stdout.WriteString("\n")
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


// 58241 parallel -r: det26 priced 5000-r at single-thread
// parity with rg -j1 / C full (ReadFile floor ~200ms/5000
// files dominates, walk ~11ms); the 2.34x eight-grid gap
// is rg -j8 threads. Each dir root's sorted top-level
// entries split into 8 contiguous ranges; workers walk +
// read + scan their range into ordered output blocks
// (stdout block, binary-message block, walk-error block,
// count), main writes blocks in range order, errors
// before binary messages (gather-first order). Per-file
// unbuffered channel dispatch was priced worse than
// sequential (rendezvous); partition has no per-file
// channel traffic. Gosla constraints: go/make(chan) not
// in loops or if-blocks, no return with live channels
// (inner block), root/needle bound per worker via [:].
func dirPrefix(dir string) string {
	prefix := dir + "/"
	if len(dir) > 1 {
		if dir[len(dir)-1] == 47 {
			prefix = dir[:len(dir)-1] + "/"
		}
	}
	if dir == "/" {
		prefix = "/"
	}
	return prefix
}

// joinParts: concat16 groups then pairwise merge.
// Accumulator join (block = block + ...) copies the
// growing block per group -- quadratic, priced 31x
// regression on flat 5000-r (50000 parts) same-window.
func joinParts(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	blocks := []string{}
	i := 0
	for i+16 <= len(parts) {
		blocks = append(blocks, parts[i]+parts[i+1]+parts[i+2]+parts[i+3]+parts[i+4]+parts[i+5]+parts[i+6]+parts[i+7]+parts[i+8]+parts[i+9]+parts[i+10]+parts[i+11]+parts[i+12]+parts[i+13]+parts[i+14]+parts[i+15])
		i = i + 16
	}
	for i < len(parts) {
		blocks = append(blocks, parts[i])
		i = i + 1
	}
	cur := blocks
	for len(cur) > 1 {
		next := []string{}
		j := 0
		for j+1 < len(cur) {
			next = append(next, cur[j]+cur[j+1])
			j = j + 2
		}
		if j < len(cur) {
			next = append(next, cur[j])
		}
		cur = next
	}
	return cur[0]
}

func workerRange(root string, lo int, hi int, mode int, needle string, flagN bool, flagI bool, out chan string, binOut chan string, errOut chan string, cntOut chan int) {
	binParts := []string{}
	errParts := []string{}
	names := []string{}
	count := 0
	entries, err := os.ReadDir(root)
	if err == nil {
		prefix := dirPrefix(root)
		ei := 0
		ki := 0
		for ei < len(entries) {
			isDir := entries[ei].IsDir()
			if (mode == 1 && !isDir) || (mode == 0 && isDir) {
				ei = ei + 1
				continue
			}
			ki = ki + 1
			if ki <= lo || ki > hi {
				ei = ei + 1
				continue
			}
			if isDir {
				stack := []string{}
				stack = append(stack, prefix+entries[ei].Name())
				stackTop := 1
				for stackTop > 0 {
					stackTop = stackTop - 1
					dir := stack[stackTop]
					sub, serr := os.ReadDir(dir)
					if serr != nil {
						errParts = append(errParts, "sagrep: "+dir+": Permission denied\n")
					} else {
						sp := dirPrefix(dir)
						subdirs := []string{}
						si := 0
						for si < len(sub) {
							if sub[si].IsDir() {
								subdirs = append(subdirs, sp+sub[si].Name())
							} else {
								names = append(names, sp+sub[si].Name())
							}
							si = si + 1
						}
						di := len(subdirs)
						for di > 0 {
							di = di - 1
							if stackTop < len(stack) {
								stack[stackTop] = subdirs[di]
							} else {
								stack = append(stack, subdirs[di])
							}
							stackTop = stackTop + 1
						}
					}
				}
			} else {
				names = append(names, prefix+entries[ei].Name())
			}
			ei = ei + 1
		}
	}
	parts := []string{}
	ni := 0
	for ni < len(names) {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			text := string(data)
			search := text
			if flagI {
				search = strings.ToLower(text)
			}
			binary := strings.Index(text, string([]byte{0})) >= 0
			prefix := path + ":"
			fileCount := 0
			pos := 0
			ln := 1
			lnPos := 0
			for {
				rel := strings.Index(search[pos:], needle)
				if rel < 0 {
					break
				}
				m := pos + rel
				fileCount = fileCount + 1
				if binary {
					break
				}
				nl := strings.Index(text[m:], "\n")
				end := len(text)
				if nl >= 0 {
					end = m + nl
				}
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
					parts = append(parts, prefix)
					parts = append(parts, itoa(ln))
					parts = append(parts, ":")
					if nl >= 0 {
						parts = append(parts, text[start:end+1])
					} else {
						parts = append(parts, text[start:end]+"\n")
					}
				} else {
					parts = append(parts, prefix)
					if nl >= 0 {
						parts = append(parts, text[start:end+1])
					} else {
						parts = append(parts, text[start:end]+"\n")
					}
				}
				if nl < 0 {
					break
				}
				pos = end + 1
			}
			if binary && fileCount > 0 {
				binParts = append(binParts, "Binary file "+path+" matches\n")
			}
			count = count + fileCount
		}
		ni = ni + 1
	}
	out <- joinParts(parts)
	binOut <- joinParts(binParts)
	errOut <- joinParts(errParts)
	cntOut <- count
}

// parPhase returns "count,errFlag\n"+binaryBlock: binary
// messages are deferred by parRoot until both phases
// done so walk errors precede them (gather-first order);
// errFlag propagates subtree walk errors to the exit code.
func parPhase(root string, n int, mode int, needle string, flagN bool, flagI bool) string {
	per := (n + 7) / 8
	result := ""
	{
		o1 := make(chan string)
		o2 := make(chan string)
		o3 := make(chan string)
		o4 := make(chan string)
		o5 := make(chan string)
		o6 := make(chan string)
		o7 := make(chan string)
		o8 := make(chan string)
		b1 := make(chan string)
		b2 := make(chan string)
		b3 := make(chan string)
		b4 := make(chan string)
		b5 := make(chan string)
		b6 := make(chan string)
		b7 := make(chan string)
		b8 := make(chan string)
		e1 := make(chan string)
		e2 := make(chan string)
		e3 := make(chan string)
		e4 := make(chan string)
		e5 := make(chan string)
		e6 := make(chan string)
		e7 := make(chan string)
		e8 := make(chan string)
		c1 := make(chan int)
		c2 := make(chan int)
		c3 := make(chan int)
		c4 := make(chan int)
		c5 := make(chan int)
		c6 := make(chan int)
		c7 := make(chan int)
		c8 := make(chan int)
		r1 := root[:]
		r2 := root[:]
		r3 := root[:]
		r4 := root[:]
		r5 := root[:]
		r6 := root[:]
		r7 := root[:]
		r8 := root[:]
		n1 := needle[:]
		n2 := needle[:]
		n3 := needle[:]
		n4 := needle[:]
		n5 := needle[:]
		n6 := needle[:]
		n7 := needle[:]
		n8 := needle[:]
		go workerRange(r1, 0, per, mode, n1, flagN, flagI, o1, b1, e1, c1)
		go workerRange(r2, per, per*2, mode, n2, flagN, flagI, o2, b2, e2, c2)
		go workerRange(r3, per*2, per*3, mode, n3, flagN, flagI, o3, b3, e3, c3)
		go workerRange(r4, per*3, per*4, mode, n4, flagN, flagI, o4, b4, e4, c4)
		go workerRange(r5, per*4, per*5, mode, n5, flagN, flagI, o5, b5, e5, c5)
		go workerRange(r6, per*5, per*6, mode, n6, flagN, flagI, o6, b6, e6, c6)
		go workerRange(r7, per*6, per*7, mode, n7, flagN, flagI, o7, b7, e7, c7)
		go workerRange(r8, per*7, per*8, mode, n8, flagN, flagI, o8, b8, e8, c8)
		s1 := <-o1
		t1 := <-b1
		u1 := <-e1
		v1 := <-c1
		s2 := <-o2
		t2 := <-b2
		u2 := <-e2
		v2 := <-c2
		s3 := <-o3
		t3 := <-b3
		u3 := <-e3
		v3 := <-c3
		s4 := <-o4
		t4 := <-b4
		u4 := <-e4
		v4 := <-c4
		s5 := <-o5
		t5 := <-b5
		u5 := <-e5
		v5 := <-c5
		s6 := <-o6
		t6 := <-b6
		u6 := <-e6
		v6 := <-c6
		s7 := <-o7
		t7 := <-b7
		u7 := <-e7
		v7 := <-c7
		s8 := <-o8
		t8 := <-b8
		u8 := <-e8
		v8 := <-c8
		if len(u1) > 0 {
			os.Stderr.WriteString(u1)
		}
		if len(u2) > 0 {
			os.Stderr.WriteString(u2)
		}
		if len(u3) > 0 {
			os.Stderr.WriteString(u3)
		}
		if len(u4) > 0 {
			os.Stderr.WriteString(u4)
		}
		if len(u5) > 0 {
			os.Stderr.WriteString(u5)
		}
		if len(u6) > 0 {
			os.Stderr.WriteString(u6)
		}
		if len(u7) > 0 {
			os.Stderr.WriteString(u7)
		}
		if len(u8) > 0 {
			os.Stderr.WriteString(u8)
		}
		os.Stdout.WriteString(s1)
		os.Stdout.WriteString(s2)
		os.Stdout.WriteString(s3)
		os.Stdout.WriteString(s4)
		os.Stdout.WriteString(s5)
		os.Stdout.WriteString(s6)
		os.Stdout.WriteString(s7)
		os.Stdout.WriteString(s8)
		errFlag := 0
		if len(u1)+len(u2)+len(u3)+len(u4)+len(u5)+len(u6)+len(u7)+len(u8) > 0 {
			errFlag = 1
		}
		result = itoa(v1+v2+v3+v4+v5+v6+v7+v8) + "," + itoa(errFlag) + "\n" + t1 + t2 + t3 + t4 + t5 + t6 + t7 + t8
	}
	return result
}

func hdrCount(s string) int {
	n := 0
	i := 0
	for i < len(s) && s[i] != 44 {
		n = n*10 + int(s[i]) - 48
		i = i + 1
	}
	return n
}

func hdrErr(s string) bool {
	i := 0
	for i < len(s) && s[i] != 44 {
		i = i + 1
	}
	return i+1 < len(s) && s[i+1] == 49
}

func hdrBin(s string) string {
	i := 0
	for i < len(s) && s[i] != 10 {
		i = i + 1
	}
	if i+1 >= len(s) {
		return ""
	}
	return s[i+1:]
}


// parRoot: root files first (old gather order), then dir
// subtrees; each phase partitioned over 8 workers.
func parRoot(root string, nFiles int, nDirs int, needle string, flagN bool, flagI bool) int {
	total := 0
	hadError := false
	binBlock := ""
	if nFiles > 0 {
		r := root[:]
		n := needle[:]
		res := parPhase(r, nFiles, 0, n, flagN, flagI)
		total = total + hdrCount(res)
		if hdrErr(res) {
			hadError = true
		}
		binBlock = binBlock + hdrBin(res)
	}
	if nDirs > 0 {
		r := root[:]
		n := needle[:]
		res := parPhase(r, nDirs, 1, n, flagN, flagI)
		total = total + hdrCount(res)
		if hdrErr(res) {
			hadError = true
		}
		binBlock = binBlock + hdrBin(res)
	}
	if len(binBlock) > 0 {
		os.Stderr.WriteString(binBlock)
	}
	if hadError {
		return -total - 1
	}
	return total
}

// seqRoot: sequential -r over one dir root, fused
// scan-inline in gather order (root files sorted, then
// subtrees DFS sorted; root files/dirs come from the
// branch's single ReadDir). 58713 det29: gather-retain
// priced +11.1ms over fused on sci src (507 files,
// texts rescanned cold); no names/texts/binaries
// retention, binary messages deferred to a block after
// the walk so stderr order stays walk errors then
// binary (gather-first order). Returns count,
// negated-1 on walk error.
func seqRoot(rootFiles []string, rootDirs []string, needle string, flagN bool, flagI bool, nul string) int {
	count := 0
	hadError := false
	binBlock := ""
	fi := 0
	for fi < len(rootFiles) {
		path := rootFiles[fi]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			txt := string(data)
			r := scanSource(txt, needle, path, true, flagN, false, false, strings.Index(txt, nul) >= 0, flagI)
			if r < 0 {
				binBlock = binBlock + "Binary file " + path + " matches\n"
				count = count - r
			} else {
				count = count + r
			}
		}
		fi = fi + 1
	}
	di0 := 0
	for di0 < len(rootDirs) {
		stack := []string{}
		stack = append(stack, rootDirs[di0])
		stackTop := 1
		for stackTop > 0 {
			stackTop = stackTop - 1
			dir := stack[stackTop]
			entries, err := os.ReadDir(dir)
			if err != nil {
				errPath(dir, "Permission denied")
				hadError = true
			} else {
				prefix := dirPrefix(dir)
				subdirs := []string{}
				ei := 0
				for ei < len(entries) {
					if entries[ei].IsDir() {
						subdirs = append(subdirs, prefix+entries[ei].Name())
					} else {
						path := prefix + entries[ei].Name()
						data, ferr := os.ReadFile(path)
						if ferr == nil {
							txt := string(data)
							r := scanSource(txt, needle, path, true, flagN, false, false, strings.Index(txt, nul) >= 0, flagI)
							if r < 0 {
								binBlock = binBlock + "Binary file " + path + " matches\n"
								count = count - r
							} else {
								count = count + r
							}
						}
					}
					ei = ei + 1
				}
				di := len(subdirs)
				for di > 0 {
					di = di - 1
					if stackTop < len(stack) {
						stack[stackTop] = subdirs[di]
					} else {
						stack = append(stack, subdirs[di])
					}
					stackTop = stackTop + 1
				}
			}
		}
		di0 = di0 + 1
	}
	if len(binBlock) > 0 {
		os.Stderr.WriteString(binBlock)
	}
	if hadError {
		return -count - 1
	}
	return count
}



// 58811: parList/parCountFiles range-only clones
// (1x names total, not 8x full clones; 5000-shape
// paired 0.85-0.93x; sci 507-shape parallel still
// 1.27x worse, gate stays 2000; fused seqListRoot
// priced ~1.0x at low load, reverted).
// 58421 -l residual: det27 priced sci src -l at sagrep
// 26.0ms vs rg-j1 16.3 / rg-j8 11.9 / C seq-full 11.2
// (load 5.3); scan early-exit and print ~0, read floor
// dominates, sagrep overhead is gather-retain texts +
// per-file scanSource. Single-root -r -l (not -c):
// collect names in old gather order (root files sorted,
// then subtrees DFS sorted), retain no texts, partition
// the name list over 8 workers (ReadFile + Index, fold
// via ToLower), ordered name blocks; parallel only
// >=2000 files (sci 507-file shape priced parity-to-
// worse under load: collect+clone+contention vs seq
// fused; 5000-file shapes 0.57-0.69x). Walk errors print
// during collect, before stdout (gather-first order);
// collectList encodes hadError as a leading "" name
// (real paths are never empty), stripped by caller.
func collectList(rootFiles []string, rootDirs []string) []string {
	names := []string{}
	hadError := false
	fi := 0
	for fi < len(rootFiles) {
		names = append(names, rootFiles[fi])
		fi = fi + 1
	}
	di0 := 0
	for di0 < len(rootDirs) {
		stack := []string{}
		stack = append(stack, rootDirs[di0])
		stackTop := 1
		for stackTop > 0 {
			stackTop = stackTop - 1
			dir := stack[stackTop]
			entries, err := os.ReadDir(dir)
			if err != nil {
				errPath(dir, "Permission denied")
				hadError = true
			} else {
				prefix := dirPrefix(dir)
				subdirs := []string{}
				ei := 0
				for ei < len(entries) {
					if entries[ei].IsDir() {
						subdirs = append(subdirs, prefix+entries[ei].Name())
					} else {
						names = append(names, prefix+entries[ei].Name())
					}
					ei = ei + 1
				}
				di := len(subdirs)
				for di > 0 {
					di = di - 1
					if stackTop < len(stack) {
						stack[stackTop] = subdirs[di]
					} else {
						stack = append(stack, subdirs[di])
					}
					stackTop = stackTop + 1
				}
			}
		}
		di0 = di0 + 1
	}
	if hadError {
		out := []string{}
		out = append(out, "")
		oi := 0
		for oi < len(names) {
			out = append(out, names[oi])
			oi = oi + 1
		}
		return out
	}
	return names
}

func workerList(names []string, lo int, hi int, needle string, flagI bool, out chan string, cntOut chan int) {
	parts := []string{}
	count := 0
	ni := lo
	for ni < hi {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			text := string(data)
			search := text
			if flagI {
				search = strings.ToLower(text)
			}
			if strings.Index(search, needle) >= 0 {
				parts = append(parts, path+"\n")
				count = count + 1
			}
		}
		ni = ni + 1
	}
	out <- joinParts(parts)
	cntOut <- count
}


func parList(names []string, needle string, flagI bool) int {
	n := len(names)
	per := (n + 7) / 8
	total := 0
	{
		o1 := make(chan string)
		o2 := make(chan string)
		o3 := make(chan string)
		o4 := make(chan string)
		o5 := make(chan string)
		o6 := make(chan string)
		o7 := make(chan string)
		o8 := make(chan string)
		c1 := make(chan int)
		c2 := make(chan int)
		c3 := make(chan int)
		c4 := make(chan int)
		c5 := make(chan int)
		c6 := make(chan int)
		c7 := make(chan int)
		c8 := make(chan int)
		n1 := needle[:]
		n2 := needle[:]
		n3 := needle[:]
		n4 := needle[:]
		n5 := needle[:]
		n6 := needle[:]
		n7 := needle[:]
		n8 := needle[:]
		w1 := []string{}
		ci1 := 0
		for ci1 < per {
			w1 = append(w1, names[ci1])
			ci1 = ci1 + 1
		}
		w2 := []string{}
		ci2 := per
		for ci2 < per*2 {
			w2 = append(w2, names[ci2])
			ci2 = ci2 + 1
		}
		w3 := []string{}
		ci3 := per*2
		for ci3 < per*3 {
			w3 = append(w3, names[ci3])
			ci3 = ci3 + 1
		}
		w4 := []string{}
		ci4 := per*3
		for ci4 < per*4 {
			w4 = append(w4, names[ci4])
			ci4 = ci4 + 1
		}
		w5 := []string{}
		ci5 := per*4
		for ci5 < per*5 {
			w5 = append(w5, names[ci5])
			ci5 = ci5 + 1
		}
		w6 := []string{}
		ci6 := per*5
		for ci6 < per*6 {
			w6 = append(w6, names[ci6])
			ci6 = ci6 + 1
		}
		w7 := []string{}
		ci7 := per*6
		for ci7 < per*7 {
			w7 = append(w7, names[ci7])
			ci7 = ci7 + 1
		}
		w8 := []string{}
		ci8 := per*7
		for ci8 < n {
			w8 = append(w8, names[ci8])
			ci8 = ci8 + 1
		}
		go workerList(w1, 0, len(w1), n1, flagI, o1, c1)
		go workerList(w2, 0, len(w2), n2, flagI, o2, c2)
		go workerList(w3, 0, len(w3), n3, flagI, o3, c3)
		go workerList(w4, 0, len(w4), n4, flagI, o4, c4)
		go workerList(w5, 0, len(w5), n5, flagI, o5, c5)
		go workerList(w6, 0, len(w6), n6, flagI, o6, c6)
		go workerList(w7, 0, len(w7), n7, flagI, o7, c7)
		go workerList(w8, 0, len(w8), n8, flagI, o8, c8)
		s1 := <-o1
		v1 := <-c1
		s2 := <-o2
		v2 := <-c2
		s3 := <-o3
		v3 := <-c3
		s4 := <-o4
		v4 := <-c4
		s5 := <-o5
		v5 := <-c5
		s6 := <-o6
		v6 := <-c6
		s7 := <-o7
		v7 := <-c7
		s8 := <-o8
		v8 := <-c8
		total = v1 + v2 + v3 + v4 + v5 + v6 + v7 + v8
		os.Stdout.WriteString(s1)
		os.Stdout.WriteString(s2)
		os.Stdout.WriteString(s3)
		os.Stdout.WriteString(s4)
		os.Stdout.WriteString(s5)
		os.Stdout.WriteString(s6)
		os.Stdout.WriteString(s7)
		os.Stdout.WriteString(s8)
	}
	return total
}

func seqList(names []string, needle string, flagI bool) int {
	parts := []string{}
	count := 0
	ni := 0
	for ni < len(names) {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			text := string(data)
			search := text
			if flagI {
				search = strings.ToLower(text)
			}
			if strings.Index(search, needle) >= 0 {
				parts = append(parts, path+"\n")
				count = count + 1
			}
		}
		ni = ni + 1
	}
	os.Stdout.WriteString(joinParts(parts))
	return count
}

// listBranch: single-root -r -l. Returns hit count,
// negated-1 when an error occurred (parBranch encoding).
func listBranch(root string, needle string, flagI bool) int {
	kind := statKind(root)
	if kind == 0 {
		errPath(root, "No such file or directory")
		return -1
	}
	if kind == 1 || readDirOK(root) {
		entries, rerr := os.ReadDir(root)
		if rerr != nil {
			errPath(root, "Permission denied")
			return -1
		}
		rootFiles := []string{}
		rootDirs := []string{}
		prefix := dirPrefix(root)
		ei := 0
		for ei < len(entries) {
			if entries[ei].IsDir() {
				rootDirs = append(rootDirs, prefix+entries[ei].Name())
			} else {
				rootFiles = append(rootFiles, prefix+entries[ei].Name())
			}
			ei = ei + 1
		}
		names := collectList(rootFiles, rootDirs)
		hadError := false
		if len(names) > 0 && len(names[0]) == 0 {
			hadError = true
			rest := []string{}
			ri := 1
			for ri < len(names) {
				rest = append(rest, names[ri])
				ri = ri + 1
			}
			names = rest
		}
		count := 0
		if len(names) >= 2000 {
			count = parList(names, needle, flagI)
		} else {
			count = seqList(names, needle, flagI)
		}
		if hadError {
			return -count - 1
		}
		return count
	}
	data, ferr := os.ReadFile(root)
	if ferr != nil {
		errPath(root, "Permission denied")
		return -1
	}
	text := string(data)
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	if strings.Index(search, needle) >= 0 {
		os.Stdout.WriteString(root + "\n")
		return 1
	}
	return 0
}

// parBranch: single-root -r plain/-n/-i. Returns match
// count, negated-1 when an error occurred. Shape gate
// (same-window priced): parallel wins read-latency-bound
// many-subtree small-file roots (smalltree 0.52-0.71x)
// but loses dense-match flat/large-file roots (5000r
// 1.45-1.67x, sci-r 1.58-2.16x under load: generic
// block scan CPU + contention vs scanMulti writev);
// those keep seqRoot = old gather order, fed from this
// single ReadDir (second ReadDir of flat root = 1.13x).
func parBranch(root string, needle string, flagN bool, flagI bool, nul string) int {
	kind := statKind(root)
	if kind == 0 {
		errPath(root, "No such file or directory")
		return -1
	}
	if kind == 1 || readDirOK(root) {
		entries, rerr := os.ReadDir(root)
		if rerr != nil {
			errPath(root, "Permission denied")
			return -1
		}
		rootFiles := []string{}
		rootDirs := []string{}
		prefix := dirPrefix(root)
		ei := 0
		for ei < len(entries) {
			if entries[ei].IsDir() {
				rootDirs = append(rootDirs, prefix+entries[ei].Name())
			} else {
				rootFiles = append(rootFiles, prefix+entries[ei].Name())
			}
			ei = ei + 1
		}
		if len(rootDirs) >= 64 && len(rootFiles) <= len(rootDirs) {
			return parRoot(root, len(rootFiles), len(rootDirs), needle, flagN, flagI)
		}
		return seqRoot(rootFiles, rootDirs, needle, flagN, flagI, nul)
	}
	data, ferr := os.ReadFile(root)
	if ferr != nil {
		errPath(root, "Permission denied")
		return -1
	}
	txt := string(data)
	bin := strings.Index(txt, nul) >= 0
	r := scanSource(txt, needle, root, true, flagN, false, false, bin, flagI)
	if r < 0 {
		fmt.Fprintf(os.Stderr, "Binary file %s matches\n", root)
		r = -r
	}
	return r
}

// 58924 negative-grid: multi-root -r plain/-n/-i fused
// scan-inline in exact gather order (file roots argv
// order first, dir roots stack-reversed DFS, files
// before subdirs), no texts retention, binary messages
// deferred after walk (gather-first stderr order).
// Returns count, negated-1 on error.
func multiBranch(roots []string, needle string, flagN bool, flagI bool, nul string) int {
	count := 0
	hadError := false
	binBlock := ""
	stack := []string{}
	stackTop := 0
	fi := 0
	for fi < len(roots) {
		root := roots[fi]
		kind := statKind(root[:])
		if kind == 0 {
			errPath(root[:], "No such file or directory")
			hadError = true
		} else if kind == 1 {
			if stackTop < len(stack) {
				stack[stackTop] = root[:]
			} else {
				stack = append(stack, root[:])
			}
			stackTop = stackTop + 1
		} else if readDirOK(root[:]) {
			if stackTop < len(stack) {
				stack[stackTop] = root[:]
			} else {
				stack = append(stack, root[:])
			}
			stackTop = stackTop + 1
		} else {
			data, ferr := os.ReadFile(root[:])
			if ferr != nil {
				errPath(root[:], "Permission denied")
				hadError = true
			} else {
				txt := string(data)
				r := scanSource(txt, needle, root[:], true, flagN, false, false, strings.Index(txt, nul) >= 0, flagI)
				if r < 0 {
					binBlock = binBlock + "Binary file " + root[:] + " matches\n"
					count = count - r
				} else {
					count = count + r
				}
			}
		}
		fi = fi + 1
	}
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		entries, err := os.ReadDir(dir)
		if err != nil {
			errPath(dir, "Permission denied")
			hadError = true
		} else {
			prefix := dirPrefix(dir)
			subdirs := []string{}
			ei := 0
			for ei < len(entries) {
				if entries[ei].IsDir() {
					subdirs = append(subdirs, prefix+entries[ei].Name())
				} else {
					path := prefix + entries[ei].Name()
					data, ferr := os.ReadFile(path)
					if ferr == nil {
						txt := string(data)
						r := scanSource(txt, needle, path, true, flagN, false, false, strings.Index(txt, nul) >= 0, flagI)
						if r < 0 {
							binBlock = binBlock + "Binary file " + path + " matches\n"
							count = count - r
						} else {
							count = count + r
						}
					}
				}
				ei = ei + 1
			}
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
	if len(binBlock) > 0 {
		os.Stderr.WriteString(binBlock)
	}
	if hadError {
		return -count - 1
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

	// 58241 parallel -r branch (plain/-n/-i), single root
	// only: multi-root keeps the old gather path exactly
	// (file roots first, dir roots stack-reversed).
	if flagR && flagL && !flagC && len(fileIdxs) <= 1 {
		root := "."
		if len(fileIdxs) > 0 {
			root = args[fileIdxs[0]]
		}
		r := listBranch(root, needle, flagI)
		if r < 0 {
			os.Exit(2)
		}
		if r > 0 {
			os.Exit(0)
		}
		os.Exit(1)
	}
	if flagC && !flagL && !flagFiles && len(fileIdxs) <= 1 {
		os.Exit(countDispatch(args, fileIdxs, needle, flagI, flagR))
	}
	if flagR && !flagC && !flagL && len(fileIdxs) > 1 {
		roots := []string{}
		ri := 0
		for ri < len(fileIdxs) {
			roots = append(roots, args[fileIdxs[ri]])
			ri = ri + 1
		}
		r := multiBranch(roots, needle, flagN, flagI, nulNeedle)
		if r < 0 {
			os.Exit(2)
		}
		if r > 0 {
			os.Exit(0)
		}
		os.Exit(1)
	}
	if flagR && !flagC && !flagL && len(fileIdxs) <= 1 {
		root := "."
		if len(fileIdxs) > 0 {
			root = args[fileIdxs[0]]
		}
		r := parBranch(root, needle, flagN, flagI, nulNeedle)
		if r < 0 {
			os.Exit(2)
		}
		if r > 0 {
			os.Exit(0)
		}
		os.Exit(1)
	}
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

// 58596 -c threads: det28 priced -r -c at gather-retain +
// seq scan (tree 73.4ms vs rg-j8 22.4, 5000 83.8 vs 45.4,
// sci 26.4 vs 11.8) and single-file -c scan-bound over
// mmap (sagrep 62.2, C mm-seq 51.2, mm-par8 18.5; low
// 25.8 vs mm-par8 13.6). countLines dedups same-line
// matches by jumping past the matched line end.
func countLines(text string, needle string, flagI bool) int {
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
		count = count + 1
		m := pos + rel
		nl := strings.IndexByte(text[m:], 10)
		if nl < 0 {
			break
		}
		pos = m + nl + 1
	}
	return count
}

func workerCountFiles(names []string, lo int, hi int, needle string, flagI bool, out chan string, cntOut chan int) {
	parts := []string{}
	count := 0
	ni := lo
	for ni < hi {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			c := countLines(string(data), needle, flagI)
			parts = append(parts, path+":"+itoa(c)+"\n")
			count = count + c
		}
		ni = ni + 1
	}
	out <- joinParts(parts)
	cntOut <- count
}

func parCountFiles(names []string, needle string, flagI bool) int {
	n := len(names)
	per := (n + 7) / 8
	total := 0
	{
		o1 := make(chan string)
		o2 := make(chan string)
		o3 := make(chan string)
		o4 := make(chan string)
		o5 := make(chan string)
		o6 := make(chan string)
		o7 := make(chan string)
		o8 := make(chan string)
		c1 := make(chan int)
		c2 := make(chan int)
		c3 := make(chan int)
		c4 := make(chan int)
		c5 := make(chan int)
		c6 := make(chan int)
		c7 := make(chan int)
		c8 := make(chan int)
		n1 := needle[:]
		n2 := needle[:]
		n3 := needle[:]
		n4 := needle[:]
		n5 := needle[:]
		n6 := needle[:]
		n7 := needle[:]
		n8 := needle[:]
		w1 := []string{}
		ci1 := 0
		for ci1 < per {
			w1 = append(w1, names[ci1])
			ci1 = ci1 + 1
		}
		w2 := []string{}
		ci2 := per
		for ci2 < per*2 {
			w2 = append(w2, names[ci2])
			ci2 = ci2 + 1
		}
		w3 := []string{}
		ci3 := per*2
		for ci3 < per*3 {
			w3 = append(w3, names[ci3])
			ci3 = ci3 + 1
		}
		w4 := []string{}
		ci4 := per*3
		for ci4 < per*4 {
			w4 = append(w4, names[ci4])
			ci4 = ci4 + 1
		}
		w5 := []string{}
		ci5 := per*4
		for ci5 < per*5 {
			w5 = append(w5, names[ci5])
			ci5 = ci5 + 1
		}
		w6 := []string{}
		ci6 := per*5
		for ci6 < per*6 {
			w6 = append(w6, names[ci6])
			ci6 = ci6 + 1
		}
		w7 := []string{}
		ci7 := per*6
		for ci7 < per*7 {
			w7 = append(w7, names[ci7])
			ci7 = ci7 + 1
		}
		w8 := []string{}
		ci8 := per*7
		for ci8 < n {
			w8 = append(w8, names[ci8])
			ci8 = ci8 + 1
		}
		go workerCountFiles(w1, 0, len(w1), n1, flagI, o1, c1)
		go workerCountFiles(w2, 0, len(w2), n2, flagI, o2, c2)
		go workerCountFiles(w3, 0, len(w3), n3, flagI, o3, c3)
		go workerCountFiles(w4, 0, len(w4), n4, flagI, o4, c4)
		go workerCountFiles(w5, 0, len(w5), n5, flagI, o5, c5)
		go workerCountFiles(w6, 0, len(w6), n6, flagI, o6, c6)
		go workerCountFiles(w7, 0, len(w7), n7, flagI, o7, c7)
		go workerCountFiles(w8, 0, len(w8), n8, flagI, o8, c8)
		s1 := <-o1
		v1 := <-c1
		s2 := <-o2
		v2 := <-c2
		s3 := <-o3
		v3 := <-c3
		s4 := <-o4
		v4 := <-c4
		s5 := <-o5
		v5 := <-c5
		s6 := <-o6
		v6 := <-c6
		s7 := <-o7
		v7 := <-c7
		s8 := <-o8
		v8 := <-c8
		total = v1 + v2 + v3 + v4 + v5 + v6 + v7 + v8
		os.Stdout.WriteString(s1)
		os.Stdout.WriteString(s2)
		os.Stdout.WriteString(s3)
		os.Stdout.WriteString(s4)
		os.Stdout.WriteString(s5)
		os.Stdout.WriteString(s6)
		os.Stdout.WriteString(s7)
		os.Stdout.WriteString(s8)
	}
	return total
}

func seqCountFiles(names []string, needle string, flagI bool) int {
	parts := []string{}
	count := 0
	ni := 0
	for ni < len(names) {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			c := countLines(string(data), needle, flagI)
			parts = append(parts, path+":"+itoa(c)+"\n")
			count = count + c
		}
		ni = ni + 1
	}
	os.Stdout.WriteString(joinParts(parts))
	return count
}

// countBranch: single-root -r -c (not -l). Returns total
// match count, negated-1 when an error occurred.
func countBranch(root string, needle string, flagI bool) int {
	kind := statKind(root)
	if kind == 0 {
		errPath(root, "No such file or directory")
		return -1
	}
	if kind == 1 || readDirOK(root) {
		entries, rerr := os.ReadDir(root)
		if rerr != nil {
			errPath(root, "Permission denied")
			return -1
		}
		rootFiles := []string{}
		rootDirs := []string{}
		prefix := dirPrefix(root)
		ei := 0
		for ei < len(entries) {
			if entries[ei].IsDir() {
				rootDirs = append(rootDirs, prefix+entries[ei].Name())
			} else {
				rootFiles = append(rootFiles, prefix+entries[ei].Name())
			}
			ei = ei + 1
		}
		names := collectList(rootFiles, rootDirs)
		hadError := false
		if len(names) > 0 && len(names[0]) == 0 {
			hadError = true
			rest := []string{}
			ri := 1
			for ri < len(names) {
				rest = append(rest, names[ri])
				ri = ri + 1
			}
			names = rest
		}
		count := 0
		if len(names) >= 2000 {
			count = parCountFiles(names, needle, flagI)
		} else {
			count = seqCountFiles(names, needle, flagI)
		}
		if hadError {
			return -count - 1
		}
		return count
	}
	data, ferr := os.ReadFile(root)
	if ferr != nil {
		errPath(root, "Permission denied")
		return -1
	}
	c := countLines(string(data), needle, flagI)
	os.Stdout.WriteString(root + ":" + itoa(c) + "\n")
	return c
}

func workerCountText(text string, needle string, flagI bool, cntOut chan int) {
	cntOut <- countLines(text, needle, flagI)
}

// parCountText: 8 line-aligned chunk workers over one
// large text (mmap-backed for files). Bounds snap forward
// to just past the next newline, so no line is split.
func parCountText(text string, needle string, flagI bool) int {
	n := len(text)
	b1 := 0
	b2 := n / 8
	b3 := n / 4
	b4 := n * 3 / 8
	b5 := n / 2
	b6 := n * 5 / 8
	b7 := n * 3 / 4
	b8 := n * 7 / 8
	nl2 := strings.IndexByte(text[b2:], 10)
	if nl2 >= 0 {
		b2 = b2 + nl2 + 1
	} else {
		b2 = n
	}
	nl3 := strings.IndexByte(text[b3:], 10)
	if nl3 >= 0 {
		b3 = b3 + nl3 + 1
	} else {
		b3 = n
	}
	nl4 := strings.IndexByte(text[b4:], 10)
	if nl4 >= 0 {
		b4 = b4 + nl4 + 1
	} else {
		b4 = n
	}
	nl5 := strings.IndexByte(text[b5:], 10)
	if nl5 >= 0 {
		b5 = b5 + nl5 + 1
	} else {
		b5 = n
	}
	nl6 := strings.IndexByte(text[b6:], 10)
	if nl6 >= 0 {
		b6 = b6 + nl6 + 1
	} else {
		b6 = n
	}
	nl7 := strings.IndexByte(text[b7:], 10)
	if nl7 >= 0 {
		b7 = b7 + nl7 + 1
	} else {
		b7 = n
	}
	nl8 := strings.IndexByte(text[b8:], 10)
	if nl8 >= 0 {
		b8 = b8 + nl8 + 1
	} else {
		b8 = n
	}
	if b3 < b2 {
		b3 = b2
	}
	if b4 < b3 {
		b4 = b3
	}
	if b5 < b4 {
		b5 = b4
	}
	if b6 < b5 {
		b6 = b5
	}
	if b7 < b6 {
		b7 = b6
	}
	if b8 < b7 {
		b8 = b7
	}
	total := 0
	{
		c1 := make(chan int)
		c2 := make(chan int)
		c3 := make(chan int)
		c4 := make(chan int)
		c5 := make(chan int)
		c6 := make(chan int)
		c7 := make(chan int)
		c8 := make(chan int)
		t1 := text[b1:b2]
		t2 := text[b2:b3]
		t3 := text[b3:b4]
		t4 := text[b4:b5]
		t5 := text[b5:b6]
		t6 := text[b6:b7]
		t7 := text[b7:b8]
		t8 := text[b8:n]
		n1 := needle[:]
		n2 := needle[:]
		n3 := needle[:]
		n4 := needle[:]
		n5 := needle[:]
		n6 := needle[:]
		n7 := needle[:]
		n8 := needle[:]
		go workerCountText(t1, n1, flagI, c1)
		go workerCountText(t2, n2, flagI, c2)
		go workerCountText(t3, n3, flagI, c3)
		go workerCountText(t4, n4, flagI, c4)
		go workerCountText(t5, n5, flagI, c5)
		go workerCountText(t6, n6, flagI, c6)
		go workerCountText(t7, n7, flagI, c7)
		go workerCountText(t8, n8, flagI, c8)
		v1 := <-c1
		v2 := <-c2
		v3 := <-c3
		v4 := <-c4
		v5 := <-c5
		v6 := <-c6
		v7 := <-c7
		v8 := <-c8
		total = v1 + v2 + v3 + v4 + v5 + v6 + v7 + v8
	}
	return total
}

// countSingle: single-source -c (one file or stdin).
// Returns match count, -1 on error (message printed).
func countSingle(name string, needle string, flagI bool) int {
	text := os.Args[0]
	if len(name) == 0 || name == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return -1
		}
		text = string(data)
	} else {
		kind := statKind(name)
		if kind == 0 {
			errPath(name, "No such file or directory")
			return -1
		}
		if kind == 1 {
			errPath(name, "Is a directory")
			return -1
		}
		data, ferr := os.ReadFile(name)
		if ferr != nil {
			if readDirOK(name) {
				errPath(name, "Is a directory")
			} else {
				errPath(name, "Permission denied")
			}
			return -1
		}
		text = string(data)
	}
	count := 0
	if len(text) >= 4194304 {
		count = parCountText(text, needle, flagI)
	} else {
		count = countLines(text, needle, flagI)
	}
	os.Stdout.WriteString(itoa(count) + "\n")
	return count
}

// countDispatch: -c branches (helper keeps main under
// the fn-size guard). Returns the process exit code.
func countDispatch(args []string, fileIdxs []int, needle string, flagI bool, flagR bool) int {
	r := 0
	if flagR {
		root := "."
		if len(fileIdxs) > 0 {
			root = args[fileIdxs[0]]
		}
		r = countBranch(root, needle, flagI)
	} else {
		name := ""
		if len(fileIdxs) > 0 {
			name = args[fileIdxs[0]]
		}
		r = countSingle(name, needle, flagI)
	}
	if r < 0 {
		return 2
	}
	if r > 0 {
		return 0
	}
	return 1
}

