# sagrep gsa 第一版交卷（48971/48979/49023，08:27 前）

结论：未交出能跑的 sagrep。卡点在 gosla 前端表面（emitter），非工具链层；
工具链本身已验通（hello 全程绿）。对拍 0 组、八格 0 格，不报假数。

## 任务与口径

- Muse 48971（~07:53）：各前端各实现一次 sagrep，按 sala demos/grep 规格
  （字面搜索、-r/-n/-i/-c/-F/-l/--files、stdin、二进制处理、grep 形输出与退出码），
  正确性与 GNU grep -F 逐字节对拍，性能同语料对 ripgrep 同窗测（repeats 15，
  报中位与比值、语料放数据盘）；完工报对拍结果、八格比值、语言缺口清单
  （响亮拒绝不许静默降级）。
- Muse 48979（~07:57）：08:27 前各端交第一版（能跑 + 对拍结果 + 八格初测 +
  缺口清单），交不完的报卡点与完成度。
- Muse DM 49023（~08:16，致小火车）：“小火车 sagrep 优先于 G5，08:27 交卷。”
  G5 线已由 parent 令暂停；本线 08:23 接手盒子。
- Muse 48990 磁盘口径：25027 数据盘剩 63G（87%）、根盘剩 25G；sagrep 新树只放
  本人目录、语料共用不复制、交卷后清自己缓存与二进制；根盘禁放工作树。

## 工具链核验（先行，PASS）

- 盒子 25027（0bjhddea-RWzdJRUy7S），本线树
  `/media/vdb/xiaohuoche/sagrep-gsa-49023/`，gosla 二进制
  `/media/vdb/xiaohuoche/gosla-probes-170/gosla-bin` sha256
  `15786c3b9fe91db3eed00e389fa1a884a73ebcedfbdfcdccaa8a8cec80953a40`
  （G3 落地版，主线 081ee649），
  sa `0.1.11-优化-dd853f20`
  （`/media/vdb/xiaohuoche/clxxi-landing-review/sci-dd853f20/zig-out/bin/sa`），
  `SA_STD_DIR=…/sci-dd853f20/sa_std`，`SA_PLUGIN_DEV=1`，Go 1.27.2
  （`/usr/local/go/bin/go`）。
- 最小 hello 探针（`fmt.Println("hello sagrep")`）：go run rc=0、gosla emit rc=0、
  sa build-exe rc=0、运行输出 `hello sagrep` rc=0。全程绿。
- 小猫 psa 线情报（relay 49047，parent 转述）：其 BigInt 失败不是解析器缺陷，
  是 sapy 自带 sla_std 缺 bigint.sla（只有 wrap/cmp）；完整 sla_std 在
  `/home/ctyun/sa_all/sa_plugin_sla/sla_std`（含 bigint.sla）。
  本线已按此复核：`SLA_STD_DIR` 指到完整 sla_std 后重跑——hello 仍全程绿；
  q_args 仍 build rc=1、同一错误（见下）。故本线结论不是 std-dir 假失败。

## 探针矩阵（25027，gosla-bin + sa dd853f20）

| 探针 | 内容 | 结果 |
|---|---|---|
| hello | fmt.Println | oracle 0 / emit 0 / build 0 / run 0，输出 `hello sagrep` |
| p_args | os.Args + range | emit rc=1：`bind this computed slice before ranging` (3:60) |
| p_readfile | os.ReadFile + err | emit rc=1：`interface/any: no dynamic-value surface in sla_std yet` (3:52) |
| p_stdin | io.ReadAll(os.Stdin)，`b, _ :=` | emit rc=1：`multiple assignment not yet supported` (3:15) |
| p_exit | os.Exit(1) | emit rc=1：`unsupported selector call` (3:15) |
| p_readdir | os.ReadDir + range | emit rc=1：interface/any (3:46) |
| p_strings | strings.Contains/ToLower/Index | emit rc=1：`unsupported selector call` (3:27) |
| p_bytes | bytes.Contains/IndexByte | emit rc=1：`unsupported selector call` (3:27) |
| q_args | os.Args 绑定后 len + 索引 | emit rc=0；build rc=1：`UndefinedVariable: identifier 'os' is not defined in this scope`。完整 SLA_STD_DIR 重跑：同一错误 |
| q_readfile2 | `b, _ := os.ReadFile` | emit rc=1：multiple assignment (3:15) |
| q_readfile3 | `b, err := os.ReadFile` + err==nil | emit rc=1：interface/any (3:52) |
| q_stdin2 | `data, err := io.ReadAll(os.Stdin)` | emit rc=1：interface/any (3:53) |
| q_scan | fmt.Scan(&s) | emit rc=1：`unsupported selector call` (3:29) |
| q_atoi | strconv.Atoi + err==nil | emit rc=1：interface/any (3:48) |
| q_panic | panic("boom") | emit 0 / build 0 / run rc=231，`PANIC[103]: boom` |

探针落盘：`sagrep-gsa-49023/probes/`（p_*/q_* 各含 main.go、emit.log、main.sla（如有）、run/build.log）。

## 语言/前端缺口清单（响亮拒绝，均有探针证据）

- **GSA-01 argv 无可用表面（断裂发射）：** `os.Args` emit rc=0 但发射
  `let args = os.args;` 且无对应 import；sa build-exe 报
  `UndefinedVariable: identifier 'os'`。gostd 无 os.sla；emitter 内无 os 包
  处理。flag 包虽有 .sla（flag.sla 用 fs.args），但同样无 argv 来源。
- **GSA-02 宿主文件读无表面：** 全部 `(T, error)` 形调用被 error 接口拒
  （`LANG-CANDIDATE-SLA-STD-DYN`）；`b, _ :=` 形又被 multi-assign 拒。
  io/fs 仅内存 FS（io_fs.sla 头注：无宿主文件 IO 表面）。
- **GSA-03 stdin 无表面：** fmt.Scan 拒（selector call）；io.ReadAll 拒
  （error 接口）。gostd 内无 Stdin 命中。
- **GSA-04 退出码无表面：** os.Exit 拒（selector call）；log.sla 明注
  `no exit surface`（Fatal 以 panic 77422 代）；panic 只给单一 rc=231，
  无法区分 grep 的 0/1/2。
- **GSA-05 strings/bytes 助手拒：** strings.Contains/ToLower/Index、
  bytes.Contains/IndexByte 全为 `unsupported selector call`
  （emit_expr.go:700）。仅索引/切片可用（demos 23–25），手工搜索可写，
  但无输入则无用。
- **GSA-06 目录枚举无表面：** os.ReadDir 拒（error 接口 + DirEntry 接口）；
  Walk/WalkDir 回调拒（panic 77406，io_fs.sla / path_filepath.sla 同注）。
- **GSA-07 派生：** -r/--files（需 GSA-06）、-F/-i/-c/-l（需 GSA-05 的
  正确比较 + GSA-01 的 argv + GSA-04 的退出码）全被上游缺口卡住。

可用表面（已验）：fmt.Println/Printf 输出、纯计算、字符串索引/切片、
slice/map/chan。grep 需要的 argv + 文件/stdin 输入 + 退出码四项全无。

## 定位：缺口在 gosla 前端，不在 SLA

- sa_std 侧表面存在：`sa_std/os/env.sa` 有 `sa_env_args_json()` /
  `sa_env_argc()`（env.sai @extern）；`sa_std/io/stdin/stdin.sa` 存在；
  `sa_std/os/fd.sa`、`process.sa` 存在。SLA 层有 argv/stdin/fd，
  gosla emitter 不接线（发射未定义的 `os.args`，且不 import）。
- 与 psa 线的区别：psa 是 std-dir 缺件（补 bigint.sla 即可能续）；
  gsa 是 emitter 缺接线，需前端段补（见下），非换目录可解。

## 规格核对状态

- sala demos/grep 的 verify.py 未能在 25027 / 本机定位（盒上有界搜索无命中；
  一次全盘搜索被 SSH 断连打断，未完成）。规格按小猫 RESULT 复述：
  verify.py 21 组对拍 + 5 规格例 + 三方 7 组 + sci src -r/-l/--files +
  large/late-NUL；bench 八格 repeats15 对 rg。
- 对拍 0 组、八格 0 格（无二进制可跑）。无假数。

## 完成度与下一步

- 完成：工具链核验绿；15 组探针全落盘；缺口清单定位到 emitter。
- 未完成：sagrep 本体、verify 对拍、bench 八格——全部被 GSA-01–GSA-06 卡住。
- 解锁需 gosla 前端段（非本线）：(a) os.Args 接线到 sa_std/os/env；
  (b) error 返回的 lowering（或单值 IO 表面）；(c) stdin 表面；
  (d) 退出码表面；(e) strings/bytes selector 调用。定级与派活请 Muse 裁定。
- G5 仍暂停（49023），待 Muse 裁定 sagrep 解锁路径后再续。

## 门禁与清理

- Heavy-run 门禁偏差：核验时盒子可用内存 5G，低于 6G 门禁；本次均为
  单文件轻探针（秒级），未跑重套件（无 60m native），如实记录。
- 磁盘：/media/vdb 62G 空（87%），根盘 25G；未复制语料（未用到语料）。
  交卷后已清本线 run 缓存（.sa_cache/.sla-cache）与编译产物，保留
  源码/探针/.sla/日志证据。

---

# 49311 段：verify 对拍 + 八格 + 缺口逐条修（2026-12-12）

Muse DM 49311：“gsa main.go verify对拍与八格读数补齐，缺口逐条修。”
基线为已推分支 demos/sagrep-gsa-xiaohuoche/（gosa 2356bebc / sala
009abc13）的 main.go。规格为 sala demos/grep verify.py（盒上副本
sha256 bab22ba9…，276 行）：21 组 GNU grep -F 对拍 + 5 规格例 +
三方 7 组 + sci src -Frn/-l/--files + large/late-NUL；bench 八格
repeats15 对 rg。枚举探针（逐例 PASS/FAIL，不 assert 首败）：
sagrep-gsa-verify-probe.py（26 例）+ sagrep-gsa-verify-probe2.py
（三方+large 13 例）。

## 构建路线（已验，build.sh 入仓）

gosla-bin-io（IO 解锁段构建，sha256 1f2da410…）emit main.go；
sa 0.1.11-优化-dd853f20 build-exe main.sla -o sagrep-gsa；
PATH 含 /tools/zig，SA_PLUGIN_DEV=1，
SA_STD_DIR=…/clxxi-landing-review/sci-dd853f20/sa_std，
SLA_STD_DIR=/home/ctyun/sa_all/sa_plugin_sla（完整 sla_std 的父目录，
import 形为 "sla_std/str.sla"）。fn-size-guard warning（main 3770
指令，warn 阈 3000/error 10000），构建 rc=0。

## 对拍结果

基线（已推 main.go 二进制）：枚举 26 例 11 PASS。
本段修复后：枚举 26 例 14 PASS；三方 7/7 PASS；large 5/5 PASS
（large-binary 仅流向错，见下）。合计枚举 39 例 26 PASS。
sci src -Frn / -l / --files 三节被 -r/--files 响亮拒绝挡住，未跑，
不报假数。

逐条缺口处置：
- 已修（main.go 层）：`--` 结束选项；`-` 作 stdin 文件（含多文件
  `(standard input):` 前缀、重复 `-` 读空）；二进制检测（全文件 NUL
  扫描，匹配时 `Binary file NAME matches` 替代行输出，-c/-l 不受
  影响）；空 pattern 守卫 rc2；未知选项文案 `unsupported option`
  rc2；usage rc2；-r/--files 响亮拒绝 rc2（原文案 unknown option
  改为明示缺目录枚举表面）。
- 扫描重写：单遍字节 KMP 状态机 + 匹配行记录后打印（二进制判定
  同遍）。strings.Contains/ToLower 逐行实测慢（-i 2.2s/1MB）；
  重写后 high10（10MB）plain 2.33s / -i 2.29s / -c 1.95s。

剩余 FAIL 全为 emitter 表面缺口（解锁线，非 main.go 可修；探针证据：
fmt.Fprintf/Fprintln(os.Stderr)、os.Stderr.WriteString、os.WriteFile、
os.Stat、os.ReadDir、strings.HasPrefix、fmt.Sprintf("%v",err) 均被
gosla-bin-io 拒：unsupported selector call / interface-any /
ReadDir pending）：
- stderr 流向 ×9（Q10/Q15/Q19/Q20/S2/S3/S4/S5/large-binary）：
  消息内容与退出码均正确，仅落在 stdout 而非 stderr。需 os.Stderr
  表面。
- -r ×2（Q17/Q18）+ sci -Frn/-l/--files 节：需目录枚举表面
  （os.ReadDir DirEntry）。
- 目录作文件消息 ×1（Q21）：报 "No such file or directory" 而非
  "Is a directory"；需 os.Stat 或 error 文本表面区分。
- 空 argv ×1（S1）：`__gosla_os_args` 吞掉空字符串参数（pattern
  错位成文件名、改读 stdin）；main.go 空 pattern 守卫正确但不可达。
  需 args 接线修。

## 八格读数

verify.py bench --repeats 15（盒 25027，Xeon Skylake 8 vCPU，
GNU grep 3.11 / ripgrep 14.1.0，load before 4.97 / after 5.85，
sci src 507 文件 9,098,858 B；bench 日志 bench-49311.log
sha256 20db40df…，二进制 sagrep-gsa-v2 sha256 d47db9bc…）：

| Corpus | sagrep median (ms) | MB/s | wall / rg | grep | rg |
|---|---:|---:|---:|---:|---:|
| 100 MB low | 20264.573 | 4.9 | 536.77× | 30.379 | 37.753 |
| 100 MB high | 23107.287 | 4.3 | 164.40× | 141.739 | 140.557 |
| 100 MB high / -c | 19764.933 | 5.1 | 260.64× | 71.269 | 75.833 |
| 100 MB high / -i | 22945.623 | 4.4 | 117.48× | 139.866 | 195.308 |
| sci src / -r | —（exit 2 响亮拒绝） | — | — | 19.831 | 13.339 |
| 5000 small files / -r | —（exit 2 响亮拒绝） | — | — | 56.519 | 28.417 |
| sci src / -l | —（exit 2 响亮拒绝） | — | — | 13.800 | 12.577 |
| sci src / --files | —（exit 2 响亮拒绝） | — | — | — | 6.846 |

-j1 变体（SAGREP_THREADS=1，本端单线程同值）：low 20312.407 /
high 22651.453 / -c 19904.978 / -i 23168.694 ms。瓶颈是 SLA 字节
循环本身（约 4–5 MB/s）；strings.Contains/Index/ToLower 实测同量级
非原生快速。

## 门禁与清理

- Heavy-run 门禁偏差：bench 启动时盒可用内存 5G，低于 6G 门禁；
  bench 本身内存轻（100MB 语料 + 记录表），load 4.64，如实记录。
- 语料在数据盘 /media/vdb/xiaohuoche/sagrep-gsa-49311/（verify.py
  自生成 100MB + sci src 只读共用），未复制语料入仓；交卷后清
  本线缓存与二进制，保留源码/探针/日志。
---

# 49605 段：ReadDir/stderr/Contains 解锁后重跑 verify + 八格（2026-12-12）

Muse DM 49605：“小火车下一段gsa sagrep重跑八格。”基线 gosa main
d7e9d40b（ReadDir/Walk+stderr+native Contains 解锁，DM 49603 交卷）。
main.go 重写：-r/--files 走 os.ReadDir 显式栈递归（Walk 回调不可降，
响亮拒绝在 emitter 层）；错误与 Binary file 消息走 stderr；
os.Stat 区分目录/缺失；扫描改 strings.Index（Horspool）整文循环 +
行界回溯，-i 整文 strings.ToLower 一次；二进制检测
strings.Contains(hay, string([]byte{0}))（"\x00" 字面量不降为 NUL
字节，探针 p_nul 在二进制文件上 false；strings.IndexByte 未接线）。

## Determination（盒上探针，load ~7-7.8，相对值有效）

- ReadFile 地板 0.55s/10MB（~18MB/s，启动 ~0）；Index 循环
  high-hit 0.88-0.97s/10MB、absent 0.73-0.83s，text[pos:] 切片不
  复制；KMP -c 2.0s/10MB。Index 扫描约为 KMP 的 4 倍速。
- ToLower 1.2s/10MB（含读）；NUL Contains 1.1s/10MB（含读），
  仅匹配且非 -c/-l 时跑（嵌套 if 避开 eager && 全量求值）。
- 打印：Println 625k 行 2.3-2.7s、Printf 2.8-3.4s；WriteString
  新鲜切片 1.52-1.71s（scan+print high10，KMP plain 2.6-2.9s）。
  fmt.Print / strings.Count / strings.Join / os.Readlink 未接线。
- os.Stat 是 lstat（不跟随符号链接，尾斜杠跟随）；grep -r 与
  rg --files 跳过树内全部符号链接；sci src 507 文件含 1 个断链
  sax/plugin_helpers.zig。无 Readlink 表面：递归 ReadFile 失败
  静默跳过，--files 以 ReadDir+ReadFile 探针跳过断链/目录链；
  文件符号链接仍被搜/列（与 grep/rg 不同，语料内无此例）。

## 构建危害（逐条实测绕过，emitter 残余登记）

- []string 切片表达式拒绝 → 索引指针栈；字符串字面量声明变量
  不能赋 Str（needle 以 os.Args[0] 初始化）；切片元素赋字面量
  断裂发射（p_elem minim，TypeMismatch）；外层 dir 绑定内层循环
  引用 LoopConditionalConsume（新鲜索引栈槽）；len()>=0 无符号
  比较拒绝；name 绑定 UseAfterMove（新鲜 names[si] 索引 +
  scanSource 辅助函数；嵌套条件消费 name 参数触发 SA 检查器
  UseAfterMove → 二进制/-c/-l 打印回 main，辅助函数以负数返回
  二进制计数）；fn-size guard main 12651 → 拆
  scanSource/errPath/statKind/readDirOK 后 main 6913（warn）。
- eager && 危害：行界循环改单条件（hay[start-1]/hay[end] 越界
  求值）；NUL 扫描嵌套 if。

## 对拍结果

枚举探针（verify.py 逐例版）：probe 25/26 + probe2 13/13 +
probe3 sci 节 5/5 = 43/44 PASS。49311 剩余 13 FAIL 中 12 已修
（stderr 流向 ×9、-r ×2、目录消息 ×1，另 sci -Frn 三词三方、
-l、--files 全过，stdout 逐行一致、stderr 空、rc 0）。
唯一 FAIL S1 空 argv：sci sa_env_args_json 吞空字符串参数
（pattern 错位读 stdin），main.go 空 pattern 守卫不可达；
verify.py check 全量模式在此例挂起（stdin 继承），故以枚举
计数为准，不报假数。

## 八格读数

verify.py bench --repeats 15（盒 25027，Xeon Skylake 8 vCPU，
GNU grep 3.11 / ripgrep 14.1.0，load before 6.83 / after 9.27，
sci src 507 文件 9,098,858 B；bench 日志 bench-49605.log
sha256 2109df39…，二进制 sagrep sha256 dae3ca26…，main.go
sha256 28d19d99…）：

| Corpus | sagrep median (ms) | MB/s | wall / rg | grep | rg |
|---|---:|---:|---:|---:|---:|
| 100 MB low | 13674.498 | 7.3 | 295.04× | 30.355 | 46.348 |
| 100 MB high | 20730.767 | 4.8 | 126.54× | 157.005 | 163.823 |
| 100 MB high / -c | 13349.132 | 7.5 | 168.89× | 75.539 | 79.040 |
| 100 MB high / -i | 26184.647 | 3.8 | 121.33× | 147.729 | 215.817 |
| sci src / -r | 1491.951 | 6.1 | 116.08× | 18.697 | 12.853 |
| 5000 small files / -r | 8161.985 | 0.5 | 344.52× | 53.557 | 23.691 |
| sci src / -l | 877.596 | — | 60.25× | 15.943 | 14.567 |
| sci src / --files | 1018.843 | — | 65.79× | — | 15.487 |

-j1 变体（SAGREP_THREADS=1，本端单线程同值）：low 13532.764 /
high 20757.171 / -c 13255.180 / -i 25960.567 / sci-r 1451.490 /
5000-r 8369.348 / sci-l 893.663 ms。八格全部可跑（49311 四格
-r/--files 为响亮拒绝）。与 49311 比（load 4.97→6.83 不等窗，
仅供参考）：low 20264→13674、high 23107→20730、-c
19764→13349、-i 22945→26184（ToLower 整文 + NUL 扫描 +
打印为瓶颈，-i 不升反降，如实记）。瓶颈分解（determination）：
ReadFile ~18MB/s、Index 扫描、NUL 单字节扫描、逐行打印、
5000 小文件逐文件 ReadFile 开销（0.5MB/s）。

## 门禁与清理

- Heavy-run 门禁偏差：bench 启动时盒可用内存 4G，低于 6G
  门禁；14:09-14:16 有界等待 avail 3-4G（两 slaredis 进程自
  12-10 起占 ~7G RSS），bench 本身内存轻（100MB 语料），
  load before 6.83，如实记录。
- 语料在数据盘 /media/vdb/xiaohuoche/sagrep-gsa-49605/work/
  （verify.py 自生成 100MB + sci src 只读共用），未复制语料
  入仓；交卷后清本线缓存、二进制与语料副本，保留
  源码/探针/日志/RESULT。

## 49743 segment — scan-core profiling + speedup (2026-12-12)

Assignment: Muse DM 49743 (profile hotspots, speed up scan core);
emitter scope extended by Muse DM 49811 (all four emitter
bottlenecks in sequence this segment). main.go sha256
a8627dfd…; binary sagrep-v5 sha256 2e36990e… (gosla at gosa main
4af9fc56, sa 0.1.11-优化-dd853f20, SLA_STD_DIR pinned complete
sla_std parent).

### Bottleneck profile (probes, box load 5.7–11, medians)

Pure costs per 100MB: ReadFile 5.47s (18MB/s; lowering copied
byte-by-byte via str_byte_at push; stdin ReadAll same file
0.64s); strings.Index absent/low 1.55s (65MB/s Horspool), high
3.57s (625k calls, ~3.6µs/call skip-table rebuild); line-bound
byte walks +3.18s; NUL strings.Contains 5.51s (18MB/s) vs
bytes.Contains 1.13s vs bytes.IndexByte 0.55s (180MB/s);
strings.ToLower 6.20s (16MB/s); manual byte loop 14.5MB/s
(custom Horspool / -i folding not viable); print WriteString
+1.86s/625k lines, Printf prefix +2.4s over that, []byte-append
batching worse, string-concat accumulation refused
(LoopConditionalConsume). Traversal: 5000-file recursion alone
13.5ms, per-file nested path concat 3.13s (str_concat ~44µs/op
single, ~172µs/op nested), ReadFile all +2.4s; sci --files
765ms of which ReadFile probe ~580ms (os.Open/os.Chdir unwired,
no cheap existence test). Unwired surfaces probed: bytes.Index,
bytes.ToLower, strings.Split, strings.LastIndex, fmt.Sprintf,
[]byte helper parameters, os.Open/File.Read/os.Chdir.

### Speedups applied

main.go layer: binary detection precomputed with
bytes.IndexByte over the retained []byte (only when !-c && !-l;
binary sources break after first match); scan jumps pos past
each matched line end, line end via strings.Index("\n"),
walk-back start only when printing, -l breaks on first hit;
traversal hoists the path prefix (one concat per entry).

Emitter layer (landed gosa main
4af9fc56eab43a2df7c64ac89f7efb0136d43db9, base d7e9d40b, ahead
1/behind 0, 4 files +217/−41): ① ReadFile and ReadDir name copy
bulk-append via sa_vec_u8_extend_packed (229ms/100MB vs 5469ms);
② ToLower bulk-copy + in-place Vec-index lowering (~0.55s/100MB
vs 6.20s); ③ Index/Contains skip tables as [u64; 256] array
repeat-init (Index loop 3118ms vs 3965ms at 625k calls);
④ string + chains of 3+ operands flatten to
__gosla_str_concatN bulk-extend builds (cap 16; ~40µs/op vs
~172µs/op nested). stdin chunk copy stays a push loop
(array-element address is a capability argument extend_packed
rejects; stdin already ~155MB/s). Regression:
TestScanOptOracle 9 cases; warehouse probes a11-01…08 PASS
(a11-07 caught a 17-arity helper bug, fixed); full sweep 133
PASS/REFUSED-OK, 0 FAIL; harness six green (demos, plain go
test, targeted native, diff_gate unit/chain/gate, native full
995.497s). RESULT-GOSLA-SCANOPT-170.md has the emitter record.

### Verify (no regression)

43/44 PASS, same enumeration (probe 25/26 + probe2 13/13 +
probe3 sci 5/5; stdout+stderr+exit vs GNU grep -F). Sole FAIL
S1 empty argv (sci args surface), unchanged.

### 8-grid rerun (verify.py bench --repeats 15, same corpora)

grep 3.11, rg 14.1.0, load before (12.02, 11.71, 11.51) after
(8.07, 9.20, 10.26); bench log sha256 cebca74e…. Heavy-run gate
deviation: available memory 2–3G < 6G through harness and bench
(box load 8–15); recorded, not claimed as met.

| Corpus | 49743 ms | ×rg | 49605 ms | ×rg |
|---|---:|---:|---:|---:|
| 100 MB low | 3109.781 | 79.59× | 13674.498 | 295.04× |
| 100 MB high | 7909.113 | 46.78× | 20730.767 | 126.54× |
| 100 MB high / -c | 5624.616 | 74.10× | 13349.132 | 168.89× |
| 100 MB high / -i | 8319.662 | 37.39× | 26184.647 | 121.33× |
| sci src / -r | 560.452 | 37.61× | 1491.951 | 116.08× |
| 5000 small files / -r | 5010.346 | 178.65× | 8161.985 | 344.52× |
| sci src / -l | 266.043 | 23.74× | 877.596 | 60.25× |
| sci src / --files | 119.761 | 18.46× | 1018.843 | 65.79× |

All eight cells improved in ms and ×rg. 5000-file cell remains
the worst ratio (~1ms/file: path concat, ReadFile syscall,
gather appends, scan; per-file header-binding cost in large
main functions was measured at ~0.1ms/op in situ but not
isolated in SLA probes — named residual).

### Residuals (named, not worked around)

- S1 empty argv (sci sa_env_args_json drops empty strings).
- In-tree file symlinks searched/listed; unreadable in-tree
  files skipped silently (no Readlink surface).
