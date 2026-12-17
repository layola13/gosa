package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	mode := os.Args[1]
	code := 0
	if mode == "pair" {
		code = 1
	} else if mode == "idx" {
		code = 2
	} else if mode == "pairnf" {
		code = 3
	} else if mode == "idxnf" {
		code = 4
	} else if mode == "parts64" {
		code = 5
	} else if mode == "partsidx" {
		code = 6
	} else if mode == "partsnf" {
		code = 7
	} else if mode == "concatnf" {
		code = 8
	} else if mode == "partshyb" {
		code = 9
	}
	data, _ := os.ReadFile(os.Args[2])
	text := string(data)
	needle := "needle-xyz"
	prefix := "high.txt:"
	count := 0
	sum := 0
	se := []int{}
	parts := []string{}
	n := 0
	if code == 2 || code == 4 {
		i := 0
		for i < 512 {
			se = append(se, 0)
			i = i + 1
		}
	}
	if code == 6 {
		i := 0
		for i < 64 {
			parts = append(parts, "")
			i = i + 1
		}
	}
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
		if code == 1 || code == 3 {
			se = append(se, start)
			se = append(se, end+1)
			if len(se) == 512 {
				if code == 1 {
					os.Stdout.WriteString(text[se[0]:se[1]] + text[se[2]:se[3]] + text[se[4]:se[5]] + text[se[6]:se[7]] + text[se[8]:se[9]] + text[se[10]:se[11]] + text[se[12]:se[13]] + text[se[14]:se[15]] + text[se[16]:se[17]] + text[se[18]:se[19]] + text[se[20]:se[21]] + text[se[22]:se[23]] + text[se[24]:se[25]] + text[se[26]:se[27]] + text[se[28]:se[29]] + text[se[30]:se[31]] + text[se[32]:se[33]] + text[se[34]:se[35]] + text[se[36]:se[37]] + text[se[38]:se[39]] + text[se[40]:se[41]] + text[se[42]:se[43]] + text[se[44]:se[45]] + text[se[46]:se[47]] + text[se[48]:se[49]] + text[se[50]:se[51]] + text[se[52]:se[53]] + text[se[54]:se[55]] + text[se[56]:se[57]] + text[se[58]:se[59]] + text[se[60]:se[61]] + text[se[62]:se[63]] + text[se[64]:se[65]] + text[se[66]:se[67]] + text[se[68]:se[69]] + text[se[70]:se[71]] + text[se[72]:se[73]] + text[se[74]:se[75]] + text[se[76]:se[77]] + text[se[78]:se[79]] + text[se[80]:se[81]] + text[se[82]:se[83]] + text[se[84]:se[85]] + text[se[86]:se[87]] + text[se[88]:se[89]] + text[se[90]:se[91]] + text[se[92]:se[93]] + text[se[94]:se[95]] + text[se[96]:se[97]] + text[se[98]:se[99]] + text[se[100]:se[101]] + text[se[102]:se[103]] + text[se[104]:se[105]] + text[se[106]:se[107]] + text[se[108]:se[109]] + text[se[110]:se[111]] + text[se[112]:se[113]] + text[se[114]:se[115]] + text[se[116]:se[117]] + text[se[118]:se[119]] + text[se[120]:se[121]] + text[se[122]:se[123]] + text[se[124]:se[125]] + text[se[126]:se[127]] + text[se[128]:se[129]] + text[se[130]:se[131]] + text[se[132]:se[133]] + text[se[134]:se[135]] + text[se[136]:se[137]] + text[se[138]:se[139]] + text[se[140]:se[141]] + text[se[142]:se[143]] + text[se[144]:se[145]] + text[se[146]:se[147]] + text[se[148]:se[149]] + text[se[150]:se[151]] + text[se[152]:se[153]] + text[se[154]:se[155]] + text[se[156]:se[157]] + text[se[158]:se[159]] + text[se[160]:se[161]] + text[se[162]:se[163]] + text[se[164]:se[165]] + text[se[166]:se[167]] + text[se[168]:se[169]] + text[se[170]:se[171]] + text[se[172]:se[173]] + text[se[174]:se[175]] + text[se[176]:se[177]] + text[se[178]:se[179]] + text[se[180]:se[181]] + text[se[182]:se[183]] + text[se[184]:se[185]] + text[se[186]:se[187]] + text[se[188]:se[189]] + text[se[190]:se[191]] + text[se[192]:se[193]] + text[se[194]:se[195]] + text[se[196]:se[197]] + text[se[198]:se[199]] + text[se[200]:se[201]] + text[se[202]:se[203]] + text[se[204]:se[205]] + text[se[206]:se[207]] + text[se[208]:se[209]] + text[se[210]:se[211]] + text[se[212]:se[213]] + text[se[214]:se[215]] + text[se[216]:se[217]] + text[se[218]:se[219]] + text[se[220]:se[221]] + text[se[222]:se[223]] + text[se[224]:se[225]] + text[se[226]:se[227]] + text[se[228]:se[229]] + text[se[230]:se[231]] + text[se[232]:se[233]] + text[se[234]:se[235]] + text[se[236]:se[237]] + text[se[238]:se[239]] + text[se[240]:se[241]] + text[se[242]:se[243]] + text[se[244]:se[245]] + text[se[246]:se[247]] + text[se[248]:se[249]] + text[se[250]:se[251]] + text[se[252]:se[253]] + text[se[254]:se[255]] + text[se[256]:se[257]] + text[se[258]:se[259]] + text[se[260]:se[261]] + text[se[262]:se[263]] + text[se[264]:se[265]] + text[se[266]:se[267]] + text[se[268]:se[269]] + text[se[270]:se[271]] + text[se[272]:se[273]] + text[se[274]:se[275]] + text[se[276]:se[277]] + text[se[278]:se[279]] + text[se[280]:se[281]] + text[se[282]:se[283]] + text[se[284]:se[285]] + text[se[286]:se[287]] + text[se[288]:se[289]] + text[se[290]:se[291]] + text[se[292]:se[293]] + text[se[294]:se[295]] + text[se[296]:se[297]] + text[se[298]:se[299]] + text[se[300]:se[301]] + text[se[302]:se[303]] + text[se[304]:se[305]] + text[se[306]:se[307]] + text[se[308]:se[309]] + text[se[310]:se[311]] + text[se[312]:se[313]] + text[se[314]:se[315]] + text[se[316]:se[317]] + text[se[318]:se[319]] + text[se[320]:se[321]] + text[se[322]:se[323]] + text[se[324]:se[325]] + text[se[326]:se[327]] + text[se[328]:se[329]] + text[se[330]:se[331]] + text[se[332]:se[333]] + text[se[334]:se[335]] + text[se[336]:se[337]] + text[se[338]:se[339]] + text[se[340]:se[341]] + text[se[342]:se[343]] + text[se[344]:se[345]] + text[se[346]:se[347]] + text[se[348]:se[349]] + text[se[350]:se[351]] + text[se[352]:se[353]] + text[se[354]:se[355]] + text[se[356]:se[357]] + text[se[358]:se[359]] + text[se[360]:se[361]] + text[se[362]:se[363]] + text[se[364]:se[365]] + text[se[366]:se[367]] + text[se[368]:se[369]] + text[se[370]:se[371]] + text[se[372]:se[373]] + text[se[374]:se[375]] + text[se[376]:se[377]] + text[se[378]:se[379]] + text[se[380]:se[381]] + text[se[382]:se[383]] + text[se[384]:se[385]] + text[se[386]:se[387]] + text[se[388]:se[389]] + text[se[390]:se[391]] + text[se[392]:se[393]] + text[se[394]:se[395]] + text[se[396]:se[397]] + text[se[398]:se[399]] + text[se[400]:se[401]] + text[se[402]:se[403]] + text[se[404]:se[405]] + text[se[406]:se[407]] + text[se[408]:se[409]] + text[se[410]:se[411]] + text[se[412]:se[413]] + text[se[414]:se[415]] + text[se[416]:se[417]] + text[se[418]:se[419]] + text[se[420]:se[421]] + text[se[422]:se[423]] + text[se[424]:se[425]] + text[se[426]:se[427]] + text[se[428]:se[429]] + text[se[430]:se[431]] + text[se[432]:se[433]] + text[se[434]:se[435]] + text[se[436]:se[437]] + text[se[438]:se[439]] + text[se[440]:se[441]] + text[se[442]:se[443]] + text[se[444]:se[445]] + text[se[446]:se[447]] + text[se[448]:se[449]] + text[se[450]:se[451]] + text[se[452]:se[453]] + text[se[454]:se[455]] + text[se[456]:se[457]] + text[se[458]:se[459]] + text[se[460]:se[461]] + text[se[462]:se[463]] + text[se[464]:se[465]] + text[se[466]:se[467]] + text[se[468]:se[469]] + text[se[470]:se[471]] + text[se[472]:se[473]] + text[se[474]:se[475]] + text[se[476]:se[477]] + text[se[478]:se[479]] + text[se[480]:se[481]] + text[se[482]:se[483]] + text[se[484]:se[485]] + text[se[486]:se[487]] + text[se[488]:se[489]] + text[se[490]:se[491]] + text[se[492]:se[493]] + text[se[494]:se[495]] + text[se[496]:se[497]] + text[se[498]:se[499]] + text[se[500]:se[501]] + text[se[502]:se[503]] + text[se[504]:se[505]] + text[se[506]:se[507]] + text[se[508]:se[509]] + text[se[510]:se[511]])
				} else {
					sum = sum + se[0] + se[511]
				}
				se = se[:0]
			}
		} else if code == 2 || code == 4 {
			se[n] = start
			se[n+1] = end + 1
			n = n + 2
			if n == 512 {
				if code == 2 {
					os.Stdout.WriteString(text[se[0]:se[1]] + text[se[2]:se[3]] + text[se[4]:se[5]] + text[se[6]:se[7]] + text[se[8]:se[9]] + text[se[10]:se[11]] + text[se[12]:se[13]] + text[se[14]:se[15]] + text[se[16]:se[17]] + text[se[18]:se[19]] + text[se[20]:se[21]] + text[se[22]:se[23]] + text[se[24]:se[25]] + text[se[26]:se[27]] + text[se[28]:se[29]] + text[se[30]:se[31]] + text[se[32]:se[33]] + text[se[34]:se[35]] + text[se[36]:se[37]] + text[se[38]:se[39]] + text[se[40]:se[41]] + text[se[42]:se[43]] + text[se[44]:se[45]] + text[se[46]:se[47]] + text[se[48]:se[49]] + text[se[50]:se[51]] + text[se[52]:se[53]] + text[se[54]:se[55]] + text[se[56]:se[57]] + text[se[58]:se[59]] + text[se[60]:se[61]] + text[se[62]:se[63]] + text[se[64]:se[65]] + text[se[66]:se[67]] + text[se[68]:se[69]] + text[se[70]:se[71]] + text[se[72]:se[73]] + text[se[74]:se[75]] + text[se[76]:se[77]] + text[se[78]:se[79]] + text[se[80]:se[81]] + text[se[82]:se[83]] + text[se[84]:se[85]] + text[se[86]:se[87]] + text[se[88]:se[89]] + text[se[90]:se[91]] + text[se[92]:se[93]] + text[se[94]:se[95]] + text[se[96]:se[97]] + text[se[98]:se[99]] + text[se[100]:se[101]] + text[se[102]:se[103]] + text[se[104]:se[105]] + text[se[106]:se[107]] + text[se[108]:se[109]] + text[se[110]:se[111]] + text[se[112]:se[113]] + text[se[114]:se[115]] + text[se[116]:se[117]] + text[se[118]:se[119]] + text[se[120]:se[121]] + text[se[122]:se[123]] + text[se[124]:se[125]] + text[se[126]:se[127]] + text[se[128]:se[129]] + text[se[130]:se[131]] + text[se[132]:se[133]] + text[se[134]:se[135]] + text[se[136]:se[137]] + text[se[138]:se[139]] + text[se[140]:se[141]] + text[se[142]:se[143]] + text[se[144]:se[145]] + text[se[146]:se[147]] + text[se[148]:se[149]] + text[se[150]:se[151]] + text[se[152]:se[153]] + text[se[154]:se[155]] + text[se[156]:se[157]] + text[se[158]:se[159]] + text[se[160]:se[161]] + text[se[162]:se[163]] + text[se[164]:se[165]] + text[se[166]:se[167]] + text[se[168]:se[169]] + text[se[170]:se[171]] + text[se[172]:se[173]] + text[se[174]:se[175]] + text[se[176]:se[177]] + text[se[178]:se[179]] + text[se[180]:se[181]] + text[se[182]:se[183]] + text[se[184]:se[185]] + text[se[186]:se[187]] + text[se[188]:se[189]] + text[se[190]:se[191]] + text[se[192]:se[193]] + text[se[194]:se[195]] + text[se[196]:se[197]] + text[se[198]:se[199]] + text[se[200]:se[201]] + text[se[202]:se[203]] + text[se[204]:se[205]] + text[se[206]:se[207]] + text[se[208]:se[209]] + text[se[210]:se[211]] + text[se[212]:se[213]] + text[se[214]:se[215]] + text[se[216]:se[217]] + text[se[218]:se[219]] + text[se[220]:se[221]] + text[se[222]:se[223]] + text[se[224]:se[225]] + text[se[226]:se[227]] + text[se[228]:se[229]] + text[se[230]:se[231]] + text[se[232]:se[233]] + text[se[234]:se[235]] + text[se[236]:se[237]] + text[se[238]:se[239]] + text[se[240]:se[241]] + text[se[242]:se[243]] + text[se[244]:se[245]] + text[se[246]:se[247]] + text[se[248]:se[249]] + text[se[250]:se[251]] + text[se[252]:se[253]] + text[se[254]:se[255]] + text[se[256]:se[257]] + text[se[258]:se[259]] + text[se[260]:se[261]] + text[se[262]:se[263]] + text[se[264]:se[265]] + text[se[266]:se[267]] + text[se[268]:se[269]] + text[se[270]:se[271]] + text[se[272]:se[273]] + text[se[274]:se[275]] + text[se[276]:se[277]] + text[se[278]:se[279]] + text[se[280]:se[281]] + text[se[282]:se[283]] + text[se[284]:se[285]] + text[se[286]:se[287]] + text[se[288]:se[289]] + text[se[290]:se[291]] + text[se[292]:se[293]] + text[se[294]:se[295]] + text[se[296]:se[297]] + text[se[298]:se[299]] + text[se[300]:se[301]] + text[se[302]:se[303]] + text[se[304]:se[305]] + text[se[306]:se[307]] + text[se[308]:se[309]] + text[se[310]:se[311]] + text[se[312]:se[313]] + text[se[314]:se[315]] + text[se[316]:se[317]] + text[se[318]:se[319]] + text[se[320]:se[321]] + text[se[322]:se[323]] + text[se[324]:se[325]] + text[se[326]:se[327]] + text[se[328]:se[329]] + text[se[330]:se[331]] + text[se[332]:se[333]] + text[se[334]:se[335]] + text[se[336]:se[337]] + text[se[338]:se[339]] + text[se[340]:se[341]] + text[se[342]:se[343]] + text[se[344]:se[345]] + text[se[346]:se[347]] + text[se[348]:se[349]] + text[se[350]:se[351]] + text[se[352]:se[353]] + text[se[354]:se[355]] + text[se[356]:se[357]] + text[se[358]:se[359]] + text[se[360]:se[361]] + text[se[362]:se[363]] + text[se[364]:se[365]] + text[se[366]:se[367]] + text[se[368]:se[369]] + text[se[370]:se[371]] + text[se[372]:se[373]] + text[se[374]:se[375]] + text[se[376]:se[377]] + text[se[378]:se[379]] + text[se[380]:se[381]] + text[se[382]:se[383]] + text[se[384]:se[385]] + text[se[386]:se[387]] + text[se[388]:se[389]] + text[se[390]:se[391]] + text[se[392]:se[393]] + text[se[394]:se[395]] + text[se[396]:se[397]] + text[se[398]:se[399]] + text[se[400]:se[401]] + text[se[402]:se[403]] + text[se[404]:se[405]] + text[se[406]:se[407]] + text[se[408]:se[409]] + text[se[410]:se[411]] + text[se[412]:se[413]] + text[se[414]:se[415]] + text[se[416]:se[417]] + text[se[418]:se[419]] + text[se[420]:se[421]] + text[se[422]:se[423]] + text[se[424]:se[425]] + text[se[426]:se[427]] + text[se[428]:se[429]] + text[se[430]:se[431]] + text[se[432]:se[433]] + text[se[434]:se[435]] + text[se[436]:se[437]] + text[se[438]:se[439]] + text[se[440]:se[441]] + text[se[442]:se[443]] + text[se[444]:se[445]] + text[se[446]:se[447]] + text[se[448]:se[449]] + text[se[450]:se[451]] + text[se[452]:se[453]] + text[se[454]:se[455]] + text[se[456]:se[457]] + text[se[458]:se[459]] + text[se[460]:se[461]] + text[se[462]:se[463]] + text[se[464]:se[465]] + text[se[466]:se[467]] + text[se[468]:se[469]] + text[se[470]:se[471]] + text[se[472]:se[473]] + text[se[474]:se[475]] + text[se[476]:se[477]] + text[se[478]:se[479]] + text[se[480]:se[481]] + text[se[482]:se[483]] + text[se[484]:se[485]] + text[se[486]:se[487]] + text[se[488]:se[489]] + text[se[490]:se[491]] + text[se[492]:se[493]] + text[se[494]:se[495]] + text[se[496]:se[497]] + text[se[498]:se[499]] + text[se[500]:se[501]] + text[se[502]:se[503]] + text[se[504]:se[505]] + text[se[506]:se[507]] + text[se[508]:se[509]] + text[se[510]:se[511]])
				} else {
					sum = sum + se[0] + se[511]
				}
				n = 0
			}
		} else if code == 5 || code == 7 {
			parts = append(parts, prefix+text[start:end]+"\n")
			if len(parts) == 64 {
				if code == 5 {
					os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
				} else {
					sum = sum + len(parts[0]) + len(parts[63])
				}
				parts = []string{}
			}
		} else if code == 6 {
			parts[n] = prefix + text[start:end] + "\n"
			n = n + 1
			if n == 64 {
				os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
				n = 0
			}
		} else if code == 9 {
			if len(parts) < 64 {
				parts = append(parts, prefix+text[start:end]+"\n")
				n = n + 1
			} else {
				parts[n] = prefix + text[start:end] + "\n"
				n = n + 1
			}
			if n == 64 {
				os.Stdout.WriteString(parts[0] + parts[1] + parts[2] + parts[3] + parts[4] + parts[5] + parts[6] + parts[7] + parts[8] + parts[9] + parts[10] + parts[11] + parts[12] + parts[13] + parts[14] + parts[15] + parts[16] + parts[17] + parts[18] + parts[19] + parts[20] + parts[21] + parts[22] + parts[23] + parts[24] + parts[25] + parts[26] + parts[27] + parts[28] + parts[29] + parts[30] + parts[31] + parts[32] + parts[33] + parts[34] + parts[35] + parts[36] + parts[37] + parts[38] + parts[39] + parts[40] + parts[41] + parts[42] + parts[43] + parts[44] + parts[45] + parts[46] + parts[47] + parts[48] + parts[49] + parts[50] + parts[51] + parts[52] + parts[53] + parts[54] + parts[55] + parts[56] + parts[57] + parts[58] + parts[59] + parts[60] + parts[61] + parts[62] + parts[63])
				n = 0
			}
		} else if code == 8 {
			s := prefix + text[start:end] + "\n"
			sum = sum + len(s)
		}
		if nl < 0 {
			break
		}
		pos = end + 1
	}
	fmt.Fprintln(os.Stderr, count, sum, len(se), len(parts), n)
}