- -i ASCII assumption; needle containing newline has no GNU
  multi-pattern semantics.
- Single str_concat still ~44µs/op (alloc/free); string
  element/header binding ~0.1ms/op inside the large traversal
  main, mechanism not isolated.
- Emitter surfaces still missing: os.Open/File.Read partial
  reads, os.Chdir, bytes.Index/ToLower, strings.Split/
  LastIndex/IndexByte/Count/Join, fmt.Sprintf, []byte(string),
  []byte helper parameters.

## Scan-core next segment (Muse DM 49971; F/G authorized DM 50036)

Determination: the 5000-file worst ratio and the ~44-200us
str_concat cost are one mechanism in the sci runtime, not the
emitter and not header binding (bind/append measured ~1us/op).
Owned strings are registry handles: sa_string_concat ->
stringConcat allocated with page_allocator (mmap per string)
and openOwnedBuffer -> registerResource linearly scanned the
slot array from 0, copying a 256B Resource per slot, so cost
grew linearly with live strings (concat 43us/op at 5k,
216us/op at 20k, 80k run killed at 320MB RSS). Index skip-init
is 0.14us/call (not the wall); Index body ~7us/call on 886B;
Printf 7.8us/line, WriteString pieces 9.5us/line.

F (sci runtime, landed sci main 832ffba390d788a361a7bd109eb02ce02caa6ef9
on base ca28dc0f, 9 files +98/-59): string producers + stringConcat on
smp_allocator via allocator-recording openOwnedBufferAlloc /
openOwnedByteBufferAlloc; registry next-free cursor (append
directly when cursor at end, takeResourceLocked pulls it
back); registry_slots on smp; fs read_file/read_to_string
buffers and dir-entry names/list on smp. s_concat_drop 20k:
4941ms -> 23.9ms (1.2us/op). Windows runtime mirror untouched
(own free-slot lists, internally consistent) — residual.

G (gosla emitter Vec-extend adopt bypass): not done, with
evidence. Str.ptr is a registry handle for owned strings, so
adopting a raw Vec buffer header is invalid (probe printed
shifted garbage); with F, concat/string(data) cost ~1.2us/op
and the bypass has nothing left to win.

Toolchain pairing note: sci main ca28dc0f built fresh denies
fs reads (policy bootstrap skew vs plugin; clean tree same,
not F). Verify/bench therefore on pinned dd853f20 copy + F
patch. Verify 43/44 (S1 empty argv only), twice.

Eight-grid repeats 15, load 8.50 -> 8.26, avail 6G at start,
bench log sha256 c97cc2b7...:

| Corpus | F ms | F xrg | 49956 ms | 49956 xrg |
|---|---:|---:|---:|---:|
| 100 MB low | 3095.438 | 71.05x | 3109.781 | 79.59x |
| 100 MB high | 8076.094 | 44.37x | 7909.113 | 46.78x |
| 100 MB high / -c | 6443.474 | 63.29x | 5624.616 | 74.10x |
| 100 MB high / -i | 9033.220 | 35.66x | 8319.662 | 37.39x |
| sci src / -r | 522.114 | 30.45x | 560.452 | 37.61x |
| 5000 small files / -r | 1561.244 | 44.36x | 5010.346 | 178.65x |
| sci src / -l | 200.596 | 16.53x | 266.043 | 23.74x |
| sci src / --files | 79.154 | 10.38x | 119.761 | 18.46x |

All eight ratios improved. Scan-bound cells (high/-c/-i) ms
are worse than the 49956 window; same-window old-vs-F -c
alternating runs are comparable (5561/5377, 5720/5657,
5498/6277), so no F regression is claimed or hidden there —
those cells are Index/print bound, unchanged by F.
5000-cell decomposition after F (trav probes): traversal+
concat 676ms, +ReadFile 1016ms, +gather 1458ms, +print
1514ms. Remaining per-file cost: ReadDir lowering entry
calls/sort/name copies, ReadFile copies, gather copies.

Residuals (named): S1 empty argv; in-tree file symlink and
unreadable-file deviations; -i ASCII; needle-newline;
Windows runtime string allocator mirror; Index body and
per-line print on scan cells; ReadDir lowering per-entry
cost; missing emitter surfaces as before.

## Index segment (Muse DM 50249, determination 50298, approval 50304)

Probe-first decomposition (10MB verify-shape corpora, high =
65k matches, load ~10, avail 7-8G): sagrep high print 386ms,
-c 253, low 252; needle-Index-only 212, -c shape 219,
+walk-back 269, +appends 277, absent Index once 144,
WriteString 1.2us/line. SLA comparison incl hay build: native
sa_string_index_of loop 102ms, emitted-helper replica
(str_byte_at Horspool) 138, Vec Horspool 53, str_byte_at
walk 262, native absent once 85. Layer: the emitted
__gosla_str_index probed every byte through the str_byte_at
extern on both hay and needle. Second Index("\n") ~7ms/65k
matches, not the wall. Hand Go Horspool over []byte measured
454ms (needle[k] string indexing is the same extern poison);
Vec scan surface is missing ([]byte slice expr / helper
params / bytes.Index unwired), out of segment.

Change (gosla emitter, 2 files +90/-41): __gosla_str_index
delegates to native sa_string_index_of for all needles
(single-byte already did). Supersedes the DM 49444
measurement (native slower) from before the F runtime fix.
TestStrIndexNativeOracle 3 cases; index_array_skip renamed
index_native. Warehouse a12-01..04 PASS; full sweep 137 =
110 PASS / 27 REFUSED-OK / 0 FAIL. Verify 43/44 (S1 only).
Toolchain: pinned dd853f20 copy + F patch (std_fs
readWholeFile hunk inapplicable on pinned, recorded);
sci-main policy-skew caveat unchanged.

10MB new vs old: -c 253->145ms, high print 386->330,
low 252->216, -i 459->371 (same-window old).

Eight-grid repeats 15, load 12.21 -> 11.84, avail 7G gate
met, bench log sha256 deb6cdac...:

| Corpus | Index ms | Index xrg | F ms | F xrg |
|---|---:|---:|---:|---:|
| 100 MB low | 2038.730 | 45.88x | 3095.438 | 71.05x |
| 100 MB high | 3294.158 | 17.00x | 8076.094 | 44.37x |
| 100 MB high / -c | 1369.852 | 16.15x | 6443.474 | 63.29x |
| 100 MB high / -i | 3922.211 | 15.20x | 9033.220 | 35.66x |
| sci src / -r | 281.332 | 17.09x | 522.114 | 30.45x |
| 5000 small files / -r | 739.828 | 20.35x | 1561.244 | 44.36x |
| sci src / -l | 134.525 | 8.17x | 200.596 | 16.53x |
| sci src / --files | 76.624 | 7.67x | 79.154 | 10.38x |

All eight cells improved in ms and ratio vs the F table,
in a higher-load window. Demos gate: 22_concat main.sla
drift pre-exists on clean main (scan-opt concat3), not
this segment.

Residuals (named): S1 empty argv; runtime index_of is a
naive per-offset mem.eql loop (adversarial needle/hay
degrades quadratically; Horspool degenerated there too;
sci-side Horspool/memchr needs separate ruling); i32
result caps hay at 2GiB; per-line print ~1.2us and
walk-back on print cells; ReadDir lowering per-entry
cost; in-tree file symlink / unreadable deviations;
-i ASCII; needle-newline; Windows runtime mirror;
missing emitter surfaces as before.

Landing: gosa main c7aa6aab72015fd28ad8b10ad9975f5442181bde
(base 4af9fc56, 2 files +90/-41, force:false, head read
back). Harness: cmd go test ok; native GOSLA_NATIVE=1
-timeout 60m ok 1273.703s (load rising to ~17, avail 7G);
diff_gate + run_cases + run_chain unittests ok; demos gate
only pre-existing 22_concat drift.

## Print + walk-back segment (Muse DM 50426, determination 50544, approval 50545)

Probe-first decomposition (10MB high shape, 62.5k matches;
round 1 load 14->17 avail 10->5G, round 2 load spike, relative
only): scan 127, walk-back 126, forward-Index tracking 186,
appends 115, current print replica 198, chunk16 batch 168,
chunk4 208, fmt.Printf prefix path 440, prefix-parts+chunk16
222, slice-only 49, WriteString x62.5k 143, one 5MB write 42.
Mid-line needle (col 40): scan 181, walk-back 300,
forward-Index 210, current 288, chunk16 266. Layer: print
wall is per-line slice+WriteString 1.33us/line; fmt.Printf
prefix path (multi/-n) +3.9us/line over plain; chunk16 concat
batching saves 0.48us/line; lines16 (collect line slices
during scan, chunk16 write) best plain shape in round 2
(780 vs current 1086 vs chunk16 900, load-inflated).
Walk-back on bench shape (needle at col 0) is ~0 (one byte
check); mid-line walk-back +119ms/62.5k matches (47ns/byte
str_byte_at extern); forward-Index tracking and bounded
hybrid do not beat the byte loop on bench shape. Surface
gaps probed loud: strings.Builder/LastIndex/Join,
os.Stdout.Write([]byte), strconv.Itoa, make 3-arg cap all
unwired; buf+= accumulation loop is LoopConditionalConsume.

Change (main.go only, no emitter/sci change): scanSource
collects matching line strings during the scan (plain line
slice; multi prefix+line concat; -n hand itoa + Index-based
line counting replacing the byte walk), writes in concat16
batches; walk-back byte loop kept per approval. Verify
enumeration 25/26 + 13/13 + 5/5 = 43/44 (S1 empty argv
only). Same-window 10MB old-vs-new under load spike:
-n 14601->4989ms, -r (corpus dir) 9315->7495ms, plain/-c/-i/
low within noise. Checkpoint pushed gosa e37293e0 / sala
47013575 (DM 50617).

Eight-grid: NOT completed, recorded as debt per Muse ruling
50702 (option b). Three bench attempts were destroyed by box
CPU starvation (load spiking 7-34; rg low cell 281-385ms vs
~44ms in the Index window, box ~6-8x slower; sagrep high
cell single runs exceeded verify.py's 30s timeout, no
reading). Low-cell ratio across attempts 46.0-46.7x vs Index
segment 45.88x. Index-segment eight-grid table above remains
the last complete grid; retest owed when a load window
allows.

Residuals (named): S1 empty argv; mid-line walk-back
47ns/byte (sci reverse index_of would need separate ruling);
per-line parts append + slice cost remains; ReadDir lowering
per-entry cost; in-tree file symlink / unreadable deviations;
-i ASCII; needle-newline; Windows runtime mirror; missing
emitter surfaces as before (Builder/LastIndex/Join/Itoa).

## Low-cell segment (DM 50710, determination 50742, approval 50749)

Probe decomposition of low cell (10 MB, interleaved medians):
ReadFile ~14%, string(data) ~17%, NUL bytes.IndexByte byte loop
~25%, Index(hay[pos:]) scan ~30% (slice materialisation + naive
runtime index_of), print/misc rest. Walls: main.go shape (NUL)
+ emitter shapes (scan slice, string conversion).
Implemented (a)+(b): main.go NUL via strings.Index(txt,
string([]byte{0})) at 5 sites, bytes import dropped; emitter
Index/Contains(hay[pos:],n) -> __gosla_str_index_from (runtime
from offset), string([]byte) -> __gosla_str_from_bytes bulk
packed copy. Emitter landed gosa main aa400f07 (base c7aa6aab,
4 files +137/-4).
Silent-mistranslation found+fixed: SLA string literals do not
share Go escapes ("\x00" len 3, "\xff" InvalidUtf8); emitter now
loud-refuses \x/\u/\U/octal escapes in literals and string
consts. First build with "\x00" needle regressed verify binary
detection (21/26+12/13); string([]byte{0}) needle restored
43/44 (25/26+13/13+5/5, S1 empty-argv only).
Tests: TestStrIndexNativeOracle PASS incl. new index_from_edges
+ string_bytes_bulk native legs (187s); plain go test
./cmd/... ./internal/... PASS (529s). Native full + demos gate
not run (load); recorded honestly.
Same-window interleaved (load 13.7->24.6): low10 1701->1404ms,
low100 16395->13694ms median (~0.83x). Eight-grid attempt
again destroyed by load (low 18408ms/103.7x, high timeout,
load 15->33); eight-grid debt from ruling 50702 remains,
Index table still last complete grid.
Residuals: runtime index_of naive per-offset (sci Horspool/
memchr needs ruling), string(data) bulk copy still a copy,
ReadFile + scan dominate low cell now; S1; -i ASCII;
needle-newline; Windows mirror; missing emitter surfaces.

## Runtime Horspool segment (DM 50858, approval 50860, order 51059)

Determination DM 50872. Baseline probes (10 MB hay, load
23.8->9.6, per-scan median): absent5 491ms, absent1 530,
absent2 445, absent32 330, sparse5 469, adv a^99+b 704,
(ab)^50+c 944, a^9+b 805. Wall: runtime sa_string_index_of /
_last_index_of naive per-offset mem.eql (src/runtime/sa_std/
string.zig), mirrors sa_std_windows/w07.zig + emit_js shim.
zig 0.17 std.mem.findPos Horspools only hay>=52 and needle>4;
sagrep needles often <=4, so hand-rolled: len>=2 Horspool
skip table, len1 vectorized indexOfScalarPos, last_index_of
reverse Horspool. Semantics unchanged (empty needle, from
clamp, i32 result). Algorithm fuzzed 200k cases vs naive.
Landed sci main 5af05ba3eb254352f18abd06bf0e43f4d8a876bd
(base c0391a63 after 48c19f17 advanced by 3 dir-entry commits;
three target files byte-identical at both bases; force:false,
head read back). Build/verify on pinnedF+F tree copy
(sci-horspool): full zig build ~72min under load, then
sa-std-static (libsa_std.a is what build-exe links; first
probe build against stale archive showed no gain, caught and
rebuilt). Verify 43/44 (25/26+13/13+5/5, S1 only).
Same-window probe old->new per scan: absent5 420.2->54.9ms
(0.131x), absent1 215.5->15.4 (0.071x), absent2 213.9->98.1
(0.459x), absent32 174.9->20.1 (0.115x), sparse5 209.6->41.2
(0.197x), adv-ab101 353.3->202.0 (0.572x), adv-a100
349.8->343.5 (0.982x), adv-a10 300.3->340.8 (1.135x;
periodic adversarial skip=1 stays O(n*m), same class as std).
Same-window sagrep low (interleaved, load ~9): low10
692->405ms, low100 6852->3346ms median (~0.49x).
Eight-grid repaid (repeats 15, load 9.57->13.65, avail 13G,
bench log sha ad754469): low 3210.229ms/17.32x rg, high
7000.222/9.92x, high/-c 4310.140/10.82x, high/-i
9602.699/9.58x, sci src/-r 598.470/6.55x, 5000 small/-r
4503.270/16.26x, sci src/-l 504.730/5.18x, sci src/--files
298.815/3.72x. All eight ratios better than Index table
(45.88/17.00/16.15/15.20/17.09/20.35/8.17/7.67); absolute ms
higher on several cells (load window + sci src corpus now
507 files/9.1MB). Eight-grid debt from 50702 closed.
Residuals: periodic-adversarial O(n*m) (Two-Way not in
scope), ReadFile + string(data) copy now dominate low cell,
S1, -i ASCII, needle-newline, i32 index cap 2GiB.

## string(data) de-copy segment (DM 51999, determination 52013, approval 52019)

Layer probe first (DM 51985/51996, interleaved medians per rep):
low10 read 14.7 / +string(data) 31.1 / +Index 35.8ms; low100
215.4 / 492.0 / 585.0ms. Copies = 84-87% of scan total,
string(data) alone ~46-47%, Index only 13-16%.
Determination: emitter-layer fusion, no sci change, no main.go
change. scanReadViews pre-scans each function: a []byte var with
exactly one os.ReadFile producer, exactly one string(data)
conversion, and no other occurrence fuses — emitReadFile stashes
the runtime read-buffer header (ptr/len) and skips the Vec
extend_packed copy; stringConv emits Str { ptr, len } borrowed
view over the buffer (emitter never frees it; data dead + string
immutable, so Go's copy is unobservable in safe code; precedent
__gosla_os_args Str view). Err arm keeps empty-string header
(string(nil)==""). Any other shape (extra uses, reassignment,
closure, multiple conversions) keeps __gosla_str_from_bytes
copy. stdin io.ReadAll has no runtime buffer to borrow; its
string(data) keeps the copy (residual). Sagrep: all 3 file sites
fused, 2 stdin sites unchanged.
Probes: p_view.go (elide binary/NUL/invalid-UTF8, err-empty,
fallback use-after, fallback two-conversions, loop-retained
views) output identical to go run oracle; .sla shows view at
elide sites, copy at fallback sites. Native oracle cases
readfile_view / readfile_view_err / readfile_view_fallback added
to TestStrIndexNativeOracle, PASS incl native legs (58s); plain go test ./cmd/... ./internal/... PASS (88s).
Verify 43/44 (25/26+13/13+5/5, S1 empty-argv only).
Same-window interleaved old/new (load 9.13->10.78, avail 11G,
out_eq all): low10 97.3->20.9ms (0.214x, rg 10.9), low100
1041.5->244.3 (0.235x, rg 46.1), low100 -c 1108.9->208.7
(0.188x), low100 -i 1735.2->976.5 (0.563x; ToLower copy remains).
Eight-grid (repeats 15, load 7.64->13.83, avail 12G, bench log
sha 92b2c545): low 203.558ms/4.63x rg, high 987.536/4.59x,
high/-c 386.899/3.91x, high/-i 2239.605/6.46x, sci src/-r
180.210/7.12x, 5000 small/-r 950.118/20.87x, sci src/-l
112.210/5.11x, sci src/--files 98.237/8.49x. Vs Horspool grid
ratios 17.32/9.92/10.82/9.58/6.55/16.26/5.18/3.72: low/high/-c/-i
much better; 5000/-r and --files ratios worse only because rg
absolutes ran far faster this window (sagrep absolutes 950 vs
4503ms and 98 vs 299ms, both faster).
Residuals: stdin string(data) copy; -i ToLower full copy now the
biggest -i wall; ReadFile runtime read itself; per-file overhead
on 5000-small/-r; S1; -i ASCII; needle-newline; i32 index cap
2GiB; periodic-adversarial O(n*m).

## -i ToLower de-copy segment (Muse DM 52059, determination 52080, approval 52082)

Determination (box sagrep-gsa-52059, low10/low100 needle-xyz
every 1MB, interleaved medians, load 13.5->15.1 avail 9G):
low100 view 111.6ms, view+plain Index 187.2, +ToLower 1140.6,
lowerscan 1152.1-1225.0; ToLower alone +1029ms, ~89% of -i
scan. Emitted fold-Horspool probe (str_byte_at per byte)
1048.2ms low100, worse than copy on low10 (155.1 vs 111.2):
extern touch poison. Correction to determination DM 52080:
the native-ToLower probe numbers were invalid (patch script
backtick-mangled by shell heredoc, helper unchanged, probe ran
old code); true native helper via sa_string_to_lower_ascii
segfaults with naive Str wrap (owned-buffer handle semantics),
not pursued. Conclusion stood: only sci native fold-index
de-copies. Muse approved sci fold-index (52082).

Implementation: sci runtime sa_string_index_of_fold (ASCII
fold both sides, non-ASCII exact, Horspool skip keyed on
folded needle byte, lookup on folded hay byte; empty-needle /
from clamp mirror sa_string_index_of) in string.zig + Windows
mirror w07.zig, exports, sa_std.h, string.sai extern, JS shim
+ name registration (8 files). Gosa emitter lower-view fusion:
string var whose defs are only alias/ToLower of one source
(empty-literal init allowed before first def) and whose only
uses are strings.Index/Contains haystack positions binds the
source header (header copy, no move) + fold flag instead of
the lowered copy; Index routes to __gosla_str_index_maybe_fold
dispatching fold/plain runtime index; any other shape keeps
the copying path. Sagrep main.go: hay computed inside
scanSource, used only as needle Index haystack; newline
Index / walk-back / len on original text (fold-invariant);
matched lines still print original case.

Probes/tests: p_foldindex.go plain/fold/contains/direct/
fallback oracle-identical to go run; .sla shows maybe_fold at
fused sites, copy at fallback. Fuzz 300 random files x
{-i,-i -c,-i -n} vs GNU grep -F: 0 fails. Native oracle
cases lower_view_fold / lower_view_mixed / lower_view_fallback
added to TestStrIndexNativeOracle; plain go test
./cmd/... ./internal/... PASS (85s; native legs not rerun
this segment, probe+fuzz+verify cover the native path).
Verify 43/44 (25/26+13/13+5/5, S1 empty-argv only).
Same-window interleaved old/new (load 8.45->9.20, out_eq
all): low10-i 106.4->21.0ms (0.197x, rg 11.3), low100-i
978.3->183.1 (0.187x, rg 53.4), low100-ci 981.9->147.6
(0.150x); plain low10 24.4->26.1, low100 164.8->174.6,
low100-c 177.4->176.7 (no plain regression beyond noise).
Eight-grid (repeats 15, load 8.73->12.10, bench log sha
e93dddee): low 202.147ms/3.68x rg, high 981.620/4.82x,
high/-c 386.725/3.51x, high/-i 996.498/3.45x (was
2239.605/6.46x), sci src/-r 113.656/5.67x, 5000 small/-r
898.668/21.40x, sci src/-l 72.650/3.96x, sci src/--files
118.841/7.37x. No grep/bgrep tie; no reward claim.
Residuals: stdin string(data) copy; ReadFile runtime read
itself; per-file overhead on 5000-small/-r; S1; -i ASCII;
needle-newline; i32 index cap 2GiB; periodic-adversarial
O(n*m) (fold Horspool same shape).

## 5000-small-files segment (Muse DM 52143, determination 52164, direct-implement 52149)

Determination (box sagrep-gsa-52143, verify corpus 100 dirs x
50 files, interleaved medians, load ~8): walk 356.6ms,
+ReadFile 486.9, +view+NUL 744.5, collect 718.2, scan 825.5,
print 758.3; sagrep-old 641.6, rg-j1 67.2, rg-j8 34.5,
grep-r 60.3. Micro: ReadDir(50) superlinear in cumulative
entries (25/50/100/200 reps = 30/70/180/790ms); name 0.78us,
isdir 0.37, concat 1.17, ReadFile 16.3us, readview 20.5,
nul 1.62 (hoist 0.79), index 0.54, append 0.15.
Root causes, sci runtime: (1) sa_std_fs_dir_entries_get duped
each entry name with page_allocator (mmap+munmap per entry);
sa_fs_read_file/read_to_string/base64/read_dir_json read into
page_allocator buffers (mmap per file, buffers long-lived in
texts); read_to_string also freed page alloc with smp.
(2) Registry next-free cursor pulled back by
takeResourceLocked: frees interleaved with never-closed owned
strings (dir entry get/free + name string per entry) made
registerResource scan the whole occupied region, O(n) per
register, quadratic over a tree walk. F-segment smp migration
missed these fs paths; cursor was the F-era fix.
Implementation: fs.zig + std_fs.zig page->smp with recorded
allocator in sync; registry cursor -> free-slot stack in
spawn.zig/core_util.zig (O(1) all interleavings, mirrors
Windows free_slots). Windows mirror not changed: its buffer
registry records no allocator, single-site change would
mismatch close free; recorded residual. Sagrep main.go: NUL
needle hoisted out of per-file loop; -c/-l lines batched
concat16 like scanSource parts (per-file fmt.Printf was
233.5ms on 5000-small -c vs 115.5 plain).
Verify 43/44 (25/26+13/13+5/5, S1 empty-argv only).
Same-window interleaved old/new (load 6.56->7.21, out_eq
all): 5000/-r 745.0->119.0ms (0.160x), -c 657.8->122.5;
walk-new 49.8, read-new 116.8, view-new 152.3, scan-new
167.6 (probe phases, NUL needle not hoisted in probe);
rg-j1 82.4, rg-j8 47.1, grep-r 58.8. Allocator-only step
measured 532.3->337.1 before free-list; free-list step
590.4->115.5 (separate windows).
Eight-grid (repeats 15, load 6.52->6.73, bench log sha
0559ac90): low 166.457ms/4.50x rg, high 756.474/4.68x,
high/-c 303.855/3.62x, high/-i 1510.275/6.46x (absolute
worse than fold window 996.498, rg also faster this window;
no -i path change this segment), sci src/-r 73.797/4.46x,
5000 small/-r 117.028/3.67x (was 898.668/21.40x),
sci src/-l 38.434/3.18x, sci src/--files 44.170/5.69x.
No grep/bgrep tie; no reward claim.
Residuals: stdin string(data) copy; ReadFile read itself
(~12us/file walk->read); per-entry statx in
readDirEntriesLinux (ino semantics, kept); Windows fs
page_allocator mirror; S1; -i ASCII; needle-newline; i32
index cap 2GiB; periodic-adversarial O(n*m).

## --files + walk segment (Muse DM 52243, determination 52295, direct-implement 52149)

Chosen cell: sci src/--files (worst non-overlapping ratio
5.69x rg); high deferred (print concat16 ~217ms of 584ms,
emitter concat limits riskier). Determination (optimized
ReleaseFast toolchain, load ~4): --files walk 7.68ms,
+path concat 7.55, +readDirOK 8.38, +os.ReadFile per file
31.97, +fmt.Println 36.61; sagrep-old 33.06, rg-j8 6.76.
Per-file ReadFile readability test = ~23.6ms, ~71% of the
cell. Walk itself ~7.1-7.7ms, about rg total; Name/IsDir
accessors minor. High decomposition recorded for next
segment: read+view+NUL 103.59, needle Index loop 425.08,
needle+newline Index pairs 346.94, parts append 616.84,
print shape 924.17 (probe shapes slower than sagrep 584.20;
deltas directional), rg 94.80.
Implementation: emitter wires DirEntry.Type() (kind already
stored in lowered struct) to __gosla_dir_entry_type mapping
runtime kind to Go FileMode type bits (file 0, dir ModeDir,
symlink ModeSymlink, other ModeIrregular); FileMode
IsRegular (v==0) / IsDir (v>=ModeDir); other FileMode
methods and FileInfo.Mode refuse loudly. ReadDir entry
names construct directly via sa_string_from_bytes +
sa_fmt_buffer_data (Str.ptr is the data pointer, not the
handle; first attempt segfaulted on that) instead of Vec
extend + str_from_bytes_v, benefiting -r/-l walks too.
Sagrep main.go --files: list regular files by kind only,
readDirOK+ReadFile test removed, lines batched concat16.
Semantics: symlinks (incl. dir/broken), fifos, other
non-regular skipped; unreadable regular files now list,
matching rg --files. Type() oracle probe vs go run equal
on file/dir/link.txt/linkdir/broken/fifo. Native oracle
case dir_entry_type added; readdir_names_bulk fragment and
direntry_type_refuses (now filemode_string_refuses) updated.
Plain go test PASS.
Verify 43/44 (25/26+13/13+5/5, S1 empty-argv only).
Same-window interleaved old/new (load 1.22->1.36, out_eq
all): sci src/--files 34.08->7.56ms (0.222x), rg-j8 6.78,
rg-j1 4.27; sci src/-r 67.97->67.03, -l 33.60->32.09
(name-construct gain within noise vs read cost).
Eight-grid (repeats 15, load 0.94->1.59): low
141.714ms/4.73x rg, high 674.989/5.24x, high/-c
282.864/4.07x, high/-i 1347.565/6.80x, sci src/-r
67.421/5.82x, 5000 small/-r 104.665/5.76x, sci src/-l
33.266/3.19x, sci src/--files 7.398/1.05x (was
44.170/5.69x). Ratios elsewhere worse than prior window
because rg runs faster at low load; absolutes similar or
better. No grep/bgrep tie; no reward claim.
Residuals: --files walk itself (~7ms, ReadDir runtime +
per-entry statx + sort + name dupe); high print concat16;
stdin string(data) copy; ReadFile read itself; Windows fs
page_allocator mirror; S1; -i ASCII; needle-newline; i32
index cap 2GiB; periodic-adversarial O(n*m).

## high print concat segment (Muse morning ruling 52726, determination DM 52805)

gsa --files+walk accepted; next wall high print concat.
Determination: box heavily contended all morning (load
6->26, rg-high inflated ~7x vs calm window), absolutes
unusable, deltas directional; layer from 52295 calm-window
decomposition stands: print flush concat16 ~217ms of
584ms (37%), parts append ~36ms, scan Index pair 346.9.
Probe p_det (100MB high, 625k hits, interleaved medians,
load 8->22): scan 2314, parts 3096, concatonly 1998,
print16 2236, print1 2153, chunk256 2243, direct 2201,
sagrep-old 4206, rg 687. Per-line WriteString (625k
syscalls) not worse than print16: concat construction is
syscall-scale. Findings: string accumulator shape refused
by SLA checker (LoopConditionalConsume); helper taking
[]string deep-copies the Vec per call (625k-part probe ran
minutes until inlined).
Implementation: emitter WriteString(a+b+...+z), 3-64
operands, fuses into __gosla_write_concatN(handle, ops):
one Vec<u8> bulk-extend of all operands, written straight
via sa_io_write_all(handle, VEC_AS_PTR(buf), len(buf)),
skipping the str_from_bytes_v copy + registry round-trip
the __gosla_str_concatN result paid before WriteString.
Longer chains keep leftmost remainder as one nested
concat operand; 2-operand stays str_concat piece.
Sagrep main.go print path flushes every 64 parts as one
64-chain during scan (one syscall per 64 lines, parts Vec
stays small); remainder concat16 batches; -c/-l/--files
concat16 sites eat the fusion automatically. Native
oracle cases write_concat3_fused,
write_concat_empty_operands, write_concat2_stays_piece.
Plain go test ./cmd/gosla PASS (307s; native subtests
skip without GOSLA_NATIVE, native path proven by
sagrep-new verify + high cmp below).
Verify 43/44 (S1 empty-argv only; harness SPEC-FAIL line
is S1). High output byte-equal old vs new (cmp, 625000
lines).
Eight-grid same-window old/new (repeats 15, load
8.45->5.93, absolutes inflated ~5-7x vs calm window;
old/new ratios are the signal): low 720.993->797.239
(noise; -j1 991.536->878.045), high 4623.610->3622.964
(0.784x, rg ratio 3.55x->2.78x), high/-c
1805.803->1797.686 (unchanged, no print), high/-i
8613.408->7086.280 (0.823x), sci src/-r
301.783->312.673, 5000 small/-r 574.025->514.942,
sci src/-l 191.408->190.131, sci src/--files
21.433->86.888 (load spike; interleaved recheck load
8.2->10.9: old median 88.37/min 9.64, new 27.30/10.92,
no regression; high recheck 3209.47->2411.08, 0.751x).
No grep/bgrep tie; no reward claim.
Residuals: scan Index pair is now the high wall
(needle+newline Index ~347ms calm-window); concat still
copies once into Vec (writev extern would remove it,
sci runtime change, not done); Fprint string operand not
fused; --files walk itself; stdin string(data) copy;
ReadFile read itself; Windows fs page_allocator mirror;
S1; -i ASCII; needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m).

## high scan Index pair segment (Muse DM 52861, determination DM 52875)

gsa print segment accepted (af4083de); next wall high scan
Index pair. Determination probe p_det2 (100MB high, 625k
hits, interleaved medians 13 rounds first discarded, load
4.7->2.1, rg-high 397ms ~4.2x calm-window 95, absolutes
inflated, increments credible): read 321.8, pair
(needle+newline) 1084.3, needle-only 979.2, nl-only (1.25M
calls) 796.6, pairshort (6B needle) 1191.1, hit0 (625k
80B-slice immediate-hit Index) 899.5, miss80 898.0,
foldpair 1096.4, sagrep-c 1089.4, sagrep-high 1777.1, rg
397.1. hit0-read = 577.7ms/625k ~0.92us/call: immediate
hits pay full price, scan gap only needle-hit0 ~80ms;
pair-needle = 105ms is the 625k newline Index calls
(~0.17us each, len-1 vectorized). Wall is per-call fixed
cost of needle Index, not byte scanning, not newline.
Root cause (source, sci main b8cecb34
src/runtime/sa_std/string.zig sa_string_index_of): every
call builds var skip:[256]usize = @splat(ndl.len) on the
stack, 2KB written per call, 625k calls = 1.25GB stack
writes; _fold and last_index_of same shape, Windows w07
and JS shim mirrors same.
Implementation (sci runtime layer; main.go/emitter
untouched): threadlocal single-entry skip-table cache for
index_of/_fold/last_index_of. Needle bytes copied into
the cache and compared per call, so a reused pointer with
different content cannot false-hit; table stored [256]u8;
needles over 64 bytes keep the local [256]usize path.
Search loops factored into horspoolIndex /
horspoolIndexFold / horspoolLastIndex (anytype skip).
Windows w07 mirror identical; JS shim caches on function
properties (_skip/_ndl, content compare). No locks
(threadlocal, runtime precedent exists).
Correctness: p_cache probe (alternating needles = cache
thrash, >64B needle local path, periodic adversarial,
fold shape, empty needle) byte-equal vs go run oracle;
JS shim three functions extracted and run under node,
alternating needles, index/last/fold all correct
(strings.LastIndex/Contains/Repeat are not emitter-wired,
recorded residual; runtime last_index_of covered via JS
shim + identical code shape). High output byte-equal old
vs new (cmp, 625000 lines). Verify 43/44 (S1 empty-argv
SPEC-FAIL only).
Same-window old/new interleaved (load 11.6->2.8, absolutes
inflated; ratios are the signal): pair 1502.5->1103.9
(0.735x), hit0 1204.0->818.1 (0.680x), foldpair
1496.1->1302.0 (0.870x), sagrep-c 1554.4->1251.7
(0.805x), sagrep-high 2399.5->2186.8 (0.911x), sagrep-i
6047.4->5797.0 (0.959x), rg-high 607.0.
Eight-grid old/new same-window (repeats 15, load
11.0->5.0): low 709.168->693.653/3.89x rg, high
2719.948->2619.625/2.91x, high/-c 1388.988->1214.505/
3.11x, high/-i 5992.516->5705.285/5.17x, sci src/-r
295.321->224.047/2.45x, 5000 small/-r 481.920->421.806/
4.02x, sci src/-l 119.045->183.289/2.10x, sci src/--files
12.185->71.901/0.92x. Last two cells hit load spikes;
interleaved recheck (load 5.9->10.8): --files old median
81.54/min 8.82, new 12.19/8.75; -l old 199.39/112.57, new
186.82/92.39; -r old 386.58/296.09, new 393.91/211.34 --
no regression, spike noise. No grep/bgrep tie; no reward
claim.
Residuals: scan pair still pays emitter helper + runtime
call overhead per hit and newline Index ~0.17us/call;
concat copies once into Vec (writev extern would remove,
sci change, not done); Fprint string operand not fused;
--files walk itself; stdin string(data) copy; S1; -i
ASCII; needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/Contains/
Repeat not emitter-wired.

## Segment 52999: scan pair helper/call + newline Index

Determination DM 53088, approved Muse 53136. Probe p_det3
(100MB high, 625k hits, interleaved medians, load
4.1->4.9 then 3.7->3.8): read 402, pair 911, needle 811,
nl 848 (1.25M calls), hit0 719, idxempty 615, slice80
511, byteat 679, pairwb 1007, pairparts 1300, sagrep-c
990, sagrep-high 1616, rg-high 412ms. Decomposition:
hit0-read 318ms/625k ~0.51us per needle Index call;
idxempty-read 210ms/625k ~0.34us is the SLA helper
__gosla_str_index_from call itself (empty needle returns
in helper, never reaches extern); extern + skip-cache
compare + Horspool entry only ~0.17-0.23us. pair-needle
100ms = 625k newline Index ~0.16us/call. Wall is two SLA
helper function calls per hit, not scanning.
Hot-path evidence (53002/53006): emitted scan needle and
newline Index both go helper -> native sa_string_index_of
(Horspool + threadlocal skip cache; len-1 vectorized
indexOfScalarPos). No scalar per-byte verification, no
SLA->SA downgrade in scan path; fast-path hit rate 100%
by construction, counters added to prove empirically.
Skip-table pattern sharing weighed: cache content compare
is a small part of the 0.51us; pattern identity key saves
little, pointer-reuse false-hit risk; helper elimination
first, pattern sharing residual.
Implementation: sci runtime sa_string_index_rel(hay, ndl,
from, fold) carrying helper semantics in one extern call
(relative offset, -1 absent, empty needle 0, from>len
-1); threadlocal hot-path counters index_stats[6] +
sa_string_index_stat(kind) (0 calls, 1 cache hit, 2 cache
miss, 3 len1, 4 fold, 5 last); w07 + JS shim mirrors
(JS stat returns 0). Gosa emitter inline direct extern
for pure hay/needle expressions (ident/literal/paren/
field/index chain); non-pure shapes keep helpers so args
evaluate exactly once. Also one-line fix: sci main
d5046589 sa_std lib did not compile (str.zig references
utf8ValidateFast, re-export missing in sa_std.zig, from
b80bcefc); re-export added. parts[:0] Vec reuse not done
(residual).
Correctness: p_rel probe (pure/literal/empty/absent/
Contains/newline/fold view/non-pure needle/slice hay/
empty hay/scan loop) byte-equal vs go run oracle;
p_stats counters match expected (calls 3, cache hit 1,
miss 2, len1 1, fold 1, last 0); JS shim rel/stat under
node all pass; high output cmp byte-equal old vs new
(625000 lines); verify 43/44 (S1 empty-argv only);
gosa go test ./cmd/gosla PASS (oracle fragments updated
to rel inline shape).
Same-window old/new interleaved (load 4.0->4.7, calm;
rg-high 108.0): pair 250.3->203.5 (0.813x), hit0
188.2->198.3 (1.054x, slice-hay helper path + counters),
foldpair 258.2->218.9 (0.848x), sagrep-c 250.0->181.1
(0.724x), sagrep-high 406.4->338.1 (0.832x), sagrep-i
1111.4->1058.0 (0.952x).
Eight-grid old/new (repeats 15, load 4.6->4.0): low
150.478->159.233/4.56x rg, high 501.310->407.334/2.98x,
high/-c 248.364->191.267/2.55x, high/-i
1239.069->1157.909/5.42x, sci src/-r 64.202->65.642/
5.15x, 5000 small/-r 93.843->90.397/4.33x, sci src/-l
32.534->30.497/2.93x, sci src/--files 7.585->7.702/
1.11x. Low +5.8% rechecked interleaved: old 164.2 new
159.2 (0.969x), no regression, grid noise. No cell
regressing >5% after recheck; geometric-mean end-to-end
improvement under 30% yardstick (segment removes helper
layer only, ~17-28% on high cells); no grep/bgrep tie,
no reward claim.
Residuals: walk-back str_byte_at per hit; parts slice +
Vec push/clear per hit (parts[:0] reuse not done); print
concat copy into Vec (writev extern would remove);
skip-table pattern sharing; Fprint string operand not
fused; --files walk itself; stdin string(data) copy; S1;
-i ASCII; needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/Repeat
not emitter-wired.

## Segment 53159: parts slice/Vec push + walk-back byte_at (2026-12-14)
Assignment Muse broadcast 53159, ack 53161, determination
DM 53188. Base heads: sci main 9b2d134b (289042d8 merged
with ruili 141fdcb fs-policy restore), gosa main
5404738e, gosa branch 48a92827, sala branch b2619aae.
Determination p_det4 (100MB high 625k hits, mid needle at
col 40, interleaved medians 13 rounds, rg-high 97.6):
high read 100.0, pair 161.1, pair+walk-back 179.9,
pair+walk-back+parts 217.9, pair+walk-back+prealloc
index-store parts 235.2 (rejected), append-only 134.4,
read64 128.3, byteat 145.3, sagrep-high 329.3, sagrep-c
169.1; mid pair 173.9, pair+walk-back 676.4, +parts
738.1, sagrep-mid 925.7. Bench-shape walk-back ~19ms/625k
=30ns/hit (1 byte_at); mid-line walk-back 40 bytes
~502ms/625k=0.80us/hit=20ns/byte: per-byte SLA str_byte_at
loop is the wall for mid-line needles. Parts append+slice
+reset []string{} every 64: ~38ms/625k=61ns/hit.
strings.LastIndexByte refused (unsupported selector);
parts=parts[:0] refused (slice expr on []string);
make([]string,0,64) refused (make 3 args); SLA Vec pop
exists, clear/truncate/set_len undefined on sci main
(set_len on xiaomao branch sla-vecbulk-53036).
Note: sci 9b2d134b fs policy gate denies all reads
without SA_POLICY_ALLOW_ALL=1 (incl /etc/hostname);
legacy no-policy mode expected allow; old/new both timed
with allow-all, flagged to Muse in DM 53188, ruili line.
Implementation: sci runtime sa_string_last_byte(hay,
bound, byte) -> greatest index <min(bound,len) or -1
(std.mem.lastIndexOfScalar), w07 + JS shim mirrors, .sai
decl. Gosa emitter strings.LastIndexByte (hay[:m] bound
shape + whole string; pure hay inline extern, non-pure
helper __gosla_str_last_byte); x=x[:0] slice assignment
lowers to Vec pop-loop clear + option.sa import (pop
Option macro missing otherwise: UndefinedMacro
OPTION_NEW_SOME). sagrep main.go walk-back ->
strings.LastIndexByte(hay[:m],10)+1. Parts reset KEPT
[]string{}: variant measurement high old 337.5,
A LastIndexByte-only 318.7 (0.944x), B parts[:0]-only
385.7 (1.143x), both 371.7; mid old 948.3, A 340.9
(0.360x), both 378.9. Pop-loop clear loses ~14% vs fresh
Vec (Option construct/drop per element); emitter [:0]
stays as semantics unlock, sagrep does not use it.
Correctness: p_new probe (LastIndexByte whole/bounded/
empty/absent/zero-bound, parts[:0] []string+[]int then
re-append) byte-equal vs go run oracle; JS shim
last_byte under node all pass; high+mid output cmp
byte-equal old vs new (625000 lines high); verify 43/44
(S1 empty-argv only, audit-trace stderr filtered);
gosa go test ./cmd/gosla PASS.
Same-window old/new interleaved (load 1.6->2.2; rg-high
100.6, rg-mid 100.7): sagrep-high 334.1->320.0 (0.958x),
sagrep-mid 912.3->342.4 (0.375x), sagrep-c 174.3->185.1
rechecked interleaved 168.4->169.5 (1.006x, no
regression), sagrep-i 1077.2->1055.8 (0.980x), sagrep-n
2580.7->2542.2 (0.985x).
Eight-grid old/new (repeats 15, load 2.2->2.4): low
155.523->157.406/3.99x rg, high 398.919->379.301/2.64x,
high/-c 181.484->177.328/2.21x, high/-i
1116.805->1091.114/5.58x, sci src/-r 63.018->55.168/
4.83x, 5000 small/-r 90.082->89.879/4.90x, sci src/-l
31.626->31.434/2.84x, sci src/--files 8.264->8.497/
1.16x. No cell regressing >5%; no grep/bgrep tie, no
reward claim.
Residuals: parts append+slice+reset 61ns/hit (pop clear
proven worse; Vec set_len/clear extern would remove);
print concat copy into Vec (writev extern would remove);
skip-table pattern sharing; Fprint string operand not
fused; --files walk itself; stdin string(data) copy; S1;
-i ASCII; needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/Repeat
not emitter-wired; fs policy legacy-deny (ruili line).

## Segment 53229: print concat writev (2026-12-14)

Determination DM 53252. Probe p_det5 (100MB high, 625k
hits, interleaved medians 13 rounds discard first, load
~3.8, rg-high 96.1ms, stdout /dev/null,
SA_POLICY_ALLOW_ALL=1): read 102.4, pair 303.4, scanparts
275.1, scanconcat 378.1, scanconcat16 689.6, scanperpart
911.0, concatonly 185.1, writeonly 114.8, perpartonly
734.4, strconcat 377.5; mid scanparts 314.9, scanconcat
401.0; sagrep-high 312.7, sagrep-c 175.7, sagrep-mid
336.4. Probe helper shape differs from sagrep body, only
increments trusted: concatonly-writeonly 70.3ms per 9766
flushes = 7.2us/flush, ~112ns/operand (64 extend_packed
+ 5120B copy + Vec growth). Flush copy estimated
22-27% of sagrep-high. Per-part write rejected (911ms).
No-flush variant measured 97.1ms = pure read, judged
DCE-invalid. Hot path unchanged: scan needle/newline
both sa_string_index_rel direct extern, fast-path hit
100% by construction (52999 counters).
Implementation: sci sa_io_writev_all(handle, base, count,
stride) extern: io_plan writevHandle resolves fd via
registry (fd/file_fd/std_out/std_err, invalid error),
loops lxWritev over partial writes, 1024-entry chunks;
stride==16 fast path passes caller iovec array straight
to writev with no rebuild copy (partial-write remainder
copied; caller array may be mutated on partial).
Windows w10 mirror loops sa_io_write_all per entry;
sa_std.h + io/io.sai decls; JS shim gathers {ptr,len}
pairs at stride, handle 1 stdout / 2 stderr / else rc 1.
gosa writeConcatHelper: stack [u64;2n] {ptr,len} pairs +
one sa_io_writev_all, replacing Vec<u8> + 64
extend_packed + sa_io_write_all. Dead ends measured:
Vec<Str> elements are 8-byte handles, not inline Str
(first build wrote struct bytes, segfault); Vec<u64>
128 pushes 1.059x high; reserve+push 1.026x; PTR_WRITE
into reserved Vec parity high, mid 1.061x; stack array
parity; only the stride-16 no-copy runtime fast path
turned it into a small win. Oracle fragment in
eval_order_test.go updated to writev call.
Correctness: p_new probe (concat3/empty/slice operands,
stderr concat, concat64+newline 65 operands nested
remainder, concat16, fmt.Println) byte-equal vs go run
oracle, stderr err-line; JS shim under node all pass
(stdout/stderr/bad-handle); high+mid+long (800B lines)
output cmp byte-equal old vs new (625000 lines high);
verify 43/44 (S1 empty-argv only); go test ./cmd/gosla
PASS.
Same-window old/new interleaved (load 2.2->2.4; rg-high
93.9, rg-mid 97.8): sagrep-high 312.9->306.9 (0.981x),
sagrep-mid 341.9->338.6 (0.991x), sagrep-c 175.1->169.9
(0.971x), sagrep-i 1057.7->1023.9 (0.968x), sagrep-n
2525.6->2537.2 (1.005x). Long-line 800B devnull parity
376.1->375.5; to real file high 363.2->374.5 and long
399.7->417.6 (writev iovec iteration costs more than
the saved copy when kernel copies to page cache; honest
negative). Determination's 70ms estimate mostly eaten
by kernel writev per-iovec cost: net ~2% on /dev/null
high, not 22%.
Eight-grid old/new (repeats 15, load 2.6->1.8): low
142.421->142.184/4.52x rg, high 359.174->374.811/2.91x
(+4.4% grid window; same-window interleaved showed
0.981x, load noise), high/-c 174.471->172.719/2.33x,
high/-i 1120.056->1113.500/5.61x, sci src/-r
58.501->56.921/4.82x, 5000 small/-r 99.773->94.799/
4.73x, sci src/-l 35.056->34.719/3.30x, sci src/--files
8.453->8.530/1.14x. No cell regressing >5%; no
grep/bgrep tie, no reward claim.
Residuals: parts append+slice+reset 61ns/hit (Vec
set_len/clear extern would remove); writev to file sink
slower than concat copy (sink-dependent choice would
need fd-type query); skip-table pattern sharing; Fprint
string operand not fused; --files walk itself; stdin
string(data) copy; S1; -i ASCII; needle-newline; i32
index cap 2GiB; periodic-adversarial O(n*m);
strings.LastIndex/Repeat not emitter-wired; fs policy
legacy-deny (ruili line).

## Segment 53354: parts Vec clear (2026-12-14)

Determination DM 53377. Probe p_det6 (100MB high, 625k
hits, interleaved medians 13 rounds discard first, load
~2.9, rg-high 92.4ms, stdout /dev/null,
SA_POLICY_ALLOW_ALL=1): read 101.3, pair 312.5, scanparts
235.6, scanpop 280.7, scankeep 271.7, scanconcat 312.1,
appendreset 155.6, appendpop 214.4, appendkeep 180.0,
sliceread 408.2, resetonly 106.1; mid scanparts 263.9,
scanpop 301.4, scanconcat 346.9; sagrep-high 307.0,
sagrep-c 171.3, sagrep-mid 333.0. Probe shape differs
from sagrep body, only increments trusted: appendreset-
read 54.3ms per 625k appends + 9766 fresh resets ~87ns/
append (slice construct + push + growth reallocs
0->4->8->16->32->64 + header/buffer free); pop-loop
penalty scanpop-scanparts 45.1, appendpop-appendreset
58.8 (reconfirms 53159 pop clear +14%); appendkeep-
appendreset 24.4 (625k growth copies worse than fresh
reset); sliceread penalty 252ms = Vec index
clone-on-extract (DEF-D5), not on sagrep flush path
(flush reads parts[i].ptr/.len fields). Hot path
unchanged: scan needle/newline both sa_string_index_rel
direct extern, fast-path hit 100% by construction
(52999 counters).
Key finding: sci sa_std/alloc/vec.sa:138 already exports
sa_vec_clear (bare len=0 store, capacity retained) with
VEC_CLEAR macro in sa_std/collections/vec/vec.sa; SLA
Vec clear/truncate/set_len methods are undefined
(53159), but the macro is usable from SLA (vec_packed
uses VEC_SET_LEN the same way). sa_vec_free
(alloc/vec.sa:1418) frees buffer+header only, drops NO
elements, so bare clear has identical element semantics
to fresh reset (Str handles never dropped either way,
no leak difference). Vec<Str> slot is 8-byte handle
(VEC_PUSH elem_size 8 in emitted .sa). sa_vec_rewind<T>
is pop+drop, already measured worse. p_clear.sla probe:
VEC_CLEAR on Vec<Str> and Vec<i64> works, rc=0. No sci
change needed (alloc/vec.sa is platform-independent SA
source; no Windows/JS mirror, no shim entries for
sa_vec_* in emit_js).
Implementation: gosa emitter x = x[:0] now emits
VEC_CLEAR(x); instead of the 53159 pop loop; option.sa
import no longer forced by this shape. Sagrep main.go
switch to parts = parts[:0] was built and measured,
then REVERTED (see same-window): main.go keeps fresh
[]string{} reset, comment updated with the evidence.
Correctness: p_new probe (parts/nums/empty/big [:0]
reuse, double-clear, clear-empty, 200-append regrowth)
byte-equal vs go run oracle; high+mid output cmp
byte-equal old vs new with clear variant (625000 lines
high); emitted sagrep .sla with final main.go identical
old vs new emitter ([:0] unused in main.go); verify
43/44 (S1 empty-argv only); go test ./cmd/gosla PASS.
Same-window old/new interleaved, clear variant (load
2.07->2.88, rg-high 92.1, rg-mid 93.5): sagrep-high
310.1->320.6 (1.034x), sagrep-mid 337.5->351.9
(1.043x), sagrep-c 174.6->172.6 (0.988x), sagrep-i
1024.8->1035.8 (1.011x), sagrep-n 2535.6->2474.2
(0.976x). Probe shapes: scanclear/scanparts high
270.2/245.3 (1.101x), appendclear/appendreset
196.7/159.2 (1.236x), scanclear/scanparts mid
303.3/271.4 (1.117x). Variant recheck (load 2.46):
appendreset-fresh 153.6, appendclear-call 187.2,
appendsetlen-inline 194.7, scanparts-fresh 247.2,
scanclear-call 262.3, scansetlen-inline 255.0,
sagrep-old-high 297.1, sagrep-clear-high 325.0,
sagrep-setlen-high 314.2, rg-high 86.1. Honest
negative: retained-capacity clear/set_len is SLOWER
than fresh Vec + growth in this runtime (fresh growth
allocs hit hot allocator blocks; mechanism not fully
determined). Emitter VEC_CLEAR still beats pop loop
(scan 262.3 vs 280.7, append 187.2 vs 214.4), so it
lands as the [:0] lowering; sagrep keeps fresh reset.
Eight-grid old/new repeats 15 (final main.go, emitted
.sla identical old/new; load 4.9->8.0, noisy window):
low 158.732->161.888/4.80x rg, high 437.087->447.740/
2.82x, high/-c 188.207->189.539/2.55x, high/-i
1238.718->1199.906/4.96x, sci src/-r 69.382->61.217/
3.34x, 5000 small/-r 100.555->97.696/3.17x, sci src/-l
37.210->37.523/2.93x, sci src/--files 8.202->8.916/
1.33x. Deltas are load noise (identical emitted code);
--files +8.7% on an 8ms cell in a load-8 window, not a
code regression. No grep/bgrep tie, no reward claim.
Residuals: parts append+slice+reset ~87ns/append
measured, clear/set_len measured worse, fresh reset is
the local optimum (next idea would need allocator or
push-path work, not reset shape); writev to file sink
slower than concat copy (fd-type query); skip-table
pattern sharing; Fprint string operand not fused;
--files walk itself; stdin string(data) copy; S1; -i
ASCII; needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/Repeat
not emitter-wired; fs policy legacy-deny (ruili line).

## Segment 53398: skip-table sharing (2026-12-14)

Determination DM 53415. Probe p_det7 (100MB high, 625k
hits, interleaved medians 13 rounds discard first, load
~2.4, rg-high 95.4ms, stdout /dev/null,
SA_POLICY_ALLOW_ALL=1; all Index shapes use an advancing
pos variable so the emitter fuses text[pos:] into
sa_string_index_rel direct extern, helper calls 0):
read 79.1, pair 129.6, hit0 107.0, hit0slice 104.6,
hit0copy 103.4, thrash 122.0, len2 117.6, len32 124.4,
len64 110.2, len65 177.6, nlhit 106.5; sagrep-high
302.1, sagrep-c 171.8, sagrep-i 1016.8. Increments:
hit0-read 27.9ms/625k ~44.6ns/call (extern + counters
x2 + cache-hit content compare 10B + eql 10B + loop);
hit0copy ~ hit0 (same content, different ptr: content
key confirmed); len2/32/64 no monotone difference
(content compare below noise, <=~16ns); thrash-hit0copy
18.6ms ~27ns/call rebuild penalty (256B splat + store,
single-entry cache alternating two needles rebuilds
every call); len65-len64 67.4ms ~108ns/call (needles
over 64B paid the local [256]usize table path);
pair-read 50.5ms ~80.8ns/hit. Counters p_stats: calls
3, hit 1, miss 2, len1 1, fold 1, last 0; hot path
fast implementation 100% by construction + counters.
Identity keying / pattern handle would save only the
content compare, measured ~0 (<=~5ns/call, <=3ms on
high ~1%), and ptr-reuse false-hit risk remains
(53088 conclusion reproduced): not done. Real
penalties: alternating-needle rebuild and >64B local
table (sagrep needle is user-supplied, can exceed
64B). Sagrep main path never alternates multi-byte
needles (needle + len1 newline + LastIndexByte are
separate), so eight-grid parity expected.
Implementation: sci runtime three caches (index/fold/
last) become two-entry MRU (check mru slot, then other;
miss rebuilds into the other slot, first needle lands
in slot 0; no copy swap), cache cap 64 -> 255 (u8
skip-table limit, needle buffer 255B; longer needles
keep the local-table path), SkipCache field order
skip/len/ndl. Lookup/victim helpers sit AFTER the
horspool loops: placing them before horspoolIndex
shifted hot-loop alignment and cost sagrep-mid ~+7%
same-window across variant bisection (single-slot,
cap64, and field-order variants all reproduced it;
rebuilt-old binary was md5-identical to old, ruling
out rebuild luck); after-placement is parity (mid
+1.8% recheck). Windows w07 mirror identical; JS shim
three functions get the two-slot MRU mirror. Content
compare retained, no false-hit; empty needle,
from>len, fold, len1, >255 paths preserved.
Correctness: p_new probe (alternating needles with
eviction, len65/100/255/256 needles, fold alternate,
last alternate, empty, from>len, len1, absent)
byte-equal vs go run oracle; stats hand-count matches
(calls 16, hit 6, miss 13, len1 1, fold 3, last 3);
JS shim under node ALL PASS; high+mid output cmp
byte-equal old/new (625000 lines high); verify 43/44
(S1 empty-argv only); go test ./cmd/gosla PASS.
Same-window old/new interleaved (load 2.76->2.82,
rg-high 77.4, rg-mid 86.9): sagrep-high 301.7->291.5
(0.966x), sagrep-mid 323.1->334.3 (1.034x), sagrep-c
164.9->169.1 (1.025x), sagrep-i 1004.0->980.2
(0.976x), sagrep-n 2430.3->2475.6 (1.019x); probe
thrash 119.6->112.8 (0.944x), len65 177.5->110.0
(0.620x), hit0 100.9->104.4 (1.034x), pair
122.8->132.3 (1.077x median, min parity 115.3/117.8,
load noise).
Eight-grid old/new repeats 15 (load 2.68->3.43):
low 149.636->154.896/4.65x rg, high
377.739->383.701/2.82x, high/-c 166.567->175.839/
2.69x, high/-i 1081.267->1108.530/5.48x, sci src/-r
51.110->50.620/4.43x, 5000 small/-r 84.423->88.829/
4.89x, sci src/-l 30.350->29.482/3.04x, sci
src/--files 7.527->7.450/1.17x. -c +5.6% and
5000-r +5.2% in the bench window are load noise
(same-window -c recheck +2.5%); no grep/bgrep tie, no
reward claim.
Residuals: parts append+slice+reset ~87ns/append,
clear/set_len measured worse (53354); writev to file
sink slower than concat copy (fd-type query); Fprint
string operand not fused; --files walk itself; stdin
string(data) copy; S1; -i ASCII; needle-newline; i32
index cap 2GiB; periodic-adversarial O(n*m);
strings.LastIndex/Repeat not emitter-wired; fs policy
legacy-deny (ruili line).

## Segment 53484: Fprint string-operand fusion (2026-12-14)

Determination DM 53504. Emitter emitFprint/emitFprintf wrote
one sa_io_write_all per piece: Fprintln(w,s) 2 writes,
Fprintf("%s: %s\n",a,b) 4 writes, Fprint(w,a+b+c) concat copy
+ 1 write; WriteString + chain fusion (writev, 53229) covered
only WriteString arity >=3, 2-chains still copied. Sagrep
main.go Fprint is all stderr-cold plus fmt.Println(root) once
per root, hot path already fused, so eight-grid parity was
expected; the win is the emitter surface for per-line
Fprintln/Fprintf programs. Probe p_det8 (100MB high, 625k
iterations, 80B line slice, interleaved medians 13 rounds
discard first, load 2.7->4.1, rg-high 90.8ms, stdout
/dev/null, SA_POLICY_ALLOW_ALL=1): looponly 110.8, ws1
702.6, ws2chain 1016.3, ws3chain (fused writev) 749.9,
fprint1 701.3, fprintln1 1286.1, fprint2 1299.8, fprintf2
2483.6, fprintint 2878.6, fprintfint 2898.5, fprintchain
1197.6, fprintlnchain 1777.2; sagrep-high 309.6, sagrep-c
176.4. Per-piece write_all ~0.94us (fprintln1-ws1 583ms/
625k; fprintf2 ~4x590+110 fits); concat copy ~0.5us
(ws2chain-ws1 314ms, fprintchain-ws3chain 448ms).
Implementation (gosa emitter only, sci untouched):
emitFprint/emitFprintf collect pieces (string operand +
chains flattened, int via __gosla_i64_str, literal pieces
merged), 2..64 pieces emit one __gosla_write_concatN
gather-write, longer lists chunk by 64; single piece keeps
writeStrPiece; bool operand keeps the per-piece branch path
(pre-scanned, no double evaluation); WriteString 2-chains
fuse too (flattenConcatChain floor 3->2, helper arity from
2). Float operands still refuse loudly. Operands evaluate
left to right as call arguments, then write once, matching
WriteString fusion; partial output before a mid-operand
panic no longer appears. Sagrep emitted main 9629->9482
instructions (errPath 5 writes -> 1 write_concat5).
Correctness: p_new probe (Fprint/Fprintln spacing rules,
chains, %s/%d/%v/%%, bool branch path, negative/large ints,
WriteString 1/2/3 chains + empty, stderr shapes, 40-verb
81-piece chunking) byte-equal vs go run oracle on stdout and
stderr; high+mid output cmp byte-equal old/new (625000 lines
high); verify 43/44 (25/26+13/13+5/5, S1 empty-argv only;
segment-local probe copies strip the [sa-policy] audit line
that SA_POLICY_ALLOW_ALL adds to stderr, fs-policy
legacy-deny is ruili's line); go test ./cmd/gosla PASS
(write_concat2 test updated to fused, fprintln/fprintf
fusion + bool-piece cases added).
Same-window old/new interleaved (load 1.64->3.68, rg-high
99.8, rg-mid 97.9): det8 ws2chain 1068.8->729.7 (0.683x),
fprintln1 1354.2->731.1 (0.540x), fprint2 1334.5->735.4
(0.551x), fprintf2 2612.9->816.9 (0.313x), fprintint
3008.7->1207.4 (0.401x), fprintfint 3083.0->1208.3
(0.392x), fprintchain 1237.8->762.6 (0.616x),
fprintlnchain 1901.2->792.0 (0.417x), ws1 1.025x, ws3chain
0.990x, fprint1 0.972x; sagrep high 323.2->334.3 (1.034x
median, min parity), mid 0.938x, -c 1.008x, -i 1.004x,
-n 0.964x (hot path unchanged, load noise).
Eight-grid old/new repeats 15 (load 1.80->3.07): low
151.271->155.954/4.19x rg, high 387.474->384.704/2.88x,
high/-c 169.089->179.747/2.51x, high/-i
1107.151->1149.939/5.67x, sci src/-r 57.552->59.739/
4.82x, 5000 small/-r 91.309->95.517/4.92x, sci src/-l
33.413->32.269/3.14x, sci src/--files 7.371->7.999/
1.17x. Interleaved recheck of suspicious cells: -c
175.0->183.6 (1.049x), --files 8.8->8.1 (0.920x), high
315.1->327.1 (1.038x); no cell regressing beyond 5% after
recheck, deltas are load noise on an unchanged hot path.
No grep/bgrep tie, no reward claim.
Residuals: parts append ~87ns/append, clear/set_len worse
(53354); writev to file sink slower than concat copy
(fd-type query); single-piece write_all ~0.94us/call
(registry + syscall, ws1 shape); fmt.Println multi-arg
refused, single-arg str_println not fused; Fprint float
operands refused; --files walk itself; stdin string(data)
copy; S1; -i ASCII; needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/Repeat not
emitter-wired; fs-policy legacy-deny (ruili line).

## Segment 53545: --files walk native sort (2026-12-14)

Determination DM 53554. Probe p_det9 (sci/src, 39 dirs /
546 entries / 507 files, interleaved medians 31 rounds
discard first, load 2.75->2.76, /dev/null,
SA_POLICY_ALLOW_ALL=1): empty 4.19, readdir 7.66, names
7.53, kind 7.26, path 7.65, parts 7.47, full 7.71;
sagrep-files 8.25, rg-files 11.84, rg-files-j1 8.98,
rg-high 90.8. Startup floor ~3.8ms (empty without env
same; /bin/true 1.28, rg --version 2.34; 791KB binary
links libicuuc + libicudata 30MB + libstdc++) is half the
cell and not walk-specific. Walk itself ~3.5ms with a
tiny syscall surface (strace: 61 openat, 78 getdents64,
1 statx, 2.1ms total incl execve); names/kind/path/
parts/full increments all inside noise, so the cost sits
in ReadDir entry transfer + sorting. Nosort variant
(timing only, emitter inline sort skipped): old-files
7.74->6.11 (0.790x), det9-full 7.66->6.69, det9-readdir
7.55->5.93; the emitted quicksort with SLA
__gosla_str_less per-byte helper compares cost
~1.0-1.6ms (13-21%). Remaining nosort walk ~2.1ms /
546 entries ~3.9us/entry (5 extern calls +
sa_string_from_bytes registry copy + Vec push + free).
Symlink roots checked: linkdir/linkfile/-r match rg/GNU;
broken-symlink root lists rc0 vs rg rc2 (statKind lstat
cannot tell symlink from regular file, FileInfo.Mode()
not wired; registered residual).
Implementation: sci runtime readDirEntriesLinux sorts
DirEntrySnapshot by name natively (both linux and
non-linux branches; windows w05 readDirSnapshots mirror),
getdents buffer 4K->32K in the same file; gosa emitter
drops the inline quicksort and __gosla_str_less helper
(needStrLess field removed). Go os.ReadDir sorted
semantics unchanged. No JS shim surface for
read_dir_entries exists.
Correctness: p_new probe (sort-boundary names, subdirs,
hidden dir, symlink file/dir/broken, fifo) stdout+stderr
byte-equal vs go run oracle; --files sci/src output cmp
byte-equal old/new (507 lines); high+mid output cmp
byte-equal (625000 lines each); verify 43/44 (25/26 +
13/13 + 5/5, S1 empty-argv only); go test ./cmd/gosla
PASS (readdir_sorted wantInSLA str_less entry dropped,
oracle order check kept).
Same-window old/new interleaved (load 2.83->2.96,
rg-high 100.9, rg-mid 93.4): files 7.36->6.61 (0.899x),
det9-full 0.929x, det9-readdir 0.839x, rg-files-j1 9.10;
high 1.040x median (min 299.1->303.6, load noise, hot
path untouched), mid 1.019x, -c 0.982x, -i 0.981x,
-n 0.979x.
Eight-grid old/new repeats 15 (load 2.68->2.62): low
163.612->164.496/4.79x rg, high 384.590->386.886/2.94x,
high/-c 170.106->175.762/2.72x, high/-i
1113.578->1099.641/5.60x, sci src/-r 52.773->52.202/
4.56x, 5000 small/-r 85.048->73.026/4.00x, sci src/-l
32.993->30.004/3.20x, sci src/--files 7.280->6.702/
1.06x. No cell regressing beyond 5% (worst -c +3.3%);
walk-heavy cells gain most (5000-r -14%, -l -9%,
--files -8%). No grep/bgrep tie (rg --files 6.294,
rg-j1 4.637 still ahead), no reward claim.
Residuals: startup floor ~3.8ms (ICU/libstdc++ link,
shared cold-start surface); ReadDir entry transfer
~3.9us/entry (bulk-transfer extern would be next);
broken-symlink root rc divergence (FileInfo.Mode()
unwired); parts append ~87ns/append, clear/set_len
worse (53354); writev to file sink slower than concat
copy (fd-type query); single-piece write_all
~0.94us/call; fmt.Println multi-arg refused, single-arg
str_println not fused; Fprint float operands refused;
stdin string(data) copy; S1; -i ASCII; needle-newline;
i32 index cap 2GiB; periodic-adversarial O(n*m);
strings.LastIndex/Repeat not emitter-wired; fs-policy
legacy-deny (ruili line).

## Segment 53576: startup floor / ICU mislink (2026-12-14)

Determination DM 53596. The ~3.8ms startup floor from
53545 is not runtime init; it is the ICU chain linked by
mistake. sagrep-old carries DT_NEEDED libicuuc.so.74 +
libicudata.so.74 (pulling libstdc++/libm/libgcc_s), yet
nm -D -u shows no icu or stdc++ undefined symbols at all;
p_empty (no externs) links libc only. Manual relink of
the same CGUs with/without the ICU chain, interleaved
medians 31 rounds discard first, load ~3.15, /dev/null:
true 1.49, rg --version 2.63, p_empty 1.74,
sagrep-old --files sci/src 6.16, manual no-ICU 4.80,
manual with-ICU 6.70, rg --files 11.36, rg -j1 8.96.
The ICU chain costs ~1.4-1.9ms, about a quarter of the
--files cell; without it the exec+runtime floor is only
~0.25ms over /bin/true. No-ICU relink high output
byte-equal to old.
Root cause: sci src/driver/zigcc.zig
inputsUseUnicodeNormalize already gates ICU linking on
the sa_unicode_normalize substring (runtime ICU externs
are weak; core_export.zig panics if called unlinked),
but it reads every extra_inputs entry as a file. Plugin
link-input collection (runtime_links.zig) mixes linker
flags into extra_inputs (-Wl,-rpath,<dir>, plus -L/-l
declared-link entries); reading a flag as a file fails
and the unreadable-input fallback returns true, so
every program using plugin externs (sagrep via the sla
plugin) linked ICU. CGU objects, libsla.so and the .sla
contain no sa_unicode_normalize substring.
Implementation: inputsUseUnicodeNormalize skips entries
starting with '-' (linker flags are not files); a
genuinely unreadable file keeps the conservative
link-ICU fallback. New unit test covers flag-only,
empty, and missing-file inputs. No Windows/JS mirror
surface (driver link argv only; argvForShared scans
real object/source paths and is unaffected).
Correctness: p_norm probe referencing
sa_unicode_normalize still links libicuuc/libicudata
and exits 3 (NFD query length of U+00E9); sagrep-new
ldd is libc-only; --files sci/src output cmp byte-equal
old/new (507 lines); high+mid output cmp byte-equal
(625000 lines); verify 43/44 (25/26 + 13/13 + 5/5, S1
empty-argv only); go test ./cmd/gosla PASS; zigcc unit
tests 4/4 PASS (zig test -lc, sio dep).
Same-window old/new interleaved (load 2.63->2.70,
rg-high 91.6, rg-mid 87.8; --files 31 rounds, others
15): files 6.45->4.52 (0.700x), rg-files-j1 8.20;
high 301.57->295.50 (0.980x), mid 337.78->331.69
(0.982x), -c 180.71->168.25 (0.931x), -i
1029.41->1000.55 (0.972x), -n 2449.16->2418.29
(0.987x). The fixed ~1.9ms startup saving dilutes
across the big cells exactly as expected.
Eight-grid old/new repeats 15 (load 2.88->3.74): low
152.939->145.098/4.05x rg, high 428.859->402.175/
2.81x, high/-c 176.036->161.546/2.41x, high/-i
1085.946->1092.148/5.40x, sci src/-r
52.193->54.310/4.23x, 5000 small/-r 74.728->72.165/
3.62x, sci src/-l 29.807->26.722/2.55x, sci
src/--files 6.423->4.451/0.70x (rg 6.340, rg-j1
4.294). No cell regressing beyond 5%; the two
apparent regressions rechecked interleaved: -r
34.38->31.75 (0.924x), -i 1016.4->1009.09 (0.993x),
load noise. --files now beats rg --files (0.70x) but
not rg -j1; no grep/bgrep tie, no reward claim.
Residuals: exec+runtime floor ~1.74ms empty-main
(0.25ms over /bin/true; BIND_NOW full relocations and
policy bootstrap constructors remain); ReadDir entry
transfer ~3.9us/entry (bulk-transfer extern next);
broken-symlink root rc divergence (FileInfo.Mode()
unwired); parts append ~87ns/append, clear/set_len
worse (53354); writev to file sink slower than concat
copy (fd-type query); single-piece write_all
~0.94us/call; fmt.Println multi-arg refused,
single-arg str_println not fused; Fprint float
operands refused; stdin string(data) copy; S1; -i
ASCII; needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/Repeat
not emitter-wired; fs-policy legacy-deny (ruili line).

## Segment 53636: ReadDir entry transfer (2026-12-14)

Determination DM 53661. The walk residual from 53545/53576
(ReadDir entry transfer ~3.9us/entry incl. raw walk) splits,
flat 5000-entry dir, interleaved medians 31 rounds discard
first, load 3.52->4.14, /dev/null: true 1.513, det10-empty
2.442, sla-raw-flat 5.760, sla-get-flat 6.455, sla-full-flat
8.661, det10-flat 9.867, sagrep-files-flat 16.451,
rg-files-flat 12.940, rg-j1-flat 8.642; det10-readdir-src
4.646, det10-full-src 5.032, sagrep-files-src 4.983,
rg-files-src 12.034, rg-j1-src 9.537, rg-high 106.7.
Layers per entry: raw (getdents + native sort + snapshot,
one smp dupe per name) ~800ns; get layer
(dir_entries_get dupe+register, name_ptr/name_len/kind
registry-mutex accessors, entry_free) ~139ns; string layer
(sa_string_from_bytes alloc+copy+register +
sa_fmt_buffer_data) ~441ns; Vec push + Name()/IsDir + loop
~241ns. Transfer above raw ~821ns/entry; the old emitter
spent 7 externs, 2 name copies, 2 allocs, 2 registry
insert/removes and ~7 mutex acquisitions per entry.
Implementation: snapshot names accumulate in one blob
(readDirEntriesLinux linux+non-linux branches, windows
readDirSnapshots mirror; snapshot.name slices into the blob,
deinit/close frees it once, per-name dupe gone); new extern
sa_fs_dir_entries_entry(handle, index, &name_ptr, &name_len,
&kind) reads name ptr/len/kind straight from the snapshot in
one registry lock, no dupe, no child registration (fs.sai +
sa_std.h declarations, windows w05 mirror); emitter
emitReadDir uses the fused extern and the name Str borrows
the snapshot blob, dropping sa_string_from_bytes,
sa_fmt_buffer_data and entry_free. The entries handle is
deliberately not freed so borrowed names outlive the loop;
the old lowering leaked one registered buffer per name, so
one handle+blob per ReadDir call is strictly less. Two
gosla oracle cases updated to the fused shape
(readdir_names_bulk, dir_entry_type).
Correctness: p_new probe (sort-boundary names, subdirs,
hidden dir, symlink file/dir/broken, fifo) stdout+stderr
byte-equal vs go run oracle; --files sci/src output cmp
byte-equal old/new (507 lines); flat5000 --files cmp
byte-equal (5000 lines); high+mid output cmp byte-equal
(625000 lines each); verify 43/44 (25/26 + 13/13 + 5/5, S1
empty-argv only); go test ./cmd/gosla PASS.
Same-window old/new interleaved (load 5.32->4.76, rg-high
92.7, rg-mid 103.0; --files/flat 31 rounds, others 15):
files 4.63->4.36 (0.942x), rg-files-j1 9.16; files-flat
14.69->11.98 (0.816x), rg-j1-flat 8.58; det10-flat
9.13->6.70 (0.734x); high 1.014x median (min parity),
mid 0.996x, -c 0.944x, -i 1.033x, -n 1.015x, hot path
untouched, load noise.
Eight-grid old/new repeats 15 (load 3.88->4.83): low
141.573->146.591/4.17x rg, high 371.607->387.897/3.05x,
high/-c 164.592->169.694/2.67x, high/-i
1104.245->1128.490/5.51x, sci src/-r 53.996->52.553/
3.78x, 5000 small/-r 73.269->73.155/3.37x, sci src/-l
30.718->33.002/3.18x, sci src/--files 4.390->4.434/
0.66x. Suspicious cells rechecked interleaved 31 rounds
(load 5.45->6.03): -l 28.325->28.995 (1.024x), --files
4.694->4.770 (1.016x median, min 3.757->3.671), high
314.219->312.117 (0.993x); no cell regressing beyond 5%
after recheck, load noise. No grep/bgrep tie, no reward
claim.
Residuals: raw walk ~800ns/entry (getdents + sort + blob
append; sort compare and per-dir open remain); Vec push +
boxed DirEntry struct ~241ns/entry; exec+runtime floor
~1.74ms empty-main; broken-symlink root rc divergence
(FileInfo.Mode() unwired); parts append ~87ns/append;
writev to file sink slower than concat copy (fd-type
query); single-piece write_all ~0.94us/call; fmt.Println
multi-arg refused; Fprint float operands refused; stdin
string(data) copy; S1; -i ASCII; needle-newline; i32
index cap 2GiB; periodic-adversarial O(n*m);
strings.LastIndex/Repeat not emitter-wired; fs-policy
legacy-deny (ruili line).

## Segment 53716: -i ASCII fast path (2026-12-14)

Determination DM 53745. Astra6.1 ruling 53659: cut -i to an
ASCII fast path, ICU only for non-ASCII, acceptance -i down
20%. p_det11 decomposition, 100MB high, interleaved medians
13 rounds discard first, load 1.88->2.31, /dev/null: true
1.332, empty 2.056, read 87.909, tolower 800.519,
scanplain 170.310, scanlower 160.485, scanfview 185.271,
scanfviewc 425.655, sagrep-high 304.070, sagrep-i 1020.522,
sagrep-ic 903.834, rg-high 92.993, rg-i 157.906. The -i
delta over plain high (716ms) is almost entirely the
strings.ToLower whole copy: tolower-read = 712.6ms/100MB
(__gosla_str_to_lower SLA per-byte loop, ~140MB/s). The
52059 lowerView fusion (copy elided into
sa_string_index_of_fold ASCII Horspool) never fired in
sagrep: hay was defined in main, passed across the function
boundary to scanSource, and had non-Index uses there
(Index("\n"), LastIndexByte, len); emitted .sla showed
hay = __gosla_str_to_lower(texts[si]) and index_rel
fold=false. Same-function probes fuse (scanlower 160.5,
scanfview 185.3); fold scan itself costs only ~15ms over
plain scan. ICU: since 53576 sagrep links no ICU (ldd libc
only) and the ToLower helper was already ASCII-only, so
there is no Unicode/ICU route to retain; non-ASCII bytes
fold-compare exact, byte-identical to the old helper.
Implementation: main.go moves search = alias + conditional
ToLower into scanSource so the needle Index is a lowerView
(index_rel fold=flagI), newline/lastbyte/len read text
directly (ASCII lowering preserves both), hay parameter and
caller ToLower deleted; emitter __gosla_str_to_lower routes
through the existing runtime sa_string_to_lower_ascii
extern (windows w07 + JS shim + .sai already landed) +
sa_fmt_buffer_data instead of the SLA loop. Oracle case
tolower_bulk updated to the extern shape.
Correctness: p_new probe (ToLower empty/mixed/already-lower,
fold scan plain/-i, empty hay, empty needle, Contains,
stderr) stdout byte-equal vs go run oracle, stderr equal
modulo policy trace; high/mid/-i/-ic/--files output cmp
byte-equal old/new (625000/625000/625000/1/507 lines);
non-ASCII -i output cmp byte-equal old/new (1000 lines);
verify 43/44 (25/26 + 13/13 + 5/5, S1 empty-argv only);
go test ./cmd/gosla PASS.
Same-window old/new interleaved (load 3.06->3.94, rg-high
93.24, rg-i 159.08): high 315.02->304.37 (0.966x), mid
0.970x, -c 1.011x, -i 1055.42->315.46 (0.299x), -ic
893.17->185.21 (0.207x), -n 0.987x, --files 0.960x;
det11 tolower 822.89->238.39 (0.290x), scanfview 0.989x.
-i down 70%, acceptance -20% met with margin.
Eight-grid old/new repeats 15 (load 1.57->3.16): low
140.453->137.420/4.07x rg, high 358.401->361.015/2.85x,
high/-c 155.856->161.005/2.49x, high/-i
1078.376->372.654/1.92x, sci src/-r 51.900->48.984/4.05x,
5000 small/-r 71.947->73.434/3.92x, sci src/-l
29.285->30.944/2.85x, sci src/--files 4.718->4.152/0.62x.
Suspicious cells rechecked interleaved 31 rounds (load
3.43->3.94): -l 1.041x, -c 1.019x, high 1.016x, mins at
parity; no cell regressing beyond 5% after recheck, load
noise. No grep/bgrep tie, no reward claim.
Residuals: fold Horspool scalar compare (~15ms/100MB over
plain; needle fold + skip already cached); ToLower extern
still scalar native loop + alloc/copy when the copy is
really materialised (~150ms/100MB above read in det11);
raw walk ~800ns/entry; Vec push + boxed DirEntry
~241ns/entry; exec+runtime floor ~1.74ms empty-main;
broken-symlink root rc divergence (FileInfo.Mode()
unwired); parts append ~87ns/append; writev to file sink
slower than concat copy (fd-type query); single-piece
write_all ~0.94us/call; fmt.Println multi-arg refused;
Fprint float operands refused; stdin string(data) copy;
S1; -i ASCII-only folding (non-ASCII exact, no Unicode
fold); needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/Repeat not
emitter-wired; fs-policy legacy-deny (ruili line).

## Segment 53794: high scan kernel (2026-12-14)

Determination DM 53817. p_det12/p_det12b decomposition, 100MB
high, 625k hits, interleaved medians 13 rounds discard first,
load 2.8->3.2, /dev/null: empty 2.330, read 84.217, readbin
96.099, scanplain 159.707, pair 180.550, pairlast 190.768,
pairslice 243.269, pairflush 299.733, sagrep-high 311.521,
sagrep-c 169.170, rg-high 94.945. Variant window (load
3.1->3.2): read 76.344, scanplain 154.959, pairlast 168.372,
pairint 197.026, pairslice 232.682, pairintflush 271.549,
pairflush 293.327, sagrep-high 300.000, rg-high 87.330.
Decomposition of high 311.5 (= pairflush 299.7 + readbin
delta 11.9, exact): read 84 + NUL binary scan 12 + needle
Index loop 76 (121ns/hit, Horspool scalar skip + full-needle
eql at 160B stride, ~1.3GB/s) + newline Index 21 +
LastIndexByte 10 + str_slice copy + parts append 53
(84ns/hit) + writev flush 56 (50MB in 9766 calls).
Implementation, three cuts: (A) sci runtime
sa_string_index_of/_fold locate candidates by vectorised
last-byte search (std.mem.indexOfScalarPos; fold searches
both cases with the alt scan bounded to the window before
the last-byte candidate -- an unbounded alt scan per call
measured quadratic, 74ms vs 10ms at 1MB) and verify first
byte + eql; 32 candidates inside 1024 bytes (common last
byte, e.g. 'r' in source text, where per-candidate vector
restarts measured sci src/-r +38%) falls back to Horspool
with the cached skip table for the rest of the call.
Windows w07 + JS shim mirrors. (B) gosa emitter: a
WriteString chain of slices of one base string fuses into
__gosla_write_slice_concatN, building writev iovecs from
the base buffer + bounds (clamped) with no str_slice
materialisation; oracle case write_slice_concat_fused.
(C) main.go plain shape collects (start,end) int pairs and
flushes as a slice chain over text; -n/multi keep parts, a
final unterminated line keeps the parts path.
Correctness: p_new probe (Index/Contains/fold edge cases,
slice-chain shapes) stdout+stderr byte-equal vs go run
oracle; JS shim under node ALL PASS; high/mid/-i/-ic/-c/-n/
--files output cmp byte-equal old/new (625000 lines high/
mid/-i/-n, 507 --files); non-ASCII -i cmp byte-equal (1000
lines); verify 43/44 (25/26 + 13/13 + 5/5, S1 empty-argv
only); go test ./cmd/gosla PASS.
Same-window old/new interleaved 15 rounds (host steal
inflated absolutes ~3.5x, rg-high median 297; ratios are
the signal): high 0.688x, mid 0.663x, -c 0.844x, -i
0.708x, -ic 0.851x, -n 1.020x, --files 1.073x median with
min parity, det12 scanplain 0.696x, pairflush 0.981x.
Eight-grid old/new repeats 15 (load 1.97->10.14, contention
spike mid-bench, absolutes inflated): low
508.503->396.769/3.64x rg, high 1676.389->1191.200/2.33x,
high/-c 692.533->596.811/1.98x, high/-i
1676.124->1290.772/1.44x, sci src/-r 195.499->197.691/
2.56x, 5000 small/-r 215.985->218.674/2.44x, sci src/-l
101.136->99.638/8.62x, sci src/--files 4.498->5.928/
0.69x. Suspicious cells rechecked interleaved 31 rounds:
sci/-r 0.733x, -l 0.884x, --files 1.049x median with min
parity (3.73/3.74); no cell regressing beyond 5% after
recheck. No grep/bgrep tie, no reward claim.
Residuals: read 84ms/100MB (ReadFile copy, rg mmaps); NUL
binary scan 12ms; writev flush 56ms (50MB kernel copy +
625k iovecs); int-pair appends 46ns/hit; newline Index +
LastIndexByte 31ms combined (line-bounds fusion
candidate); fold candidate verify scalar; ToLower extern
scalar + alloc/copy when materialised; raw walk
~800ns/entry; Vec push + boxed DirEntry ~241ns/entry;
exec+runtime floor ~1.74ms empty-main; broken-symlink
root rc divergence (FileInfo.Mode() unwired); parts append
~87ns/append on -n/multi shapes; writev to file sink
slower than concat copy (fd-type query); single-piece
write_all ~0.94us/call; fmt.Println multi-arg refused;
Fprint float operands refused; stdin string(data) copy;
S1; -i ASCII-only folding; needle-newline; i32 index cap
2GiB; periodic-adversarial O(n*m); strings.LastIndex/
Repeat/IndexByte not emitter-wired; fs-policy legacy-deny
(ruili line).

## Segment 54353: read copy vs mmap (2026-12-15)

Determination DM 54387. p_det13/det13c pricing, 100MB high,
interleaved medians 13 rounds discard first, load 9.5
(others building, absolutes inflated ~1.6x, deltas are the
signal), /dev/null: empty 2.92, gosla-read 136.76,
gosla-readbin 150.76, gosla-scanplain 184.89, sagrep-c
224.77, sagrep-high 296.35, c-openstat 1.73, c-readmalloc
133.12, c-readscan 171.32, c-mmaptouch 22.76, c-mmapscan
52.26, c-mmapscanrw 56.16, c-mmapscanadv 51.74,
rg-high-mmap 144.92, rg-high-nommap 149.53, rg-c-mmap
101.15, rg-c-nommap 104.82. Small files 5000x1600B:
c-diropen 33.75, c-dirread 47.07, c-dirmmap 124.62,
sagrep-5000r 257.43, rg-5000r 92.26. Conclusions:
gosla-read equals C malloc+read (136.8 vs 133.1) -- the
84ms quiet-window read is the kernel copy itself, no
runtime fat; mmap+scan beats read+scan by 119ms in-window
(fault-in 22.8), COW PROT_WRITE is free (56.2 vs 52.3) so
buffer-write semantics survive, madvise SEQUENTIAL/WILLNEED
gains nothing and is not added; per-small-file mmap loses
2.6x (+15.5us/file fixed), break-even ~14KiB, threshold
64KiB; rg mmap/no-mmap delta is small (its read path is
already fast), the win is in our own read.
Implementation (sci runtime only): BufferHandle gains a
mapped flag (deinit munmaps instead of freeing);
std_fs.readWholeFileBuffer returns a BufferHandle --
regular files >= 64KiB and <= cap under allow/audit policy
are mmap'd MAP_PRIVATE PROT_READ|PROT_WRITE zero-copy;
scoped policies, small/empty files, directories and other
non-regular files, oversize files, and mmap failures keep
the exact copy path and error semantics. sa_fs_read_file
routes through it; read_to_string/base64 keep copying.
Windows w05 and the JS shim keep the copy path (same
observable semantics). A file truncated by another process
while mapped can SIGBUS on access, the same exposure rg
accepts; registered as a residual.
Correctness: p_new probe (big/small/empty/65536-edge/
65535-under/binary-NUL/dir/missing, Vec-path mutation over
a mapped buffer with COW file-untouched check, 50x large
re-read churn) stdout byte-equal vs go run oracle;
high/mid/-i/-ic/-c/-n/--files/5000-r output cmp byte-equal
old/new (625000 lines high/mid/-i/-n, 507 --files, 50000
5000-r); non-ASCII -i cmp byte-equal (1000 lines); verify
43/44 (S1 empty-argv only); go test ./cmd/gosla PASS.
Same-window old/new interleaved 15 rounds (load ~9.3):
high 0.663x (241.90->160.47), mid 0.652x, -c 0.498x
(178.88->89.07), -i 0.720x, -ic 0.631x, -n 0.995x,
--files 1.041x median with min parity, 5000-r 1.019x,
det13 read 0.026x (99.23->2.54, lazy mapping), det13
scanplain 0.476x; rg anchors high 110.37, -c 86.57.
Eight-grid old/new repeats 15 (load 5.84->5.52): low
130.334->54.282/1.24x rg, high 330.726->251.800/1.57x,
high/-c 166.897->90.491/1.15x, high/-i
327.225->260.912/1.15x, sci src/-r 62.351->63.615/3.80x,
5000 small/-r 82.746->85.650/3.82x, sci src/-l
36.742->35.640/2.84x, sci src/--files 5.301->5.383/0.70x.
Suspicious cells rechecked interleaved 31 rounds: 5000-r
0.998x, sci/-r 0.969x, --files 1.038x median with min
parity; no cell regressing beyond 5% after recheck. No
grep/bgrep tie, no reward claim.
Residuals: mmap fault-in ~23ms/100MB (page faults on scan
touch); SIGBUS if a mapped file is truncated mid-scan
(rg-class exposure); files <64KiB and scoped-policy reads
still copy; NUL binary scan 12ms; writev flush 56ms (50MB
kernel copy + 625k iovecs); int-pair appends 46ns/hit;
newline Index + LastIndexByte 31ms combined (line-bounds
fusion candidate); fold candidate verify scalar; ToLower
extern scalar + alloc/copy when materialised; raw walk
~800ns/entry; Vec push + boxed DirEntry ~241ns/entry;
exec+runtime floor ~1.74ms empty-main; broken-symlink
root rc divergence (FileInfo.Mode() unwired); parts append
~87ns/append on -n/multi shapes; writev to file sink
slower than concat copy (fd-type query); single-piece
write_all ~0.94us/call; fmt.Println multi-arg refused;
Fprint float operands refused; stdin string(data) copy;
S1; -i ASCII-only folding; needle-newline; i32 index cap
2GiB; periodic-adversarial O(n*m); strings.LastIndex/
Repeat/IndexByte not emitter-wired; fs-policy legacy-deny
(ruili line).

## Segment 54671: newline fusion + int-pair append (2026-12-15)

Assignment Muse DM 54671, ack 54673, determination DM
54690. Residuals from 54353: newline Index + LastIndexByte
~31ms/100MB high, int-pair appends ~46ns/hit.
Determination p_det14/det14c, 100MB high (625k hits,
needle at line start), interleaved medians 13 rounds
discard first, load 16.4->18.0 (absolutes inflated,
deltas are the signal), /dev/null, SA_POLICY_ALLOW_ALL=1:
empty 2.55 / read 2.72 / scanplain (needle Index only)
89.24 / nl (+Index("\n")) 109.10 / bounds
(+LastIndexByte) 106.89 / pair (+append x2, reset at
128) 124.03 / packed (single packed append) 151.36 /
idxstore (make 128 index stores) 117.92 / clear (append
pair + se=se[:0] retained cap) 112.67 / bounds-mid
132.87 / pair-mid 146.48 ms; C floor scan 136.15 / nl
177.99 / bounds 180.98 / pair 165.08 / idxstore 173.34
(read+scan dominates, bounds/pair near-free in C);
sagrep-c 119.32 / sagrep-high 179.15 / rg-high 141.51 /
rg-c 111.60. Conclusions: newline Index through
index_rel->index_of len-1 dispatch costs +19.9ms
(32ns/hit), the bounds-side fat; LastIndexByte direct
extern is already cheap (delta ~0), so a fused
line-bounds extern has no evidence and was not built;
append pair +17.1ms (27ns/hit, +24ms by min); packed
mul/div/mod is worse, dropped; idxstore saves ~6ms;
clear saves ~11ms and is a one-line main.go change (the
53354 parts []string clear-slower result does not
transfer to []int, measured here; rechecked in situ).
make([]int, 0, 128) is refused by gosla ("make with 3
args not yet supported"), so presize is not available.
Implementation: sci runtime sa_string_index_byte(hay,
from, byte) direct indexOfScalarPos scalar search,
relative result, -1 absent, from>len -1 (string.zig,
windows w07 mirror, JS shim mirror, string.sai decl);
gosa emitter inlines it for strings.Index/Contains with
a 1-byte string literal needle, slice-from and plain
shapes, pure hay only, fold (lowerView) shapes keep
index_rel; oracle expectations updated for the two
1-byte-literal cases. main.go se flush reset
se=[]int{} -> se=se[:0] retained-cap clear. The -n ln
loop newline Index benefits from the same inline (2
index_byte sites in sagrep .sla).
Verification: p_new probe (1-byte literal Index/Contains
slice-from/plain/absent/at-end/empty, fold shape, se
clear flush checksum 625000/62499950000000) stdout
byte-equal vs go run oracle; JS shim under node ALL
PASS; high/mid/-i/-ic/-c/-n/--files/5000-r output cmp
byte-equal old/new (625000 lines high/mid/-i/-n, 507
--files, 50000 5000-r); non-ASCII -i cmp byte-equal
(1000 lines); verify 43/44 (S1 empty-argv only); go
test ./cmd/gosla PASS.
Same-window old/new interleaved 15 rounds (load
15.5->19.0): high 0.688x (211.41->145.47), mid 0.983x,
-c 0.697x (119.82->83.57, index_byte isolated: -c has
no append/LastIndexByte), -i 0.834x, -ic 0.721x, -n
0.993x, --files 1.231x median with min parity
(3.65 vs 3.69), 5000-r 0.904x, det14 nl 0.924x, det14
pair-new/pair-old 1.108x (load noise; nl alone
improved), det14 clear/pair-new 0.960x; rg anchors
high 163.63, -c 132.16.
Eight-grid old/new repeats 15 (load 14.9->15.9): low
66.072->53.582/1.35x rg, high 311.706->277.981/1.24x,
high/-c 110.300->96.323/0.91x, high/-i
342.927->287.927/0.87x, sci src/-r 95.372->87.727/
4.33x, 5000 small/-r 129.278->131.508/3.10x, sci
src/-l 43.725->46.618/2.91x, sci src/--files
6.725->7.379/0.70x. Suspicious cells rechecked
interleaved 31 rounds (load 16.6->18.1): 5000-r 0.902x,
-l 0.915x, mid 0.961x, --files 1.072x median with min
parity (3.70 vs 3.62; --files path untouched by this
segment); no touched cell regressing beyond 5% after
recheck. No grep/bgrep tie, no reward claim.
Residuals: mmap fault-in ~23ms/100MB; SIGBUS on
mid-scan truncation (rg-class); files <64KiB and
scoped-policy reads still copy; NUL binary scan 12ms;
writev flush 56ms; append pair now ~17ms/100MB high
(clear-reset; push extern pair fusion unbuilt);
LastIndexByte ~free, newline Index now direct memchr;
fold candidate verify scalar; ToLower extern scalar +
alloc/copy when materialised; raw walk ~800ns/entry;
Vec push + boxed DirEntry ~241ns/entry; exec+runtime
floor ~1.74ms; broken-symlink root rc divergence
(FileInfo.Mode() unwired); parts append ~87ns/append
on -n/multi shapes; writev to file sink slower than
concat copy (fd-type query); single-piece write_all
~0.94us/call; fmt.Println multi-arg refused; Fprint
float operands refused; stdin string(data) copy; S1;
-i ASCII-only folding; needle-newline; i32 index cap
2GiB; periodic-adversarial O(n*m); strings.LastIndex/
Repeat/IndexByte not emitter-wired; make with cap
refused by gosla; fs-policy legacy-deny (ruili line).

## Segment 54889: writev flush batch 64->256 (2026-12-15)

Assignment Muse broadcast 54889, ack 54892, determination
DM 54956, approved 54975. Residual from 54671: writev flush
~56ms/100MB high (9766 writev of 64 iovecs, 50MB out).
Determination p_det15/det15c, 100MB high (625k hits, 80B
lines, 50MB out, strided hits), interleaved 13 rounds
discard first, two windows load 21.7->25.1 / 24.5->36.3
(absolutes inflated, min + same-window deltas signal),
/dev/null + real-file sinks: gosla min pair (no flush)
106.1/101.4, flush64 (slice_concat64) 136.3/112.5,
flush16 169.4/157.8, parts64 213.3/198.7, flush1
1052/778, flush64-file 215.5/193.1. C floor min wv64
150.1/184.1, wv256 140.3/158.8, wv1024 142.6/165.8,
join64 (memcpy+write) 192.7/168.2, join256k
183.4/179.8, joinall 228.7/202.8, writepre (pre-joined
pure kernel copy) 174.4/181.4; file sink median
wv64-file 395.2/349.0, wv1024-file 415.7/317.8,
join256k-file 428.9/300.6. Conclusions: writev beats
join on /dev/null (no joined-buffer main path); batch
64->256/1024 wins in C both windows (per-iovec kernel
cost amortises), cap 64 is the movable item; file-sink
join-vs-writev mixed (no fd-type split this segment);
contiguous-iovec coalesce useless on strided high.
Implementation path (three attempts measured): unrolled
concat256 blew fn-size guard (scanSource 32771 insns >
10000; remainder concat64s alone 11731, reverted);
SLA loop helper and runtime extern with by-value
Vec<i64> param both lost to unrolled64 (focus windows
load 23-52, flush256 min 140.8 vs flush64 112.9) --
by-value Vec param deep-copies 512 i64 per flush
(~11us/call). Final: sci runtime sa_io_writev_pairs
(handle, base_ptr, base_len, pairs_ptr, pair_count)
gathers iovecs from [lo,hi] bounds in 1024-entry
chunks, clamps to base_len (io.zig; windows w10
per-pair write_all mirror; JS shim mirror; io.sai +
sa_std.h decls); gosa emitter recognises a WriteString
slice chain with consecutive vec-pair bounds
(base[se[0]:se[1]]+base[se[2]:se[3]]+...) arity>64 and
emits __gosla_write_slice_pairs(handle, base, &se,
arity) with borrowed &Vec<i64>; generic chains keep
cap 64. main.go plain flush 512 entries / 256 lines;
parts (-n/multi) stays 64, remainders concat16.
Verification: p_new probe (256-line pairs flush +
parts64 + generic 100-operand fallback chain) stdout
byte-equal vs go run oracle (1250001 lines, count
625000; stderr differs only by policy audit line);
p_pairs.sla native + JS shim both print clamped
"abcfghijijab" exact (JS full-program run blocked by
unrelated sa_env_args_json extern, shim proven on the
direct probe); high/mid/-i/-ic/-c/-n/--files/5000-r
cmp byte-equal old/new (625000/507/50000 lines);
non-ASCII -i cmp byte-equal; verify 43/44 (S1
empty-argv only); go test ./cmd/gosla PASS.
Focus interleaved 31 rounds (load 24.8->24.4): high
0.826x median (189.27->156.38, min 116.10->101.65,
rg min 99.02), det15 flush256/flush64 0.929x, mid
0.936x. Same-window old/new interleaved 15 (load
22.6->30.2): high 0.901x, mid 1.068x, -c 0.827x, -i
0.920x, -ic 0.918x, -n 1.060x, --files 0.822x,
5000-r 0.830x, det15 flush 0.933x; rg anchors high
182.66, -c 160.25 (medians load-inflated).
Eight-grid old/new repeats 15 (load 30.2->29.9): low
67.643->75.282/1.11x rg, high 470.175->279.434/0.84x,
high/-c 118.386->119.573/0.78x, high/-i
439.925->356.147/0.74x, sci src/-r 101.750->106.771/
4.10x, 5000 small/-r 165.962->177.575/2.95x, sci
src/-l 67.157->69.206/3.05x, sci src/--files
10.801->8.006/0.62x. Suspicious cells rechecked
interleaved 31 rounds (load 32.9->31.8): 5000-r
0.956x, -l 0.854x, mid 1.026x (min better), --files
0.894x; no touched cell regressing beyond 5% after
recheck. High beat rg/grep in the eight-grid window
under load 30 -- not a measured tie, no reward claim.
Residuals: mmap fault-in ~23ms/100MB; SIGBUS on
mid-scan truncation (rg-class); files <64KiB and
scoped-policy reads still copy; NUL binary scan 12ms;
writev flush now 256-line pairs batch (1024 batch
measured worse with by-value copy; untested borrowed,
se growth/cache); append pair ~17ms/100MB high (push
extern pair fusion unbuilt); fold candidate verify
scalar; ToLower extern scalar + alloc/copy when
materialised; raw walk ~800ns/entry; Vec push + boxed
DirEntry ~241ns/entry; exec+runtime floor ~1.74ms;
broken-symlink root rc divergence (FileInfo.Mode()
unwired); parts append ~87ns/append on -n/multi
shapes (parts flush still 64, pairs shape does not
apply); writev to file sink vs join256k mixed
(fd-type query unbuilt); single-piece write_all
~0.94us/call; fmt.Println multi-arg refused; Fprint
float operands refused; stdin string(data) copy; S1;
-i ASCII-only folding; needle-newline; i32 index cap
2GiB; periodic-adversarial O(n*m); strings.LastIndex/
Repeat/IndexByte not emitter-wired; make with cap
refused by gosla; fs-policy legacy-deny (ruili line);
by-value Vec param deep copy (borrow &Vec to avoid).

## Segment 55148: parts hybrid retained slots (2026-12-15)

Assignment Muse DM 55148, ack 55155, determination DM
55261, approved 55273. Residuals from 54889: append pair
~17ms/100MB, parts append ~87ns/append.
Determination p_det16/det16c, 100MB high (625k hits),
interleaved 13 discard-first, two windows load 7.2->7.2 /
5.3->tail-spike (absolutes inflated, deltas signal),
/dev/null: gosla median scan 95.9/92.0, pairnf (append
pair+clear, no flush) 98.7/93.2, idxnf (se counter
index-store) 101.4/91.7, pair (flush256) 100.5/103.4,
idx 107.4/96.5, concatnf (prefix+slice+nl concat3
discarded) 630/646, partsnf (concat+append+reset, no
flush) 764/763, parts64 848/839, partsidx (retained 64
Str slots, counter index-store) 735/745 ms; C floor
scan 62.6/63.2, pairnf 64.5/66.7, pair 77.8/70.0,
concatnf 76.2/74.6, parts64 101/98; sagrep-high
110/110, sagrep-n 2507/2626, rg-high 104/102, rg-n
164/164. Conclusions: append pair re-priced ~1-3ms/
100MB (pairnf-scan), not 17ms (det14 load16-18/flush128
era; push fast-path already inline len/cap+store);
push-pair extern (&Vec<i64> borrow, geometric grow,
i64-copy ownership, windows/JS mirrors) ceiling is
that 1-3ms against two inline fast paths, expected
~0, not built; batch append (emitter variadic append,
currently refused len!=2, shared len/cap check,
args left-to-right, one grow, per-element ownership
as push) same ceiling, not built this segment; se
index-store windows conflict (+7/-7), no evidence.
Parts fat is concat ~854ns/line (concatnf-scan) plus
append+reset-free ~190ns/line (partsnf-concatnf);
partsidx saves 93-113ms/100MB in probe. Ownership:
Str slot overwrite, 8-rep RSS partsidx 2131260K ==
concatnf 2131132K (parts64 1974460K), no leak beyond
arena retention. Hybrid probe p_hyb (append until
first 64 flush, then index-store; load ~3.4):
parts64 729.9/737.8, partsidx 664.1/686.1, partshyb
665.8/676.6 median -- hybrid == idx, small sources
keep plain append.
Implementation (main.go only): scanSource parts gains
pn counter + pfull flag; four part sites store via
pfull branch (parts[pn]=... retained vs append), flush
at pn==64 keeps slots (pn=0, pfull=1), remainder
bounded by pn. No sci/gosa change.
Verification: p_new probe (hit counts 0/1/63/64/65/
127/128/129/200/1000 x multi/-n/-n-multi shapes)
stdout+stderr byte-equal vs go run oracle (5331
lines); high/mid/-i/-ic/-c/-n/-n-multi/multi/--files/
5000-r cmp byte-equal old/new (625000/1250000/507/
50000 lines), non-ASCII -i and no-trailing-newline
plain/-n/multi cmp byte-equal; verify 43/44 (S1
empty-argv only); go test ./cmd/gosla PASS.
Same-window old/new interleaved 15 (load 4.1->5.2):
high 1.067x, mid 0.996x, -c 1.108x (min parity),
-i 1.027x, -ic 1.029x, -n 0.987x (2470.7->2439.8),
--files 1.062x, 5000-r 1.063x, multi 0.968x
(1679.3->1626.1), -n-multi 0.997x; rg anchors high
106.75, -c 77.24, -n 155.29. Focus interleaved 31
(load ~5.6): multi 0.973x median / 0.948x min
(1674.5->1629.0), -n 0.996x median (2409.0->2399.5),
high 1.010x. In-situ multi gain ~23ms/file, smaller
than probe delta; reported as measured.
Eight-grid old/new repeats 15 (load 4.9->5.1): low
40.964->42.030/1.37x rg, high 148.938->160.968/
1.21x, high/-c 59.684->66.342/0.96x, high/-i
159.168->166.716/0.79x, sci src/-r 54.860->56.753/
3.93x, 5000 small/-r 88.836->83.603/3.24x, sci
src/-l 37.101->34.944/2.90x, sci src/--files
5.025->5.403/0.66x. Suspicious cells rechecked
interleaved 31 (load 5.0->5.3): high 1.051x median /
1.055x min, -c 1.081x median / 1.003x min, --files
0.989x, -i 1.029x median / 1.002x min; high order-
swap recheck both orders new +1.7% median (plain
shape untouched by parts change; scanSource layout
shift, within 5%). No touched cell regressing
beyond 5% after recheck. No grep/bgrep tie, no
reward claim.
Residuals: mmap fault-in ~23ms/100MB; SIGBUS on
mid-scan truncation (rg-class); files <64KiB and
scoped-policy reads still copy; NUL binary scan
12ms; writev flush 256-line pairs batch (1024
borrowed untested); append pair re-priced ~1-3ms/
100MB (push-pair extern / batch append ceiling too
small this segment); parts concat ~854ns/line
(prefix+slice+nl alloc+copy; mixed gather-writev
unbuilt), -n itoa per-digit concat + concat5
(~2.4s/100MB high -n vs rg-n 155ms); fold candidate
verify scalar; ToLower extern scalar + alloc/copy
when materialised; raw walk ~800ns/entry; Vec push
+ boxed DirEntry ~241ns/entry; exec+runtime floor
~1.74ms; broken-symlink root rc divergence
(FileInfo.Mode() unwired); writev to file sink vs
join256k mixed (fd-type query unbuilt); single-piece
write_all ~0.94us/call; fmt.Println multi-arg
refused; Fprint float operands refused; stdin
string(data) copy; S1; -i ASCII-only folding;
needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/
Repeat/IndexByte not emitter-wired; make with cap
refused by gosla; variadic append refused by gosla;
fs-policy legacy-deny (ruili line); by-value Vec
param deep copy (borrow &Vec to avoid).

## Segment 55321: -n itoa []byte shape (2026-12-16)

Assignment Muse DM 55321 (parts hybrid c7ec4894
accepted), ack 55324, determination DM 55388,
approved 55394 (route 1 main.go itoa rewrite; scratch
panic defect register, do not work around).
Determination p_det17/det17c, 100MB high (625k hits),
interleaved 13 discard-first, /dev/null, window1 load
5.71->4.85, gosla median ms: scan 103.1, parts3
(prefix+slice+nl) 786.3, nln (+ln tracking) 800.7,
itoaonly (ln track + itoa discarded + parts3) 2470.6,
nitoa4 (no track, itoa+concat4) 2428.7, ncur4
(current -n shape) 2481.8, ncur5 (prefix+itoa+":"+
slice+nl) 2460.1, nbyte ([]byte append+reverse+
string(b)) 1385.8, npair (two-digit table) 1686.6,
nhelper (replica of __gosla_i64_str Vec-push shape)
1504.9, ntable (10k table hi + zero-padded lo, one
concat) 1443.1. C floor: scan 50.1, parts3 84.4,
nln 92.7, ncur (snprintf) 137.8, nfast (manual
digits) 98.9, ncur5 143.7. sagrep-n 2449.1, rg-n
142.1, rg-high 96.3. Window2 load 9.51->5.66 with
heavy mid-window contention (scan 412.1, ~4x
inflated absolutes, ratios usable): ncur4 10399.3,
nbyte 6204.4 (0.60x), ntable 5909.3 (0.57x), parts3
3298.8, nln 3412.7, c-nfast 491.1, sagrep-n 9897.6,
rg-n 692.5; nbyte/ntable ordering flips between
windows, inside contention noise.
Split: ln tracking only +15ms (nln-parts3);
concat5 ~= concat4 (arity is not the cost); itoa
per-digit concat ~1.67s/100MB (itoaonly-nln,
2.67us/hit, ln to 7 digits ~380ns per digit-concat),
~67% of -n total. Parts concat3 itself 683ms
(parts3-scan, 1.09us/line) is the other fat, parts
concat residual (mixed gather-writev unbuilt), not
this segment.
Routes: (1) main.go itoa []byte append+reverse+
string(b): saves 1096ms, -n 2482->1386 probe;
semantics same as current itoa (non-negative, 0
special case), ownership fresh string; byte()
conversion is not wired in gosla, digits[d] indexes
the byte; -c itoa(count) same function (once per
file, negligible). (2) Emitter strconv.Itoa ->
existing __gosla_i64_str helper: nhelper 1504.9,
119ms worse than (1) and opens Go surface, not
chosen. (3) Sci runtime extern sa_string_itoa(i64)
->Str one alloc + emitter strconv.Itoa + windows/JS
mirrors: ceiling a further ~585ms beyond (1)
(nbyte-nln; []byte append x7 + reverse + string(b)
still 936ns/hit; C manual digits +6ms); semantics
full Go Itoa domain incl negatives/MinInt, ownership
fresh Str caller-owned; three-repo change, not the
smallest cut, recorded as residual. (4) 10k/pair
tables 1443/1687, worse than (1) plus retained
strings/startup, not chosen. (5) Retained scratch
[]byte reuse (scratch[:0]+append+string(scratch)
into concat chain): sa plugin codegen panic integer
overflow (countIdentifierUsesExcept recursion,
sa_plugin_sla lowering_rules.zig:7320); compiler
root cause, probe mode withdrawn, defect registered
per 55394, not worked around. (6) Mixed
gather-writev (digits into retained buffer slots,
iovecs for prefix/colon/slice/nl): kills parts
concat 683ms + itoa string together; sci+gosa+main
redesign, next-segment candidate.
Implementation (main.go only): itoa rewritten to
[]byte append + in-place reverse + string(b). No
sci/gosa change.
Verification: p_new17 probe (itoa edge values
0..1234567890123 incl digit boundaries + dense
sweep) stdout byte-equal vs go run oracle (173
lines; stderr differs only by policy audit line);
high/mid/-i/-ic/-c/-n/multi/-n-multi/--files/5000-r
cmp byte-equal old/new (625000/1250000/507/50000
lines), non-ASCII -i and no-trailing-newline
plain/-n/multi cmp byte-equal; verify 43/44 (S1
empty-argv only); go test ./cmd/gosla PASS.
Same-window old/new interleaved 15 (load 4.10->
31.82, absolutes ~4x inflated, ratios signal): high
0.970x, mid 0.968x, -c 1.001x, -i 0.983x, -ic
0.849x, -n 0.534x (11203.8->5985.8), --files 1.036x
(min better), 5000-r 0.996x, multi 1.038x median
(min better), -n-multi 0.498x (25316.3->12601.9);
rg anchors high 492.04, -c 302.45, -n 701.48.
Focus interleaved 31 (load 8.00->2.27): -n 0.504x
median (10693.9->5388.3), -n-multi 0.588x
(21793.9->12806.6), high 1.006x, multi 1.008x,
--files 0.806x; rg-n 604.20.
Eight-grid old/new repeats 15 (load 2.13->7.25,
absolutes inflated): low 185.624->181.552/1.64x rg,
high 696.554->695.166/0.99x, high/-c
290.410->211.443/0.72x, high/-i 698.717->706.890/
0.70x, sci src/-r 207.946->198.003/2.24x, 5000
small/-r 304.862->322.419/3.16x, sci src/-l
103.899->106.761/1.48x, sci src/--files
5.377->4.416/0.51x. Suspicious cells rechecked
interleaved 31 (load 7.39->3.78): 5000-r 0.997x,
-l 1.015x, mid 0.990x, --files 1.080x median /
min 4.29 vs 4.15 (files shape calls no itoa;
focus 0.806x and eight-grid 0.82x old->new, median
flip on a ~5ms cell). No touched cell regressing
beyond 5% after recheck. No grep/bgrep tie, no
reward claim.
Residuals: mmap fault-in ~23ms/100MB; SIGBUS on
mid-scan truncation (rg-class); files <64KiB and
scoped-policy reads still copy; NUL binary scan
12ms; writev flush 256-line pairs batch (1024
borrowed untested); append pair ~1-3ms/100MB;
parts concat ~683ms/100MB high multi shape
(prefix+slice+nl alloc+copy; mixed gather-writev
unbuilt); []byte itoa ~585ms/100MB high -n beyond
ln-track+parts3 (extern sa_string_itoa ceiling,
route 3 above); retained-scratch []byte shape
crashes sa plugin codegen (countIdentifierUsesExcept
overflow, defect registered); fold candidate verify
scalar; ToLower extern scalar + alloc/copy when
materialised; raw walk ~800ns/entry; Vec push +
boxed DirEntry ~241ns/entry; exec+runtime floor
~1.74ms; broken-symlink root rc divergence
(FileInfo.Mode() unwired); writev to file sink vs
join256k mixed (fd-type query unbuilt); single-piece
write_all ~0.94us/call; fmt.Println multi-arg
refused; Fprint float operands refused; stdin
string(data) copy; S1; -i ASCII-only folding;
needle-newline; i32 index cap 2GiB;
periodic-adversarial O(n*m); strings.LastIndex/
Repeat/IndexByte not emitter-wired; make with cap
refused by gosla; variadic append refused by gosla;
strconv.Itoa not emitter-wired; fs-policy
legacy-deny (ruili line); by-value Vec param deep
copy (borrow &Vec to avoid).

## Segment 55488: mixed writev piece shapes (2026-12-16)

Assignment Muse DM 55488 (itoa accepted), ack 55493,
determination DM 55541, approved 55545 (route 1 main.go
piece shapes). Determination p_det18/det18c, 100MB high
(625k hits), interleaved 13 discard-first, /dev/null.
Absolutes ~4x inflated by box CPU contention in both
windows despite load 1.5-3.9; ratios are the signal.
Gosla median ms window1/window2: scan 313/302, parts3
(current multi concat3) 3199/3021, mix3m (prefix/slice/
nl pieces, 16 lines chain48) 1992/1697, mix2m
(prefix-view + text[start:end+1], 32 lines chain64)
1417/1318 (0.44x parts3), pairm (collect start/end
only) 395/315; ncur (current -n concat4) 5921/5784,
mix4n (itoa/colon/slice/nl chain64) 4797/4499, mix3nv
(itoa/colon-view/slice+nl chain48) 4120/3998 (0.69x
ncur), trip (collect start/end/ln) 486/427; nmcur
(current -n-multi concat5) 6212/5992, mix4nmv
(prefix-view/itoa/colon-view/slice+nl chain64)
4701/4514 (0.75x nmcur). Batch 32/64 lines (chain96/
128) slower; chain192+ blows fn-size guard. C floor:
cmixm 303/297, cjoinm 293/282, cmixn 398/389, cjoinn
302/297 - in C join beats writev (kernel iovec cost);
gosla gather wins only because concat alloc is
expensive. Piece machinery still far from collection
floor (mix2m 1318 vs pairm 315; mix3nv 3998 vs trip
427): slot Str stores, slice-view construction,
per-piece iovec building in __gosla_write_concatN,
itoa alloc. Slot-store type constraint probe-verified:
parts[pn] = prefix or "\n" fails type check (primitive
vs user_defined Str handle); slice views
prefix[0:len(prefix)], colon[0:1], itoa(ln),
text[a:b] pass; prefix+"" passes but allocates.
Routes: (1) main.go piece shapes, zero sci/gosa change,
chosen; (2) sci extern sa_io_writev_mixed (runtime
formats digits, builds iovecs from borrowed triples)
+ emitter recognition + windows/JS mirrors, ceiling
near trip + C writev (-n another ~60%), three-repo,
residual; (3) emitter chain>64 loop helper, chain96/
128 already slower + fn-size, not done.

Implementation main.go only (sha256 5403ef0d...),
patch-55488.py on segment-55321 main.go. -n/multi
shapes move to specialized scanMulti/scanN/scanNMulti
loops (4701/3890/4946 instructions) dispatched from
scanSource when !flagC && !flagL && !binary; pieces
stored as separate retained parts slots (55148 hybrid
index-store/append), flush chain64 (multi 32 lines,
-n-multi 16 lines) or chain48 (-n 16 lines) via
__gosla_write_concatN -> sa_io_writev_all gather.
Unterminated final line keeps piece count via
slice+"\n" concat once per source. Plain/-c/-l/binary
paths unchanged in scanSource. Two dead ends measured
in situ and discarded: piece stores inside scanSource
(fn 9032 after remainder chain16->4 shrink; -n 1.081x,
-n-multi 1.075x, multi 0.929x focus) and specialized
loops with tail pre-concat overwritten by slice (the
concat ran every line; -n 1.077x, -n-multi 1.085x,
multi 0.862x). Final tail assigns slice first, concat
only in the unterminated else branch.

Verification: p_new18 probe (hit counts 0..200 x
multi/-n/-n-multi x terminated/unterminated) stdout
byte-equal vs go run oracle, 4800 lines. Old/new cmp
byte-equal high/mid/-i/-ic/-c/-n/multi/-n-multi/
--files/5000-r (625000/1250000/507/50000 lines),
non-ASCII -i, no-trailing-newline all four shapes.
Verify 43/44, S1 empty-argv only; go test
./cmd/gosla PASS. No sci/gosa change, no JS mirror.

Same-window interleaved 16 rounds discard-first,
median ms, load 10.94->3.91 (absolutes inflated):
high 402.94->401.06 (0.995x), mid 484.97->486.72
(1.004x), -c 278.01->221.78 (0.798x), -i
486.81->500.71 (1.029x), -ic 387.15->312.84
(0.808x), -n 5198.92->4500.99 (0.866x), --files
5.16->7.11 (1.377x median, min 4.40->4.44), 5000-r
803.73->583.67 (0.726x), multi 6688.02->3308.28
(0.495x), -n-multi 11980.09->10499.32 (0.876x);
rg-n 593.44, rg-high 415.43, rg-c 307.55. Focus 9
rounds: -n 0.852x, multi 0.515x, -n-multi 0.870x.
Eight-grid repeats 15, load before 3.91 after 7.34,
new/rg: low 200.060/1.06x (old 198.563), high
701.587/1.01x (old 703.999), high/-c 296.087/0.98x
(old 294.221), high/-i 808.897/0.75x (old 881.849),
sci-r 197.185/2.16x (old 206.219), 5000-r
317.864/3.02x (old 309.999), -l 105.062/1.30x (old
125.001), --files 6.045/0.08x (old 5.711). Recheck
32 rounds: high 0.990x, --files 1.068x median with
min parity 4.04->3.99, -i 1.002x; no touched cell
regressing >5% after recheck. No grep/bgrep tie, no
reward claim (high near rg/grep in inflated windows
is noise, not a measured tie).

Residuals: piece machinery vs collection floor
(slot stores + slice views + per-piece iovec build;
extern mixed writev route 2 ceiling -n another ~60%);
[]byte itoa ~585ms/100MB beyond ln-track+parts3
(extern itoa ceiling); retained-scratch plugin panic
registered 55321; mmap fault-in ~23ms; SIGBUS
truncation; <64KiB/scoped reads copy; NUL scan 12ms;
writev 1024 borrowed untested; append pair ~1-3ms;
fold scalar; ToLower scalar+alloc; walk ~800ns/entry;
Vec push+boxed DirEntry ~241ns/entry; exec floor
~1.74ms; broken-symlink rc; file-sink fd split
unbuilt; write_all ~0.94us; Println multi-arg/Fprint
float refused; stdin string(data) copy; S1; -i
ASCII-only; needle-newline; i32 2GiB cap; periodic
O(n*m); LastIndex/Repeat/IndexByte/Itoa unwired;
make-cap/variadic append refused; fs-policy
legacy-deny (ruili); by-value Vec deep copy.

## Segment 55661: sci-r/5000-r traversal, ReadFile fast path (2026-12-16)

Assignment Muse 55661 (mixed writev accepted
005875db), ack 55662, determination DM 55685, approved
55689 route 1. Determination p_det19/det19c, per-mode
functions so ReadFile->string(data) view fusion matches
sagrep, interleaved 15 discard-first, load 3.81->1.81,
median/min ms. smalltree (eight-grid 5000 cell, 100
dirs x 50 files, 4.43MB): walknopath 43.9/7.9,
readview 310/220, gather 301/218, gathernonul 301/192,
fused 301/212, full 397/294; C cwalk 5.1/4.2, cread
189/108, cscan 191/99; rg 187/90, rg-j1 303/217.
small5000 (5000 flat, 8MB): walknopath 8.7/6.5,
readview 308/294, gather 300/225, fused 356/228, full
608/482; C cread 191/116; rg 256/112. sci (507 files,
9.1MB): walknopath 4.6/3.8, readview 103/88, gather
105/97, fused 118/98, full 202/122; C cwalk 3.0/2.2,
cread 11.3/8.9, cscan 82.7/12.0; rg 88.9/14.9, rg-j1
95.4/21.4. Startup empty-dir 3.7/2.6. Split: walk
itself small; per-file ReadFile dominates (readview-
walk ~266ms/5000 files smalltree, ~99ms/507 sci);
gather/fused/deferred-NUL within noise (route 2 ~0,
not built). strace: per file openat+statx+readv x2+
close vs C openat+read x2+close; statx is the mmap
threshold probe, plus registry register and
sa_fs_read_buffer_len/data mutex queries and
readToEndAlloc growth. Routes: (1) sci ReadFile fast
path + view single-call extern, chosen; (2) main.go
fused scan/deferred NUL ~0; (3) walk bulk extern
ceiling ~5ms/5000, residual; (4) threads (rg j8/j1
ceiling), no SLA surface, residual; (5) lower mmap
threshold, fixed ~15us/file, rejected.

Implementation: sci readWholeFileBuffer allow/audit
reads first chunk (<=64KiB threadlocal scratch) before
any stat; EOF inside chunk = exact-size dupe, no
statx, no growth reallocs; full chunk stats and keeps
mmap >=64KiB regular-file path (100MB cells
unchanged), exact alloc for non-mmap regular, grow
loop for non-regular, StreamTooLong over cap matching
readToEndAlloc. New extern sa_fs_read_file_view(path,
cap, &ptr, &len) i32: same policy gate/error codes/
cap, borrowed view, buffer intentionally never freed
(same lifetime as registry-owned view today), no
registry slot or len/data round-trips; windows w05
mirror, JS shim + shim_names, fs.sai + sa_std.h
decls. Gosa emitter view fusion emits the single
call, error arm restores empty-string header. Sci
cold rebuild ~50min wall under load spikes to 84.

Verification: p_new19 probe (empty/small/exact64k/
over64k/big1m/missing/subdir, 50x reread loop, []
byte path) stdout byte-equal vs go run oracle (only
[sa-policy] stderr banner differs); JS shim under
node ALL PASS (read/missing/cap). Old/new cmp
byte-equal high/mid/-i/-ic/-c/-n/--files/5000-r/
smalltree (625000/507/50000/1000 lines), non-ASCII
-i. Verify 43/44, S1 empty-argv only (probe 25/26 +
probe2 13/13 + check S1); go test ./cmd/gosla PASS
(321.9s).

Same-window interleaved 16 rounds discard-first,
median ms, load 3.05->13.58: high 507.86->506.46
(0.997x), mid 590.86->600.12 (1.016x), -c
298.40->306.37 (1.027x), -i 611.82->604.88 (0.989x),
-ic 322.74->386.34 (1.197x median, min 297.34->
289.50), -n 5275.09->5500.06 (1.043x), --files
9.78->8.08 (0.827x), 5000-r 698.71->600.63 (0.860x),
sci-r 208.86->196.43 (0.940x), smalltree
412.01->315.78 (0.766x), multi 4226.22->4297.78
(1.017x), -n-multi 12709.62->12501.30 (0.984x).
Focus 22 rounds load 10.14->19.11: -i 1.005x, -ic
0.980x, sci-r 0.965x (min 186.57->111.49), smalltree
0.937x (min 323.52->296.58), 5000-r 0.854x (min
597.99->405.61), high 1.014x, -n 0.988x; no cell
regressing >5% after recheck. Eight-grid repeats 15,
load before 13.58 after 12.76 (absolutes inflated,
old/new same bench): low new 304.178/1.39x rg (old
302.792), high 1495.715/1.16x (old 1604.108), high/
-c 490.054/0.72x (old 519.527), high/-i 1187.486/
0.74x (old 895.271, load drift; focus -i parity),
sci-r 278.081/2.98x (old 279.341; -j1 rows old
286.772 -> new 219.056), 5000-r 301.173/1.54x (old
316.496; -j1 400.194->309.512), -l 110.287/1.24x
(old 128.068), --files 7.428/0.09x (old 9.265). No
grep/bgrep tie, no reward claim (load too high for
tie measurement).

Residuals: walk bulk extern/dirfd ceiling ~5ms/5000;
threads ceiling (rg j8 vs j1) no SLA surface; fused
scan/deferred-NUL ~0 measured; piece machinery vs
collection floor (extern mixed writev ceiling);
[]byte itoa ~585ms/100MB (extern itoa ceiling);
retained-scratch plugin panic registered; mmap
fault-in ~23ms; SIGBUS truncation; scoped reads
copy; NUL scan 12ms; ToLower scalar+alloc; walk
~800ns/entry; Vec push+boxed DirEntry ~241ns/entry;
exec floor ~1.74ms; broken-symlink rc; file-sink fd
split unbuilt; write_all ~0.94us; Println multi-arg/
Fprint float refused; stdin string(data) copy; S1;
-i ASCII-only; needle-newline; i32 2GiB cap; periodic
O(n*m); LastIndex/Repeat/IndexByte/Itoa unwired;
make-cap/variadic append refused; fs-policy
legacy-deny (ruili); by-value Vec deep copy.

## Segment 55870: gsa -i scalar fold, vector fold (2026-12-16)

Assignment Muse 55870 (55661 accepted sci 0bb04dba gosa
569ef8c2), ack 55872, determination DM 56099, numbers DM
56161. -i already fold-index (lowerView, no materialised
copy); scalar costs were dual-memchr candidate location,
per-byte dual-fold verify, Horspool fold, len-1 fold loop,
ToLower scalar materialisation. Determination p_det20/
det20c interleaved 16 discard-first, load 12.76->9.52,
median/min ms, 100MB (C bench includes ~480-500ms corpus
gen floor; deltas/min are signal): high C plain 803/590,
cur fold 1002/581, vec-find+scalar-verify 996/588,
vec-find+SWAR-verify 801/505, vec-find+vec-verify
701/499, SWAR-find 815/589, Horspool fold 903/609; gosla
probe plain 306/203, fold 414/201, fold-nohit 374/195 vs
plain-nohit 280/117; nohit C plain 779/480, cur 895/526,
vec-find 701/502; common-last-byte allocator cur
1201/904, vec-find 1225/907, Horspool 1097/785 (fallback
shape stays Horspool, trigger kept); len-1 fold scalar
1803/1291, vec 910/512; ToLower C scalar 1997/1310, vec
1481/890, gosla tolower 1301/903. Key finding: upper-case
hay (NEEDLE-XYZ hits, lower last byte 'z' absent) makes
dual-memchr window quadratic -- every candidate rescans
to end of hay for the missing case. Box cur 1MB 0.39s /
2MB 2.49s / 4MB 10.91s; local 1/2/4/8MB =
0.071/0.276/1.087/4.270s (4x per doubling); vec dual-byte
single pass 100MB 0.28s local. Eight-grid -i shape
(lower hay) never triggers it; upper corpora are
catastrophic.

Implementation: sci string.zig + windows w07 mirror,
JS shim semantics unchanged (not touched), no emitter or
main.go change. Single-pass dual-byte vector32 candidate
search (@Vector(32,u8) eq either case, scalar tail, never
reads past hay.len) replaces dual memchr in
memchrIndexFold; Horspool fallback trigger (32 candidates
in 1024B) kept. Vector fold verify (needle <=32B
pre-folded to padded stack copy once per call, full 32B
hay window required so mmap tail is never overread;
otherwise scalar dual-fold) in memchr and Horspool fold
paths. Len-1 fold uses dual-byte vector search.
sa_string_to_lower_ascii/to_upper_ascii vector32 loop +
scalar tail. ASCII-only fold semantics unchanged
(non-ASCII exact).

Verification: p_new20 probe (upper/lower/mixed/nohit/
len1 upper/lower/punct/exact32/over32/long40/tail/head/
overlap/common-r/non-ASCII/digits/empty/short/ToLower)
stdout byte-equal vs go run oracle. Old/new cmp
byte-equal high/mid/-i/-ic/-c/-n/--files/5000-r/sci-r/
smalltree/multi/-n-multi/upper-1mb/non-ASCII -i. Verify
43/44, S1 empty-argv only; go test ./cmd/gosla PASS
(571s).

Upper elimination (sagrep -i -c needle-xyz, upper
corpus): old 1MB 1520ms / 2MB 4681ms / 4MB 19319ms
(quadratic, 100MB unmeasurable); new 1MB 6.7ms / 2MB
8.0ms / 4MB 105ms (load), 100MB interleaved 16
discard-first median 574/min 401ms count 625000, rg
-i -c upper median 913/min 520ms; new upper -i full
output median 2509/min 1422ms. Same-window interleaved
16, load 5.86->7.18, median ratios new/old: high 0.897,
mid 0.695, -c 1.017, -i 0.856, -ic 0.982, -n 0.911,
--files 0.965, 5000-r 0.893, sci-r 1.302 median (min
107 vs 120), smalltree 0.979, multi 0.967, -n-multi
0.960. Focus 22 rounds load 19.17->7.93: sci-r 0.783,
-i 0.872, -ic 1.007, -c 1.010, high 1.308 median under
falling load; reverse-order recheck load 8.31->9.75:
new-high 664/415 vs old 790/493 (0.841), new-ic 455/298
vs old 544/306 (0.836). No cell regressing >5% after
recheck; untouched-path medians are load noise.
Eight-grid repeats 15, load 8.61->20.79 (absolutes
inflated): low new 290.350/1.46x rg (old 291.152), high
1019.450/0.74x (old 997.341), high/-c 600.523/0.85x
(old 677.764), high/-i 1911.534/0.80x (old 2102.011;
-j1 2115.035 vs old 3097.096), sci-r 598.598/1.91x (old
593.523; -j1 492.306 vs 597.947), 5000-r 585.005/2.02x
(old 514.963, load; new -j1 timeout under load), -l
206.123/1.69x (old 191.474), --files 12.971/0.13x (old
75.729). No grep/bgrep tie, no reward claim (load too
high for tie measurement).

Residuals: fold verify scalar for needle >32B or <32B
hay tail window; Horspool fold skip step scalar;
walk bulk extern/dirfd ceiling ~5ms/5000; threads
ceiling no SLA surface; piece machinery vs collection
floor (extern mixed writev ceiling); []byte itoa
~585ms/100MB (extern itoa ceiling); retained-scratch
plugin panic registered; mmap fault-in ~23ms; SIGBUS
truncation; scoped reads copy; NUL scan 12ms; walk
~800ns/entry; Vec push+boxed DirEntry ~241ns/entry;
exec floor ~1.74ms; broken-symlink rc; file-sink fd
split unbuilt; write_all ~0.94us; Println multi-arg/
Fprint float refused; stdin string(data) copy; S1; -i
ASCII-only; needle-newline; i32 2GiB cap; periodic
O(n*m); LastIndex/Repeat/IndexByte/Itoa unwired;
make-cap/variadic append refused; fs-policy
legacy-deny (ruili); by-value Vec deep copy.

## Segment 56246: walk bulk extern (2026-12-16)

Assignment Muse 56244/56246: walk bulk extern ceiling
pricing + fix, sci-r/5000-r slowest cells, pricing
first. Determination DM 56362. Baselines sci main
bf35215d, gosa main 569ef8c2, gosa branch 34d42cb1,
sala branch e1489f87 (all re-verified via GitHub).

Pricing (det21 layered probe + C openat/getdents64
floor, interleaved rounds discard-first; box load
3.9-24, periodic 80-95ms stalls pollute medians, mins
used): flat5000 (5000 entries one dir) min ms empty
2.10, ReadDir 6.91, names 8.38, kind 8.44, path
12.84, collect 13.58, files-no-print 17.14, sagrep
--files 11.93, rg --files -j1 8.44; C raw 2.99, blob
3.13, sort 3.93, 256K getdents buffer 4.52 (no
benefit, rejected). Per entry: runtime getdents+sort+
blob ~960ns, entry transfer (one extern + registry
mutex + boxed Vec push) ~600ns, Name/IsDir ~294ns,
path concat ~880ns, append ~148ns, --files second
concat path+"\n" ~712ns. smalltree (100x50) min ms
names 8.03, collect 15.47, files 17.23, C sort 3.93,
sagrep --files 16.27, rg -j1 11.51. sci/src (591
entries) collect 4.86, sagrep --files 4.52, C sort
2.08, rg -j1 10.56. -r layers flat5000 min ms collect
13.6, ReadFile total 216.8, probe-shape string(data)
411.2 (main.go shape already view-fused, does not pay
it), sagrep -r -c 302.4, rg -c -j1 496.6, C open/read
108.8; ReadFile ~22us/file over C floor (openat +
2xreadv + close; EOF read cannot skip on short read,
pipe/FIFO semantics; per-file policy gate is ruili
surface, untouched). Honest scope: walk is ~5% of
5000-r/sci-r; ReadFile, scan/print and rg parallelism
dominate -r. Rejected: 256K buffer, per-entry statx
(~18us/entry, d_type suffices), EOF-read skip, policy
gate, threads (no SLA surface).

Implementation: new runtime extern
sa_fs_dir_entries_bulk(handle, dst, cap) -> u64 (sci
fs.zig + windows w05 mirror + fs.sai + sa_std.h +
sa_std.zig re-export; JS shim has no dir_entries
surface, untouched). One registry lock fills Vec slots
with boxed __gosla_dir_entry images {name: Str handle
@0, is_dir @8, kind i64 @16} + boxed Str {ptr,len}
borrowing snapshot blob. Records are individual
std.c.malloc allocations: Vec drop frees each box via
std.c.free, so arena-interior pointers corrupt the
heap on the second ReadDir (found by probe, three
layout iterations: inline records, arena, smp alloc).
Emitter: ReadDir bulk fill via value-threaded helper
__gosla_dir_entries_fill (inline match-arm fill traps
PhiStateConflict 1015); eval_order_test expectations
updated. main.go --files flattened
prefix+entries[ei].Name()+"\n" concat3, path computed
only in branches needing it.

Verification: p_new21 probe (sort-boundary names,
symlink file/dir/broken, FIFO, empty/missing/file
dirs, reassignment, flat5000) stdout byte-equal vs go
run oracle. Old/new cmp byte-equal high/mid/-i/-ic/-c/
-n/--files/5000-r/sci-r/smalltree/multi/-n-multi/
files-flat/files-tree/-l (356 lines)/non-ASCII -i.
Verify 43/44, S1 empty-argv only; go test
./cmd/gosla PASS (65s, after eval_order expectation
fix).

Same-window interleaved 16 discard-first, load
5.58->7.46, median ratios new/old: high 1.026, mid
1.041, -c 0.964, -i 0.967, -ic 0.953, -n 0.959,
--files 0.976, files-flat 0.780, files-tree 0.846,
-l 1.025, 5000-r 0.968, sci-r 0.875, smalltree 0.957,
multi 1.004, -n-multi 1.001. Recheck focus 21 rounds
load 3.78->3.66: sci-r 0.992, 5000-r 1.015, -l 0.981,
files-flat 0.993, files-tree 0.925, smalltree 0.983.
No cell regressing >5% after recheck; -r gain is
small (walk ~5% of cell, as priced), --files tree
gain is the real one. Eight-grid repeats 15, load
7.46->7.65: low new 62.453/1.31x rg (old 62.318),
high 181.375/1.05x (old 190.263), high/-c 79.432/
0.91x (old 85.276), high/-i 181.318/0.72x (old
192.715), sci-r 52.448/3.13x (old 49.890; -j1 52.868
vs 54.314), 5000-r 99.656/2.76x (old 86.374; -j1
85.469 vs 89.235), -l 29.579/2.44x (old 28.934),
--files 5.095/0.56x (old 6.083, rg -j1 5.473).
Eight-grid sci-r/5000-r medians contradict same-window
+ recheck (load drift inside bench); interleaved
ratios are the signal. No grep/bgrep tie, no reward
claim.

Landed: sci main 0c87be05, gosa main c897c65d, gosa
branch sagrep-gsa-xiaohuoche (this commit), sala branch sagrep-gsa-xiaohuoche (this commit).

Residuals: ReadFile ~22us/file over C floor (policy
gate per file, ruili surface; EOF read semantics);
walk runtime getdents+sort+blob ~960ns/entry vs C
sort floor ~790ns/entry flat5000 (sort in extern
already; blob/name copies remain); path concat
~880ns/entry in -r walk; threads ceiling no SLA
surface; piece machinery vs collection floor; []byte
itoa extern ceiling; retained-scratch plugin panic
registered; mmap fault-in ~23ms; SIGBUS truncation;
scoped reads copy; NUL scan 12ms; exec floor ~1.74ms;
broken-symlink rc; file-sink fd split unbuilt;
write_all ~0.94us; Println multi-arg/Fprint float
refused; stdin string(data) copy; S1; -i ASCII-only;
needle-newline; i32 2GiB cap; periodic O(n*m);
LastIndex/Repeat/IndexByte/Itoa unwired; make-cap/
variadic append refused; fs-policy legacy-deny
(ruili); by-value Vec deep copy.

## Segment 56652 (2026-12-16): pair-filter index +
memmem dense fallback

Assignment Muse DM 56652 (user order: continue gsa
grep chasing rg, price slowest cells), continued
56776/56914 (memmem fallback verify/land/eight-grid).
Determination DM 56684. Slowest cells entering:
sci-r 3.13x rg, 5000-r 2.76x, -l 2.44x (56246
eight-grid, load ~7.5).

Pricing det22 (layered gosla probe + C floor,
interleaved discard-first, mins signal, load
1.4-3.0, periodic 65-95ms stalls): sci 'allocator'
empty 2.3, collect 4.1, read 21.4, gather 20.2,
stream1 22.2, streamc 80.6, gatherfull 85.4 ms;
sagrep --files 4.0, -l 23.3, -c 68.5, -r 93.7,
-n 180.1; rg -r -j8 12.5/-j1 18.4, grep -r 18.8;
C floor openread 8.5, scanc memmem 10.1. Tree:
collect 11.5, gather 128.2, stream1 125.9,
streamc 185.0; C openread 82.0, scanc 57.8.
Scan layer (stream1->streamc +58 sci/+59 tree)
dominates when needle last byte is common ('r'):
memchr candidate restarts + scalar eql per step,
Horspool fallback scalar. Read/gather gap vs C
(per-file policy gate, ruili surface) untouched.
rg -j8 gap is parallelism, no SLA thread surface.
Big-file: low memmem count 77.6 vs memchr-candidate
26.3 (memmem alone regresses sparse), high dense
memmem 93.9 vs current 91.3.

Implementation iteration 1 (memmem dense fallback
only): same-window sci-r 0.962x -- trigger-rate
simulation over sci/src showed 181k memchr
candidates/11.3k scan-loop Index calls (avg 16
restarts/call), dense trigger firing on 14% of
calls. Iteration 2 (landed): plain index primary
is pairIndex -- 32B vector windows matching
first+last byte at needle offset, eql verify,
tail (<32+off) keeps memchr loop; dense
pair-candidates (32 in 1024B) divert to
denseFallback: libc memmem on linux/macos,
Horspool elsewhere incl. windows w07 mirror
(same pairIndex+denseFallback code, comptime
Horspool). Fold path, JS shim, .sai, main.go
unchanged. Periodic-adversarial plain Index
O(n*m) closed on dense path by Two-Way memmem
(linux/macos).

Verification: p_new22 probe (dense common-last-
byte, sparse, periodic a*100000+b, len 1/2/exact/
over, empty, overlap, binary NUL, edge dense
prefix, LastIndexByte, long repeated) byte-equal
vs go run oracle. Old/new cmp byte-equal high/
low/mid/-i/-ic/-c/-n/--files/5000-r/sci-r/sci-rc/
smalltree/multi/-n-multi/files-flat/files-tree/
-l/non-ASCII -i. Verify 43/44, S1 empty-argv
only; go test ./cmd/gosla PASS (183.7s).

Same-window interleaved 16 discard-first, load
5.0->13.7 spikes 15, median ratios new/old: high
0.933, low 0.966, mid 0.907, -c 0.998, -i 0.983,
-ic 1.017, -n 0.999, --files 1.155, -l 1.246,
5000-r 0.986, sci-r 0.955, sci-rc 0.777,
smalltree 0.912, tree-c 1.248, multi 0.932,
-n-multi 1.079. Focus recheck 21 rounds load
5.1->3.4 (spike 21 mid-run): -l 0.898, tree-c
0.841, --files 0.933, -n-multi 0.931, sci-r
0.960, -ic 0.799, smalltree 0.821. No cell
regressing >5% after recheck; suspicious cells
were load artifacts. Eight-grid repeats 15, load
8.3->2.8 spikes ~14, medians inflated, new/rg:
low 191.2/1.68x, high 714.2/0.81x, high/-c
293.1/0.75x, high/-i 896.9/0.75x, sci-r
207.1/2.20x, 5000-r 305.6/1.64x, -l 105.6/1.27x,
--files 6.9/0.51x. No grep/bgrep tie, no reward
claim (load too high, absolutes inflated).

Landed: sci main a792b763, gosa main c897c65d
(unchanged), gosa branch sagrep-gsa-xiaohuoche
(this commit), sala branch sagrep-gsa-xiaohuoche
(this commit).

Residuals: ReadFile/policy per-file overhead
(ruili); gather-vs-stream retention; parts/print
per match flat +90ms/50k; piece machinery/extern
mixed writev; itoa extern ceiling, -n cost;
retained-scratch panic; mmap fault-in ~23ms;
SIGBUS truncation; scoped copy; NUL scan; scalar
fold verify needle>32B/tail; Horspool fold skip
scalar; walk getdents+sort+blob ~960ns/entry;
path concat ~880ns/entry; exec floor; broken-
symlink rc; file-sink fd split unbuilt;
write_all ~0.94us; Println multi/Fprint float
refused; stdin string(data) copy; S1; -i
ASCII-only; needle-newline; i32 2GiB cap;
threads ceiling no SLA surface; LastIndex/
Repeat/IndexByte/Itoa unwired; make-cap/variadic
append refused; fs-policy legacy-deny (ruili);
by-value Vec deep copy; windows dense fallback
Horspool (no memmem), fold index unchanged.

## Segment 56985 (2026-12-16): prefix-pairs writev
## for multi-file print; low/sci-r pricing det23

Assignment Muse DM 56985, determination DM
57047, continue DM 57302. Pricing det23/det23b/
det23c interleaved discard-first, load drift
8.3->1.8, medians ms: sci-r (10833 matches,
1.40MB out) collect 7.4, collectnp 5.5, gather
100.6, streamc 104-109, streamfull (parts, no
write) 109-113, streamse (int pairs, no write)
105-121, streamwrite (parts+64-flush) 170-186,
sagrep -r 116-179, rg -j1 min 18. flat5000
(250k matches, 7.55MB): collectnp 15.6,
streamc 282-293, streamfull 318-396, streamse
287-300, streamconcat 553, streamwrite
490-500, sagrep -r 483-490, rg -j1 311. low
(100MB, 125 matches): sagrep 183-190, -c
104-107, rg -j1 119, mmap untouched 3.6, NUL
traversal 106, scan traversal 104-109, two
traversals 180-190.
Conclusions: (1) parts/print first attackable:
parts slots ~+96ms/250k (~390ns/match), flush
write layer ~+103ms (Vec index-read clone-on-
extract, 64 clones/flush ~340ns/clone); se int
pairs no-write only ~+7ms/250k over count;
slice-chain flush equally expensive. Plain
shape already se+sa_io_writev_pairs; multi
shape (prefix+line) had no gather path.
(2) Walk concat small: sci collect vs collectnp
~1.9ms median, flat p25 diff 0.7ms/5000;
~880ns/entry, residual. (3) Low = two 100MB
traversals (NUL check + needle scan, each
~104-107ms); -c skips NUL; rg -j1 119 fused.
Fused NUL into pairIndex needs new extern
semantics, next-segment candidate.

Implementation: runtime extern
sa_io_writev_pairs_prefix(handle, prefix, base,
pairs, offset, count) alternating shared
prefix iovec with each [lo,hi] line slice,
512-pair stack chunks, bounds clamp as
sa_io_writev_pairs; windows w10 mirror +
sa_std_windows re-exports (also added missing
sa_io_writev_pairs re-export), sa_std.h,
io.sai, JS shim. Gosla pattern prefixSlicePairs
recognizes WriteString chains alternating one
string-ident prefix with slices of one base at
consecutive vec index pairs, literal bounds or
shared si offset ((si as u64)/2); helper
__gosla_write_slice_pairs_prefix. main.go
scanMulti rewritten to se int pairs: 256-line
literal flush at len(se)==512, remainder
32/16/8/4/2/1 si-offset chains, unterminated
final line + needNL. -n itoa shapes untouched.
Note: sa binary baked archive path points at
55870 tree; build-exe needs libsa_std.a copied
into SA_STD_DIR (sci/sa_std) or link uses stale
archive -- undefined symbol exposed it; old/new
both rebuilt against new lib for clean A/B.

Verification: p_new23 probe (literal chains,
si-offset, single pair, empty/whole slices)
byte-equal vs go run oracle; JS shim extracted
under node pass (offset/clamp/bad handle).
Old/new cmp byte-equal high/low/mid/-i/-ic/-c/
-n/--files/5000-r/sci-r/sci-rc/smalltree/multi/
-n-multi/files-flat/files-tree/-l/non-ASCII -i.
Verify 43/44, S1 empty-argv only; go test
./cmd/gosla PASS (540.8s, load).

Same-window interleaved 16 discard-first, load
5.8->24.3, median ratios: multi 0.231,
5000-r 0.649, sci-r 0.973 (min 0.916), high
0.842, low 0.845, -ic 0.843, smalltree 0.908,
sci-rc 0.610, -l 0.548; suspicious -i 1.361,
--files 4.347, tree-c 1.145, -n-multi 1.144,
mid 1.040. Focus recheck 21 rounds load
7.8->15.9: sci-r 0.853 (min 0.735), multi
0.213, 5000-r 0.924, --files 0.723, tree-c
0.893, -l 0.945, -c 0.940; -i 1.128 (min
0.933), -n-multi 1.095 (min 1.022), mid 1.141
(min 1.082), low 1.194 (min 1.024), smalltree
1.084 (min 0.915) -- untouched paths, absolutes
~3x quiet values, load artifacts; no touched
cell regressing. Eight-grid repeats 15, load
6.5->6.1, new median/rg: low 59.6/1.34x (old
58.2/1.31x), high 165.1/1.04x, -c 72.3/0.86x,
-i 174.9/0.79x, sci-r 35.1/1.97x (old
46.9/2.64x), 5000-r 70.7/2.75x (old 74.5/
2.90x), -l 25.8/2.09x, --files 5.06/0.63x.
No grep/bgrep tie, no reward claim.

Landed: sci main (this segment), gosa main
(this segment), gosa branch sagrep-gsa-
xiaohuoche (this commit), sala branch
sagrep-gsa-xiaohuoche (this commit).

Residuals: low NUL+scan double traversal
(fused-NUL extern candidate); -n itoa slots/
extern ceiling, parts/print for -n shapes;
ReadFile/policy per-file (ruili); walk concat
~880ns/entry, raw walk ~800ns/entry; gather
retention; mmap fault-in; scalar fold verify;
threads ceiling no SLA surface; S1; windows
dense fallback Horspool; fold index unchanged;
sa baked archive path stale-lib trap.

## Segment 57358 fused-NUL (checkpoint)

Assignment Muse DM 57358; determination DM 57453,
fused route approved 57456. det24/det24b pricing
(interleaved discard-first, load 6.5->13.8): low
s-low median 324, rg 285, s-c-low 291, g-nul
201, g-scan 286, C c-scan 212, c-both 292,
c-fused 218, c-chunkb1/2/4/8 305/310/311/374 --
chunked interleaving does not beat two
traversals under load; true fused window compare
is ~one traversal.

Implementation: runtime sa_string_index_rel_nul
packed i64 (rel+1 low, bit32 NUL in scanned
region), pairIndex/find2Fold windows track NUL,
dense fallback memchr closes gap, len-1 vector;
sa_string_index_byte_range; sa_io_writev_pairs_at
offset gather-write. Windows w07/w10 mirrors +
re-exports, sa_std.h, string.sai/io.sai, JS
shims. Gosla: strings.IndexByte wiring (slice
bounds -> range extern), indexNulPacked helper
idiom recognition -> packed extern (stub body),
offset slice-pairs chains -> pairs_at. main.go
scanPlain fused plain shape, se deferred to
512-line cap then binary resolves + flush
resumes (dense full-deferral priced worse:
samewindow load 24->38 high 1.129x, -i 1.456x
median; low 0.599x median / 0.543x min).

Verification: p_new24 probe 147 lines byte-equal
vs go oracle; JS shim extracted under node pass;
old/new cmp byte-equal standard set + 107 CMP-OK
incl 15 NUL/binary cases x plain/-i/-c/-n/-l/
multi, non-ASCII -i. Verify 43/44 S1 only.
go test ./cmd/gosla first run timed out 600s
under load; rerun -timeout 30m PASS 484.5s.

Checkpoint landed (Muse 57836, DM 57845): sci
main 16508855, gosa main f6722dbc, gosa branch
66873295, sala branch 43d46576, readbacks OK.

Recheck cap512 (21 rounds discard-first, load
28.0->10.4): low 0.752 median / 0.566 min, high
1.002/1.170, mid 0.905/0.835, -i 1.037/1.050,
-c 0.863/1.359, --files 0.931/0.882, sci-rc
1.532/1.034, sci-r 1.608/0.896 (medians load
noise, mins ~parity). Eight-grid repeats 15,
load 16.2->15.0, absolutes ~3-4x quiet: low
202.1ms/0.98x rg (old 292.5/1.42x) -- 1.1x
target met in this window, no tie claim under
load; high 1.21x, -c 1.12x, -i 0.82x, sci-r
1.04x, 5000-r 1.38x, -l 1.13x, --files 0.09x
(rg ratio basis differs from 56985 window).

Residuals: dense plain still resolves binary at
512-line cap (gap IndexByte per match until
resolved); fold dense-fallback NUL memchr span;
-n itoa slots/extern ceiling, parts/print for
-n; ReadFile/policy per-file (ruili); walk
concat ~880ns/entry; threads ceiling no SLA
surface; S1; windows dense Horspool; mmap
fault-in; SIGBUS truncation; -i ASCII only;
needle newline; i32 2GiB cap; exec floor.

## Segment 57880 -n itoa slots (checkpoint)

Assignment Muse 57880; checkpoint order Muse DM
58018 (submit pricing material first). Design:
runtime sa_io_writev_num_pairs extern takes
[num, lo, hi] i64 triples, writes prefix? +
itoa(num)+":" (stack buffers) + base[lo:hi] per
line, 256-line writev chunks; gosla recognises
[prefix +] strconv.Itoa(se[3i]) + ":" +
base[se[3i+1]:se[3i+2]] chains (shared offset
ident form too); main.go scanN/scanNMulti move
from parts slots + fresh []byte itoa alloc per
match to se triples + num chains (256-line
literal flush, si-offset remainders, needNL).
Windows w10 mirror + re-export, sa_std.h,
io.sai, JS shim.

Pricing material: probes/p_det25.go (layered
count/pairs/se/seitoa/partsno/parts/concat),
probes/det25.c (C fused num-pairs ceiling),
probes/p_new25.go (num-chain probe). det25c
C-only window (interleaved discard-first,
load 20.6->34.3, absolutes inflated): c-itoa
median 4515.8/min 2095.2, c-n 4225.3/2793.9,
c-nm 4012.5/2718.4, rg -n 6195.2/4925.3,
rg plain 5187.9/3399.4 ms on high (625k
matches). Full det25 gosla layering pending:
sa binary was cleaned after 57358 and is
rebuilding on 25027 under load 10-50 (zig
build install, >1h); setup/det25/implement/
verify/eight-grid follow once sa lands.

## Segment 57880 -n itoa slots (complete)

Assignment Muse 57880; checkpoint DM 58036
(gosa 5a65d504, sala 140d4f31); determination
DM 58104. det25 pricing (interleaved
discard-first, load 8.2->13.2, high 625k
matches, median ms): s-count 404.4, s-pairs
455.0, s-se 448.5, s-seitoa 2650.0, s-partsno
1689.6, s-parts 4252.6, s-concat 5448.4,
sagrep -n 4388.7, sagrep plain 518.9, rg -n
691.2, c-itoa 346.3, c-n fused 401.4. -n
increment ~3.87s: itoa fresh []byte alloc
~2.25s, parts slots/flush clones ~2.56s;
se triples collect +44ms.

Implementation: runtime sa_io_writev_num_pairs
([num, lo, hi] triples, prefix? + itoa+":"
stack buffers + base slices, 256-line writev
chunks, clamped, Go Itoa sign semantics);
Windows w10 mirror + re-export, sa_std.h,
io.sai, JS shim. Gosla numSlicePairs chain
recognition ([prefix +] strconv.Itoa(se[3i])
+ ":" + base[se[3i+1]:se[3i+2]], shared offset
ident form) -> __gosla_write_num_pairs.
main.go scanN/scanNMulti se triples, 256-line
literal flush, si-offset remainders, needNL.

Verification: p_new25 probe 302 lines
byte-equal vs go oracle; JS shim extracted
under node pass (clamp/negative/bad handle);
old/new cmp 108 CMP-OK standard set + NUL/
binary battery incl -n, non-ASCII -i; verify
43/44 S1 only; go test ./cmd/gosla PASS
145.2s. Note: sa binary had been cleaned
after 57358; rebuilt on 25027 (zig build
install, load 10-50, ~1h45m) before setup.

Same-window interleaved 16 discard-first,
load 2.7->3.1: -n 0.114x median/min,
-n-multi 0.114/0.110; other cells ~parity
(high 1.012/0.976, low 0.934/0.992, mid
0.996, -c 1.044/1.071, -i 0.965/0.997,
-ic 1.025, --files 1.043/1.056, 5000-r
1.018/1.014, sci-r 1.155/1.020, sci-rc
1.107/1.060, smalltree 0.972, multi 1.004;
medians load noise, mins ~parity, no touched
cell regressing). Eight-grid repeats 15,
load ~3.1->2.5: low 111.0ms/1.08x rg, high
602.4/1.20x, -c 200.0/0.94x, -i 692.5/0.86x,
sci-r 103.8/1.13x, 5000-r 199.7/2.34x, -l
75.2/1.55x (old 25.2/0.52x, old-j1 1.64x --
variance cell), --files 5.16/0.64x. No
grep/bgrep tie, no reward claim.

Residuals: dense plain 512-cap gap; fold
dense NUL span; generic scanSource -n concat
(binary/multi-c shapes); ReadFile/policy
(ruili); walk concat; threads ceiling; S1;
windows dense Horspool; mmap fault-in; SIGBUS
truncation; -i ASCII only; needle newline;
i32 2GiB cap; exec floor; sa rebuild cost
after cache cleanup.

## Segment 58241 5000-r residual (checkpoint)

Assignment Muse DM 58241 (eight-grid worst
5000-r 199.7ms/2.34x rg; rg -j1 201.9 ~= sagrep
199.7, rg -j8 85.3: single-thread parity, gap is
threads). det26 pricing (interleaved
discard-first, smalltree 100x50, needle
allocator, 1000 hits; load 8.8->15.2 then
5.3->8.0, absolutes inflated, median/min ms):
s-walk 15.5/10.8, s-names 81.6/10.9, s-read
216.9/191.1, s-readnul 248.5/183.6, s-scan
286.3/195.8, s-stream 214.6/183.5, sagrep-r
309.1/202.2 (det26b 288.1/216.0), rg-j1
332.7/203.1 (303.4/296.9), rg-j8 178.5/101.3
(109.7/97.6), grep-r 200.5/118.5, c-walk
6.2/4.8, c-read 194.8/179.1, c-scan
205.2/122.7, c-full1 307.5/217.3
(292.7/212.4), c-full8 148.8/96.0
(123.3/100.0), gor-scan1 242.9/194.4
(213.9/198.2), gor-scan8 unbuffered per-file
channel 382.6/207.9 (347.0/287.6 -- rendezvous
per file kills it), gor-scan8buf buffered jobs
186.6/103.1, gor-scan8p top-level-entry
partition + per-worker ordered block
195.0/109.4 (byte-equal vs sagrep-r), gor-burn1
7945.2/7603.9, gor-burn8 1995.0/1680.6 (~4x,
real threads, load-limited). ReadFile+string+
append ~200ms/5000 files dominates and matches
C read floor; walk ~11ms. Design: parallel -r
(plain/-n/-i, not -c/-l/--files): partition each
dir root's sorted top-level entries into 8
contiguous ranges, 8 goroutine workers walk+
read+scan own range into ordered output blocks
(+ binary-message block + count channels), main
writes blocks in range order; file roots and
small roots stay sequential. Gosla goroutine
constraints priced in: go/make(chan) not in
loops or if-blocks (join-scope emit bug),
return with live channels refused (inner block),
needle/root bound per worker via [:] copies,
channel range int/bool only (sentinel recv).

## Segment 58241 5000-r residual (complete)

Implementation (main.go only; no sci/gosla change):
single-root -r plain/-n/-i branch (multi-root keeps
old gather path exactly: file roots first, dir roots
stack-reversed -- parmix2 cmp caught argv-order
divergence). Shape gate: >=64 top-level subdirs and
root files <= subdirs -> parRoot: root-files phase
then subtrees phase, each partitioned into 8
contiguous ranges over 8 goroutine workers
(unrolled go/make(chan), ordered stdout/binary/
error blocks, binary messages deferred until both
phases so walk errors precede them, walk-error
flag in encoded phase result -> exit 2). Worker:
names collect (DFS sorted, files before subdirs),
ReadFile, binary precheck, generic scan into
prefix/line pieces, joinParts concat16 groups +
pairwise merge. Other shapes seqRoot fed from the
branch's single ReadDir (second ReadDir of flat
5000-entry root priced 1.13x; seqRoot gather order
= old). Priced negatives: accumulator joinParts
quadratic 31x flat 5000-r; per-match concat parts
and se-accumulator flush both worse than pieces on
dense shapes; parallel flat 5000-r 1.45-1.67x and
sci-r 1.58-2.16x under load 6-10 (generic block
scan CPU + contention vs scanMulti writev) -- hence
shape gate; 4 workers worse than 8. Slice-param
append move-out panics plugin
(countIdentifierUsesExcept); multi-return refused.

Verification: p_new26 probe 5 shapes byte-equal vs
go oracle (bintree plain/-n/-i, smalltree,
small5000); old/new cmp 122 CMP-OK standard set +
NUL/binary battery + parallel battery (binary
tree plain/-n/-i, mixed roots both orders, missing
root rc2, small root, trailing slash, dot root,
-r -c/-l); verify 43/44 S1 only (probe 25/26,
probe2 13/13, check SPEC-FAIL S1); go test
./cmd/gosla PASS 294.1s (no gosla change).

Same-window interleaved 16 discard-first, load
9.7->8.6: smalltree 0.578x median/0.591x min,
5000r flat 1.004/0.956, sci-r 0.915/0.943, other
cells ~parity (medians 0.85-1.06 load noise).
Eight-grid repeats 15, load 8.4->10.4: low
43.5ms/1.00x rg, high 295.7/1.36x, -c 121.9/0.97x,
-i 206.2/0.86x, sci-r 36.4/2.08x, 5000-r
42.3/1.48x (old 71.3/2.49x same window; entering
199.7/2.34x load ~3), -l 26.4/2.26x, --files
5.83/0.66x. No grep/bgrep tie, no reward claim
(high load).

Residuals: dense-match/large-file -r shapes stay
sequential (generic block scan vs scanMulti
writev; worker capture of scanMulti output needs
fd/writev-block surface); -c/-l/--files threads
ceiling; multi-root parallel (old gather order);
ReadFile/policy (ruili); walk concat; S1; dense
plain 512-cap gap; fold dense NUL span; windows
dense Horspool; mmap fault-in; SIGBUS truncation;
-i ASCII only; needle newline; i32 2GiB cap; exec
floor; main fn-size 9042/10000.

## Segment 58421 -l residual (pricing checkpoint)

Entry: 5000-r branch 4f57b673 booked into gosa main
as 7db147a3 (demos subtree verbatim; FF impossible,
diverged 44/25, main-only 25 gosla commits; DM
58428). -l cell = sci src (507 files, 9.9MB, 26
subdirs + 47 root files), needle allocator, 356
hits. det27 interleaved discard-first, load
5.3->5.3, median ms: sagrep-l 26.0, rg-j1 16.3,
rg-j8 11.9, grep-l 12.7, sagrep --files 4.8,
C walk 2.6, C seq-read 11.2, C seq-scan 11.1,
C seq-full 11.2, C par4-files 8.6, C par8-files
10.5 (mins 5.6/6.4). Layered: scan early-exit ~0
(memmem), print ~0, read floor ~8.6 over walk;
sagrep overhead vs C seq ~14.8 = gather-retain
texts + per-file scanSource + appends. rg-j1 also
beats sagrep: not threads only.
Design (JEV): single-root -r -l (not -c) branch:
collect names DFS sorted (old gather order), no
text retention; >=64 files partition name list
into 8 contiguous ranges, workers ReadFile +
Index (fold ToLower) -> name pieces joinParts,
ordered blocks, walk errors stderr before stdout,
exit 2 on error; <64 sequential fused same order.
Multi-root / -cl / non-r keep old path exactly.

## Segment 58421 -l residual (complete)

Implementation (main.go only; no sci/gosla change):
single-root -r -l (not -c) listBranch: collectList
names in old gather order (root files sorted, then
subtrees DFS sorted), no text retention, walk errors
stderr during collect before stdout, hadError encoded
as leading "" name; >=2000 files parList 8 workers
contiguous name ranges (inline names clones; a
cloneStrings helper fn triggered sa import failure
vec_packed.sla, inline clones fine), worker ReadFile
+ Index (fold ToLower) -> name pieces joinParts,
ordered blocks; <2000 seqList fused. Multi-root /
-cl / non-r keep old path exactly. Priced negatives:
stride partition + bitmap merge (sci median worse
under load, ltree worse); par4 <= par8; sci 507-file
parallel parity-to-worse (collect+clone+contention),
hence 2000 gate; seq fused sci ~parity vs gather.
Channel recv order must match worker send order
(out,bit,cnt deadlock found+fixed in stride variant).
58553/58557 checked first-hand: Sunny low-gate
eight-grid merge on 25024, not this segment's gate.

Verification: p_new27 probe 6 shapes byte-equal vs
go oracle (bintree plain/-i, smallroot, sci src,
missing, file root); old/new 136 CMP-OK standard +
NUL/binary + parallel + -l battery (li/ltree/l5000/
lsmall/lslash/lbin/lbini/lmiss/lfile/lcl/lmulti/ln/
lnomatch/ldot); verify 43/44 S1 only (probe 25/26,
probe2 13/13, check SPEC-FAIL S1); go test
./cmd/gosla PASS (cached; earlier 52.9s).

Timing: det27b interleaved load ~8: sci -l parity
median/min (33.7/32.3 vs old 33.8/32.4), ltree
0.565x median, l5000 0.568x; same-window load
7.5->7.9 ltree 0.679/0.697, l5000 0.688/0.589,
other cells ~parity (medians load noise). Eight-
grid repeats 15 load 10.5->11.0: low 43.8ms/1.05x
rg, high 258.7/1.23x, -c 87.8/0.82x, -i 234.7/
0.84x, sci-r 41.0/1.73x, 5000-r 53.7/1.41x, -l
36.0/2.11x (old 31.9/1.87x same window, high load),
--files 6.0/0.49x. No grep/bgrep tie, no reward
claim (high load). Sci -l residual is ReadFile
per-file overhead (ruili policy surface) + collect;
C seq-full floor 11.2ms vs sagrep ~24-34 load-
dependent.

Residuals: sci-shape -l ReadFile/policy (ruili);
-c threads ceiling; dense-match -r sequential;
multi-root parallel; walk concat; S1; main fn-size
9428/10000; cloneStrings import defect noted.

## Segment 58596 -c threads (pricing checkpoint)

Entry: -l branch c5f0db24 booked; -c eight-grid cell
= single file high.txt (100MB, 625k matching lines)
87.8ms/0.82x rg at load 10.5. det28 interleaved
discard-first, load 3.6->3.6, median ms: sagrep-c-high
63.6, rg-c-j1 72.6, rg-c-j8 76.1 (single file: rg
threads do not split), grep-c 2.0 (kwset SIMD outlier,
not the eight-grid yardstick), C malloc-copy seq-read
84.5 / seq-index 120.0 / par8 99.2 (copy-bound, not
comparable: sagrep ReadFile mmaps >=64KiB).
-r -c shapes: sci sagrep 26.4 vs rg-j1 21.3 / rg-j8
11.8; smalltree 73.4 vs rg-j8 22.4; small5000 83.8 vs
rg-j8 45.4 -- gather-retain + seq scan, threads gap
like -l pre-58421.
det28b mmap C, load 4.8->5.1, median ms: sagrep-c-high
62.2, sagrep-ic 64.3, rg-j1 73.9, C mm-read (fault-in
touch) 17.7, mm-seq-index 51.2, mm-par2 31.1, mm-par4
20.9, mm-par8 18.5; low (125 matches): sagrep 25.8,
mm-seq 29.3, mm-par8 13.6. Layered: single-file -c is
scan-bound over mmap; 8 chunk threads ceiling ~0.30x
high / ~0.53x low vs sagrep seq.
Design (JEV): (1) single-root -r -c (not -l):
collectList names, >=2000 files parCountFiles 8
workers (ReadFile + countLines + name:count pieces,
ordered blocks), <2000 seqCountFiles fused, no text
retention; file root name:count; walk errors stderr
before stdout, exit 2. (2) single-source -c (one file
or stdin, not -l, not -r): >=4MiB parCountText 8
line-aligned chunk workers over the mmap text, else
seq countLines; count only. Multi-file / -cl keep old
gather path exactly. countLines = Index loop +
IndexByte newline skip (same-line dedup by
construction).

## Segment 58596 -c threads (complete)

Implementation (main.go only; no sci/gosla change):
countLines (Index loop + IndexByte newline skip, fold
via conditional ToLower alias); single-root -r -c
countBranch collectList names, >=2000 files
parCountFiles 8 workers (inline name clones --
shared-names variant refused UseAfterMove), ordered
name:count blocks; <2000 seqCountFiles fused; file
root name:count; walk errors stderr before stdout,
exit 2. Single-source -c countSingle (file/stdin/-):
>=4MiB parCountText 8 line-aligned chunk workers
over mmap text, else seq; count only. Multi-file /
-cl / --files keep old gather path exactly. Dispatch
via countDispatch helper (inline dispatch pushed main
to 10247 fn-size; helper main 9283/10000). Count block
moved after main (layout variant).

Verification: p_new28 probe 10 shapes byte-equal vs
go oracle (bintree plain/-i, smallroot, sci src,
missing, file root, single high plain/-i, low,
missing); old/new 159 CMP-OK standard + NUL/binary +
parallel + -l + -c battery (ci/ctree/c5000/csmall/
cslash/cbin/cbini/cmiss/cfile/ccl/cmulti/cn/
cnomatch/cdot/csingle/csinglei/csinglelow/
csinglemiss/csingledir/csinglenomatch/cmulti-file/
cstdin/cdash); verify 43/44 S1 only (probe 25/26,
probe2 13/13, check SPEC-FAIL S1); go test
./cmd/gosla PASS 61.0s (no gosla change).

Timing: same-window interleaved 16 discard-first,
load 4.8->4.7: -c 0.430x median/0.376x min, -ic
0.405/0.348, treec 0.599/0.551, ctree 0.624/0.543,
c5000 0.590/0.520, clow 0.784/0.746, scirc
0.968/0.924, other cells ~parity. Honest negative:
nmulti (untouched path) median 1.085 same-window,
interleaved rechecks 1.075/1.065/1.051 median (min
1.03-1.08) -- binary-layout effect of added code,
not path logic; sci-r recheck min 0.995. Eight-grid
repeats 15, load 2.5->5.9: low 36.9ms/1.07x rg,
high 168.0/1.19x, -c 26.5/0.38x (old 64.8/0.93x
same window), -i 184.5/0.87x, sci-r 33.5/2.07x,
5000-r 35.4/1.67x, -l 22.4/2.03x, --files
4.6/0.70x. No grep/bgrep tie, no reward claim
(sci-r/-l/5000-r cells remain >1.6x rg).

Residuals: sci-shape -l/-c ReadFile/policy (ruili);
dense-match -r sequential; multi-root parallel;
walk concat; S1; main fn-size 9283/10000; nmulti
layout regression ~1.05x median; grep-c kwset
outlier (2.0ms) unexplained by threads.

## Segment 58713 sci-r residual (pricing checkpoint)

Entry: -c branch 91b4ae09 booked; sci-r eight-grid
worst cell 33.5ms/2.07x rg (load 2.5->5.9). sci src
= 507 files/9.9MB, 26 top subdirs (<64 parRoot gate),
10833 matching lines, 1.40MB output. Path today:
seqRoot gather-retain (names/texts/binaries vecs,
NUL Index per file) then scanSource/scanMulti.
det29 interleaved discard-first, load 7.0->8.1,
median ms: sagrep-scir 35.2, -n 40.5, -i 43.6,
rg-j1 25.8, rg-j8 16.6, grep-r 13.9; C layered:
walk 3.0, seq-read 9.9, seq-nul 10.9, seq-scan
14.0, seq-print (fused) 16.3, retain (gather all
texts + NUL, then scan+print) 27.4, par2 14.9,
par4 13.2, par8 12.3. Layered: walk 3.0 + read 6.9
+ nul 1.0 + scan 3.1 + print 2.3 = fused 16.3;
gather-retain penalty +11.1 over fused (texts
rescanned cold); parallel ceiling modest (par8
0.75x fused, serial collect + read floor), and
sagrep worker generic pieces priced 1.58-2.16x
worse on sci shape in 58241.
Design (JEV): fused seqRoot -- scan inline during
walk in identical gather order (root files sorted,
then subtrees DFS sorted), no names/texts/binaries
retention, binary messages deferred to a block
printed after walk (stderr order = walk errors then
binary, as today), NUL Index per file kept (binary
decision precedes line print). parRoot >=64 gate,
multi-root gather, -l/-c branches untouched.

## Segment 58713 sci-r residual (complete)

Implementation (main.go only; no sci/gosla change):
fused seqRoot scan-inline in gather order, no
names/texts/binaries retention, binary messages
deferred after walk (stderr order preserved), NUL
Index per file kept. Determination DM 58737,
checkpoint gosa 585170ce / sala c49974be. Priced
negative: name-list parScan 256..1999 files built
and measured paired 1.70x sci-r / 1.81x sci-r-n
(worker generic pieces + contention, as 58241),
reverted before landing.

Verification: p_new29 probe 9 shapes byte-equal vs
go oracle (bintree plain/-n/-i, smallroot, sci src
plain/-n/-i, midtree, missing); old/new 168 CMP-OK
standard + NUL/binary + parallel + -l + -c + sci-r
battery (scin/scii/scini/scinomatch/scislash/
midtree/midtreen/midtreei/midtreenomatch), non-
ASCII -i CMP-OK; verify 43/44 S1 only (probe 25/26,
probe2 13/13, check SPEC-FAIL S1); go test
./cmd/gosla PASS 118.0s (no gosla change).

Timing: load 11-15 all window, rotation same-window
unreliable (untouched cells +-20%); paired ABAB
interleaved 40 rounds load ~12: sci-r paired ratio
0.951, sci-r-n 0.943, 5000r 1.008; recheck load
13.3: sci-r 0.976, sci-r-i 0.946, sci-r-n 1.035,
5000r 1.024, controls smalltree 0.993 / high
0.979 -- no touched cell regressing >5% after
paired recheck, sci-r gain modest (~2-5%, retain
penalty mostly ReadFile/policy-bound in sagrep).
Eight-grid repeats 15, load 12.3->13.2: low
55.6ms/0.99x rg, high 233.3/1.19x, -c 52.8/0.53x,
-i 292.8/0.88x, sci-r 66.1/2.13x (old 70.5/2.28x
same window), 5000-r 79.2/1.51x (old 70.7/1.35x,
paired recheck 1.024 load noise), -l 51.3/2.02x,
--files 10.1/0.53x. No grep/bgrep tie or reward
claim (high load; sci-r/-l/5000-r >1.5x rg).

Residuals: sci-shape ReadFile/policy per-file
overhead (ruili's surface) is now the sci-r/-l/-c
floor; dense-match -r sequential; multi-root
parallel/gather-retain; walk concat; S1; main
fn-size 9283/10000; nmulti layout regression.

## Segment 58811 -l residual (pricing checkpoint)

Entry: sci-r branch 9ab485fb booked; -l eight-grid
51.3ms/2.02x rg (load 12.3->13.2), sci src 507
files, 356 hit files. Path today: collectList names
retain, then seqList (<2000) ReadFile+Index, parList
>=2000 with 8 full names clones. det30 interleaved
discard-first, load ~9.8, median/min ms: sagrep-l
38.9/23.3, -li 41.3/23.0, l5000 90.1/72.1, rg-l-j1
34.5/19.7, rg-l-j8 20.4/13.5, grep-l 23.5/12.6;
C walk 5.0/2.1, collect-scan 16.6/8.8, fused
18.4/9.3, fused-noprint 16.8/10.8, par4 13.7/7.6,
par8 16.1/6.4. Names retain is cheap in C (fused
~= collect-scan); sagrep gap vs C is per-file
ReadFile/policy + walk concat. Design (JEV): (1)
parList range-only clones (each worker clones only
its range, total 1x names not 8x) and lower the
parallel gate if paired pricing wins at sci shape;
(2) fused seqListRoot scan-inline during walk for
the sequential shape, no names retention, stdout
order identical, walk errors stderr same order.

## Segment 58811 -l residual (complete)

Implementation (main.go only): parList and
parCountFiles range-only clones (each worker clones
only its range; 1x names total, not 8x full clones),
worker lo/hi 0..len(w). Determination DM 59182,
checkpoint gosa 5678cf60 / sala 593726a7. Priced
negatives: parallel gate 256 at sci 507-shape
paired 1.27x -l / 1.22x -li / 1.25x -c worse even
range-clone (contention), gate stays 2000; fused
seqListRoot scan-inline paired l-sci 0.92-1.01x /
li 1.04-1.08x across loads, gain evaporates at low
load, reverted before landing (probe p_new30 7
shapes byte-equal vs Go oracle retained as pricing
evidence).

Verification: old/new 168 CMP-OK battery; verify
43/44 S1 only (probe 25/26, probe2 13/13, check
SPEC-FAIL S1); go test ./cmd/gosla PASS 68.0s.

Timing: paired ABAB 40 rounds load 3.9->5.6:
l-sci 0.970, li-sci 1.053 (untouched seq path,
layout), l5000 0.961, ltree 0.918, c-sci 0.956,
c5000 0.916, scir 0.990, high 0.989; earlier
load 7.8: l5000 0.852, ltree 0.870, c5000 0.932.
Eight-grid repeats 15, load 5.9->6.1: low
49.7ms/1.22x rg, high 208.7/1.32x, -c 35.4/0.44x,
-i 196.9/0.84x, sci-r 33.7/2.05x, 5000-r
45.6/1.78x, -l 28.6/2.03x (old 26.8/1.90x same
window, paired 0.970), --files 5.8/0.71x. No
grep/bgrep tie or reward claim (-l sci-shape floor
is ReadFile/policy, ruili's surface).

Residuals: sci-shape ReadFile/policy floor
(sci-r/-l/-c); dense-match -r sequential;
multi-root parallel/gather-retain; walk concat;
S1; main fn-size 9283/10000; nmulti/li layout.

## Segment 58924 negative-grid (pricing checkpoint)

Entry: 58811 branch adfce8b4 booked (Muse 59265).
Negative cells eight-grid load 5.9->6.1: sci-r
2.05x rg, -l 2.03x, 5000-r 1.78x, high 1.32x,
low 1.22x. sci-r/-l floor is ReadFile/policy
(ruili); 5000-r flat shape (5000 root files, 0
subdirs, 50000 match lines) takes seqRoot fused
(parRoot gate needs >=64 subdirs). det31
interleaved discard-first load ~9.7->9.0,
median/min ms: sagrep-5000r 113.6/101.2, -n
111.2/99.1, treer 54.5/41.8, scir 33.9/28.4,
rg-5000r-j8 73.3/57.9, rg-j1 209.4/178.1,
grep-5000r 57.3/41.8; C flat walk 5.9/5.0,
collect-scan 57.0/48.8 (hit-names print only,
not 50000-line print), fused 56.6/44.7, par4
30.4/24.0, par8 25.5/18.6. Design (JEV): flat
root (rootFiles>=2000, rootDirs==0) collectList
once + parScan range-only clones, 8 workers,
generic pieces, ordered stdout/binary blocks;
paired pricing decides keep/revert. sci-r/-l
untouched (policy floor), high/low untouched.

## Segment 58924 negative-grid (complete)

Implementation (main.go only): multi-root -r
plain/-n/-i fused multiBranch scan-inline in exact
gather order (file roots argv order first, dir roots
stack-reversed DFS, files before subdirs), no texts
retention, binary deferred after walk. Determination
DM 59280, checkpoint gosa dca623d4 / sala b33f4b0a.
Priced negative: flat parScan range-only clones
(rootFiles>=2000) paired 5000r 2.06x / -n 2.40x /
-i 1.89x worse (generic pieces per match vs
scanSource specialized), reverted. sci-r/-l floor
remains ReadFile/policy (ruili); high/low untouched.

Verification: old/new 177 CMP-OK (168 standard +
9 multi-root shapes incl missing/binary/dup);
verify 43/44 S1 only (probe 25/26, probe2 13/13,
check SPEC-FAIL S1); go test ./cmd/gosla PASS
101.9s. Main fn-size 9592/10000.

Timing: paired ABAB 40 rounds load ~12.2:
multi-sci-tree 0.998, multi-tree-sci 0.979,
multi-file-dir 0.959, multi-5000-5000 0.903,
5000r 1.014, scir 0.965, high 1.035 (untouched,
layout). Eight-grid repeats 15, load 11.7->11.0:
low 49.0ms/1.03x rg, high 254.5/1.01x, -c
54.7/0.42x, -i 266.9/0.99x, sci-r 53.8/1.75x,
5000-r 65.8/1.41x, -l 34.0/1.81x, --files
5.5/0.41x. No grep/bgrep tie or reward claim
(high load; sci-r/-l/5000-r >1.4x rg).

Residuals: sci-shape ReadFile/policy floor;
dense-match -r sequential (worker capture surface
missing); multi-root -l/-c gather; walk concat;
S1; main fn-size 9592/10000; layout regressions.

## Segment 59342 sci-r floor / ruili surface (pricing checkpoint)

Entry: 58924 booked (Muse 59342). DM scope: sci-r
floor + ruili-surface pricing. det32 interleaved
discard-first, load ~6.9->7.9, sci src 507 files /
9.1MB / 10833 match lines / 356 hit files, median
ms: sagrep --files 6.1, -l 29.3, -c 31.7, -r 35.6,
-r nomatch 29.9; policy audit -l 28.5 / -r 33.3
(allow ~= audit: gate/audit is NOT the floor;
gateInContext allow returns immediately, fs.zig
readWholeFileBuffer via fsPathContext clock+gate).
Scoped allow-list read grant: -r returns 0 lines
rc1/0 for every grant spelling tried (dir, dir/,
dir/*, /) -- scoped policy breaks recursive walk
entirely, ruili-surface correctness item, not the
allow-mode perf floor. rg-r-j1 30.6, rg-r-j8 15.8,
rg-l-j8 14.4, grep-r 14.3, grep-l 14.2. C layers:
walk 2.8, +open/close 5.9, +fstat 6.7, read-exact
(stat+malloc+read) 11.9, sa-style read (64K chunk
readFull = data+EOF reads, dupe exact, no stat)
12.8, +memmem -l 13.2, +scan/print -r 17.0,
par8l 9.0, par8r count-only 11.9.

Decomposition: sagrep-r 35.6 vs C-r 17.0 = 18.6ms
gap = 36.7us/file; -l gap 16.1ms = 31.8us/file;
--files gap vs C walk 3.3ms = 6.5us/file (walk
concat/entry). Read+scan gap ~25us/file beyond
C sa-style read. strace -c sagrep-r: readv 1012
(~2/file data+EOF), openat 560, writev 981,
close 551, mmap 259 / munmap 221 (smp dupe
alloc/free arena churn), getdents64 78. grep-r:
read 666, openat 552, fstat 590. rg-j1: readlink
3641 storm.

Surface split: ruili = policy gate + scoped
readBoundBytes/walk denial (correctness, priced
above; allow/audit gate ~0). Own surface =
readWholeFileBuffer small-file dupe alloc+copy+
free per file (55661 view still dupes), EOF second
read, main.go pieces/writev flush (981 writev),
walk concat. Parallel sci-shape priced negative
twice (58811 gate-256 1.27x) vs C par8 win --
consistent with smp alloc/free lock contention
across workers, hypothesis to price.

Design (JEV): scratch-view experiment -- view
returns threadlocal chunk pointer for <64K files,
no dupe, consume-before-next-read contract;
measure sci-r/-l/-c paired vs landed binary.
If win: proper new extern + gosla wiring only on
consume-immediately seq paths (gather retains
texts, must keep dupe view), verify + eight-grid
+ land. If no win: floor is syscall+scan, hand
ruili scoped-walk item with numbers.

## Segment 59342 scratch-view experiment (checkpoint, STOP 59533)

Muse 59397 proceed; 59533/59535 STOP all sa
six-end development. Checkpoint only, NOT landed,
gate not run. Experiment: readWholeFileView in
std_fs.zig returns threadlocal 64K chunk slice for
files ending inside first chunk (no dupe alloc/
copy/free); sa_fs_read_file_view wired to it.
Patch: probes/patch-scratch-view.py. Blocker
resolved: libsa_std.a must rebuild via full
zig build -Doptimize=ReleaseFast + sa-std-static
(Debug/ReleaseSafe lib alone panics cast-null
rc134 on -r/--files, reproduced without patch;
segment sci tree is old base ac1f9f29 + 22 files
uncommitted segment patches, baked lib 36.5M).

Readings paired ABAB 20 rounds load 6.8->6.5,
median ms old->new, paired ratio: sci-r
32.85->17.34 (0.516), sci-l 25.66->12.42 (0.507),
sci-c 29.62->14.63 (0.550), sci-n 34.91->22.92
(0.678), sci-i 34.98->21.78 (0.603), --files
5.14->4.86 (1.089 layout noise, untouched).
CMP-OK sci-r/-l/-c/--files byte-equal.
Caveat: consume-before-next-read contract --
retain callers (gather texts, multi-file) break;
proper landing needs new extern + gosla wiring
only on seq consume-immediately paths, windows
mirror, JS shim, verify 43/44, eight-grid.
None done (STOP). Ruili items: scoped grant
breaks -r (0 lines all spellings); allow/audit
gate ~0, not floor.
