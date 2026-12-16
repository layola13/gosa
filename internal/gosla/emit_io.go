// IO-surface unlock (task 170, Muse DM 49053): os.Args, single-value IO
// (os.ReadFile / io.ReadAll(os.Stdin) / strconv.Atoi with (T, error)),
// exit codes (os.Exit in main), and the strings/bytes selector surface.
// The SLA-side surfaces were proven first-hand on the pinned toolchain
// (sa 0.1.11-optimised-dd853f20) with raw .sla probes r1-r8:
//   - sa_env_argc / sa_env_args_json + buffer accessors work; argv arrives
//     as a JSON array string, so the emitter parses it in __gosla_os_args.
//   - sa_fs_read_file returns Result<u64, i32> (match Ok/Err); missing
//     file -> Err(3). Raw bytes are preserved (no UTF-8 check, unlike
//     sa_fs_read_to_string); bytes are copied via str_byte_at (raw u8
//     load at the byte offset, string.sa STR_TRY_BYTE_AT).
//   - sa_io_read into a [u8; N] array is byte-exact with n==0 at EOF.
//     sa_io_read_line is NOT usable for ReadAll: it drops '\n' and '\r'
//     and has no EOF signal (empty line and EOF are identical).
//   - sa_sys_exit is declared in os/process.sai but has NO Zig
//     implementation in dd853f20 (Undefined call) and @sys_exit is not
//     .sla syntax: os.Exit lowers to `return code;` from main only,
//     because a .sla main returning i32 IS the process exit code
//     (probe r3e: return 3 -> rc 3). os.Exit outside main is a loud
//     refusal; the missing sa_sys_exit is a sci gap, not an emitter gap.
//   - str_contains does not exist: strings/bytes helpers are emitted
//     .sla loops over str_byte_at / Vec<u8> indexing.
//
// Error values lower to an i32 code (0 == nil); `err == nil` /
// `err != nil` lower to a comparison against 0. Any other use of an
// error value is a loud refusal at emit.
// ReadDir/Walk + stderr + native Contains unlock (task 170, Muse
// DM 49444). SLA-side facts (raw probes r1-r6, pinned sa dd853f20):
//   - sa_fs_read_dir_entries + sa_fs_dir_entries_len +
//     sa_std_fs_dir_entries_get + sa_fs_dir_entry_name_ptr/len/kind
//     work; kind 1=file 2=dir 3=symlink 255=other. Order is raw
//     getdents order, so the lowering sorts by name (Go os.ReadDir
//     returns entries sorted by filename). Missing dir Err(3),
//     file-as-dir Err(1).
//   - sa_io_stderr() + sa_io_write_all write to fd 2 (stream split
//     verified); sa_io_stdout() likewise for Fprint(os.Stdout, ...).
//   - sa_string_index_of is Go-compatible semantically. It was
//     slower than the emitted Horspool helper before the F runtime
//     fix (DM 50036); remeasured DM 50249 it beats the helper
//     (str_byte_at extern per byte probe) ~2x on scan corpora, so
//     __gosla_str_index now delegates to it for all needles.
//     bytes.Contains stays Horspool over Vec indexing (no Vec data
//     pointer is reachable from .sla: field access on Vec is
//     NotAStruct).
//   - filepath.Walk/WalkDir callbacks cannot be lowered (closures
//     are not function arguments): loud refusal; os.ReadDir enables
//     recursion in user code.
//   - os.Stat rides the same metadata family (sa_fs_metadata):
//     Name/Size/IsDir wired; ModTime/Mode refuse loudly.
//   - DirEntry.Type (52243): kind was already stored in the lowered
//     struct; Type() maps it to Go FileMode type bits in an i64
//     (regular 0, ModeDir 1<<31, ModeSymlink 1<<27, ModeIrregular
//     1<<19 for other), FileMode.IsRegular/IsDir read the bits.
//     Entry names construct directly via sa_string_from_bytes
//     (one dupe + register) instead of Vec extend + str_from_bytes_v.
package gosla

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// ioKind classifies a (T, error) call the emitter lowers.
type ioKind int

const (
	ioNone ioKind = iota
	ioReadFile
	ioReadAllStdin
	ioAtoi
	ioReadDir
	ioStat
	ioWalk    // recognised, refused: Walk callbacks cannot be lowered
	ioReadAll // recognised, refused: only os.Stdin is supported
	ioScan    // recognised, refused: fmt.Scan* needs a token scanner
)

// classifyIOCall recognises the (T, error) calls this segment lowers or
// refuses with a specific message. ok=false means "not an IO call at all"
// (the caller falls through to the generic refusal).
func (e *emitter) classifyIOCall(c *ast.CallExpr) (ioKind, bool) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return ioNone, false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return ioNone, false
	}
	if _, isPkg := e.info.Uses[id].(*types.PkgName); !isPkg {
		return ioNone, false
	}
	switch id.Name + "." + sel.Sel.Name {
	case "os.ReadFile":
		if len(c.Args) != 1 {
			return ioNone, false
		}
		return ioReadFile, true
	case "io.ReadAll":
		if len(c.Args) != 1 {
			return ioNone, false
		}
		if isOsStdin(c.Args[0]) {
			return ioReadAllStdin, true
		}
		return ioReadAll, true
	case "strconv.Atoi":
		if len(c.Args) != 1 {
			return ioNone, false
		}
		return ioAtoi, true
	case "os.ReadDir":
		if len(c.Args) != 1 {
			return ioNone, false
		}
		return ioReadDir, true
	case "os.Stat":
		if len(c.Args) != 1 {
			return ioNone, false
		}
		return ioStat, true
	case "filepath.Walk", "filepath.WalkDir":
		return ioWalk, true
	case "fmt.Scan", "fmt.Scanln", "fmt.Scanf":
		return ioScan, true
	}
	return ioNone, false
}

// Scan-pair wall (Muse 52999): the emitted __gosla_str_index_from
// SLA helper call itself costs ~0.34us (p_det3 idxempty-read:
// 210ms/625k with nn==0 early return, never reaching the extern),
// more than the extern + skip-cache compare + Horspool entry
// (~0.17-0.23us). Dense-hit scans pay it twice per hit (needle +
// newline Index). For pure hay/needle expressions (ident, literal,
// field/index chain: evaluating the header text twice for
// STR_PTR/STR_LEN is side-effect-free) inline a direct call to
// the runtime sa_string_index_rel, which carries the helper's
// full semantics (relative offset, -1 absent, empty needle 0,
// from>len -1) plus the fold dispatch. Non-pure shapes keep the
// helper so arguments still evaluate exactly once.
func (e *emitter) indexRelInline(hay, needle ast.Expr, a, b, from, fold string) (string, bool) {
	if !e.pureExpr(hay) || !e.pureExpr(needle) {
		return "", false
	}
	e.useStringSai = true
	return fmt.Sprintf("(sa_string_index_rel(STR_PTR(%s), STR_LEN(%s), STR_PTR(%s), STR_LEN(%s), %s as u64, %s) as i64)", a, a, b, b, from, fold), true
}

// One-byte literal needle (Muse 54671): newline Index in
// dense-hit scans paid index_rel -> index_of dispatch
// (~32ns/hit) for a line-length memchr. A 1-byte string
// literal needle inlines the runtime sa_string_index_byte
// direct scalar search (relative result, -1 absent). Fold
// (lowerView) shapes keep index_rel: the byte would need
// case folding. Non-literal needles keep index_rel.
func oneByteLiteral(e ast.Expr) (byte, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return 0, false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil || len(s) != 1 {
		return 0, false
	}
	return s[0], true
}

func (e *emitter) indexByteInline(hay ast.Expr, a, from string, b byte) (string, bool) {
	if !e.pureExpr(hay) {
		return "", false
	}
	e.useStringSai = true
	return fmt.Sprintf("(sa_string_index_byte(STR_PTR(%s), STR_LEN(%s), %s as u64, %d as u64) as i64)", a, a, from, b), true
}

// callIOSelector dispatches the IO-unlock selector calls. It returns
// handled=false when the selector is not an IO-unlock call (the caller
// falls through to the existing dispatch). os.Exit is statement-level:
// it emits `return code;` and returns ("", true, nil).
func (e *emitter) callIOSelector(c *ast.CallExpr, pkg, name string) (string, bool, error) {
	switch pkg + "." + name {
	case "os.Exit":
		if len(c.Args) != 1 {
			return "", true, e.refuse(c.Pos(), "os.Exit needs 1 arg")
		}
		if !e.inMain {
			return "", true, e.refuse(c.Pos(), "os.Exit outside main is not yet supported (the exit-code surface returns from main; sa_sys_exit is not implemented in the pinned toolchain)")
		}
		v, err := e.expr(c.Args[0])
		if err != nil {
			return "", true, err
		}
		e.line("return (%s as i32);", v)
		return "", true, nil
	case "strings.Contains", "strings.Index":
		if len(c.Args) != 2 {
			return "", true, e.refuse(c.Pos(), "%s.%s needs 2 args", pkg, name)
		}
		// Low-wall 50710: Index(hay[pos:], needle) with a simple
		// pos (ident/literal, no side effects to reorder) lowers
		// to __gosla_str_index_from, passing pos as the runtime
		// sa_string_index_of `from` offset instead of materialising
		// str_slice(hay, pos, len) per call. Chunked-scan probes
		// showed the slice-pos shape ~2x the chunk shape on the
		// low cell. Result stays relative to pos, as in Go.
		if se, ok := c.Args[0].(*ast.SliceExpr); ok && se.High == nil && se.Low != nil && !se.Slice3 {
			switch se.Low.(type) {
			case *ast.Ident, *ast.BasicLit:
				a, err := e.strExpr(se.X)
				if err != nil {
					return "", true, err
				}
				b, err := e.strExpr(c.Args[1])
				if err != nil {
					return "", true, err
				}
				from, err := e.expr(se.Low)
				if err != nil {
					return "", true, err
				}
				if e.lowerViewOf(se.X) == nil {
					if bv, ok := oneByteLiteral(c.Args[1]); ok {
						if rel, ok := e.indexByteInline(se.X, a, from, bv); ok {
							if name == "Contains" {
								return rel + " >= 0", true, nil
							}
							return rel, true, nil
						}
					}
				}
				if lv := e.lowerViewOf(se.X); lv != nil {
					if rel, ok := e.indexRelInline(se.X, c.Args[1], a, b, from, lv.flagVar); ok {
						if name == "Contains" {
							return rel + " >= 0", true, nil
						}
						return rel, true, nil
					}
					e.needStrIndexMaybeFold = true
					e.useStringSai = true
					if name == "Contains" {
						return fmt.Sprintf("__gosla_str_index_maybe_fold(%s, %s, %s, %s) >= 0", a, b, from, lv.flagVar), true, nil
					}
					return fmt.Sprintf("__gosla_str_index_maybe_fold(%s, %s, %s, %s)", a, b, from, lv.flagVar), true, nil
				}
				if rel, ok := e.indexRelInline(se.X, c.Args[1], a, b, from, "false"); ok {
					if name == "Contains" {
						return rel + " >= 0", true, nil
					}
					return rel, true, nil
				}
				e.needStrIndexFrom = true
				e.useStringSai = true
				if name == "Contains" {
					return fmt.Sprintf("__gosla_str_index_from(%s, %s, %s) >= 0", a, b, from), true, nil
				}
				return fmt.Sprintf("__gosla_str_index_from(%s, %s, %s)", a, b, from), true, nil
			}
		}
		a, err := e.strExpr(c.Args[0])
		if err != nil {
			return "", true, err
		}
		b, err := e.strExpr(c.Args[1])
		if err != nil {
			return "", true, err
		}
		if e.lowerViewOf(c.Args[0]) == nil {
			if bv, ok := oneByteLiteral(c.Args[1]); ok {
				if rel, ok := e.indexByteInline(c.Args[0], a, "0", bv); ok {
					if name == "Contains" {
						return rel + " >= 0", true, nil
					}
					return rel, true, nil
				}
			}
		}
		if lv := e.lowerViewOf(c.Args[0]); lv != nil {
			if rel, ok := e.indexRelInline(c.Args[0], c.Args[1], a, b, "0", lv.flagVar); ok {
				if name == "Contains" {
					return rel + " >= 0", true, nil
				}
				return rel, true, nil
			}
			e.needStrIndexMaybeFold = true
			e.useStringSai = true
			if name == "Contains" {
				return fmt.Sprintf("__gosla_str_index_maybe_fold(%s, %s, 0, %s) >= 0", a, b, lv.flagVar), true, nil
			}
			return fmt.Sprintf("__gosla_str_index_maybe_fold(%s, %s, 0, %s)", a, b, lv.flagVar), true, nil
		}
		if rel, ok := e.indexRelInline(c.Args[0], c.Args[1], a, b, "0", "false"); ok {
			if name == "Contains" {
				return rel + " >= 0", true, nil
			}
			return rel, true, nil
		}
		if name == "Contains" {
			e.needStrContains = true
			e.useStringSai = true
			return fmt.Sprintf("__gosla_str_contains(%s, %s)", a, b), true, nil
		}
		e.needStrIndex = true
		e.useStringSai = true
		return fmt.Sprintf("__gosla_str_index(%s, %s)", a, b), true, nil
	case "strings.LastIndexByte":
		if len(c.Args) != 2 {
			return "", true, e.refuse(c.Pos(), "strings.LastIndexByte needs 2 args")
		}
		// Walk-back wall (Muse 53159): line-start search was a
		// per-byte str_byte_at SLA loop (~20ns/byte). Lower to the
		// runtime sa_string_last_byte reverse scalar search.
		// hay[:m] passes m as the exclusive bound; plain hay
		// searches the whole string. Pure hay inlines the extern
		// (header text evaluated for STR_PTR/STR_LEN/from);
		// non-pure hay keeps a helper so it evaluates once.
		cv, err := e.expr(c.Args[1])
		if err != nil {
			return "", true, err
		}
		if se, ok := c.Args[0].(*ast.SliceExpr); ok && se.Low == nil && se.High != nil && !se.Slice3 {
			switch se.High.(type) {
			case *ast.Ident, *ast.BasicLit:
				a, err := e.strExpr(se.X)
				if err != nil {
					return "", true, err
				}
				bound, err := e.expr(se.High)
				if err != nil {
					return "", true, err
				}
				e.useStringSai = true
				if e.pureExpr(se.X) {
					return fmt.Sprintf("(sa_string_last_byte(STR_PTR(%s), STR_LEN(%s), %s as u64, %s as u64) as i64)", a, a, bound, cv), true, nil
				}
				e.needStrLastByte = true
				return fmt.Sprintf("__gosla_str_last_byte(%s, %s, %s)", a, bound, cv), true, nil
			}
		}
		a, err := e.strExpr(c.Args[0])
		if err != nil {
			return "", true, err
		}
		e.useStringSai = true
		if e.pureExpr(c.Args[0]) {
			return fmt.Sprintf("(sa_string_last_byte(STR_PTR(%s), STR_LEN(%s), STR_LEN(%s), %s as u64) as i64)", a, a, a, cv), true, nil
		}
		e.needStrLastByte = true
		return fmt.Sprintf("__gosla_str_last_byte(%s, str_len(%s) as i64, %s)", a, a, cv), true, nil
	case "strings.IndexByte":
		if len(c.Args) != 2 {
			return "", true, e.refuse(c.Pos(), "strings.IndexByte needs 2 args")
		}
		// Fused-NUL segment (Muse 57358): strings.IndexByte was
		// a listed residual (LastIndexByte wired 53159, plain
		// IndexByte not). Slice bounds pass through as the
		// range extern's from/to instead of materialising
		// str_slice; bounds are assumed valid slice bounds as
		// Go requires (the extern clamps where Go would panic).
		// Pure hay inlines the extern; non-pure hay keeps a
		// helper so it evaluates once.
		cv, err := e.expr(c.Args[1])
		if err != nil {
			return "", true, err
		}
		base := c.Args[0]
		from := "0"
		to := ""
		if se, ok := c.Args[0].(*ast.SliceExpr); ok && !se.Slice3 {
			loOK := se.Low == nil
			hiOK := se.High == nil
			if se.Low != nil {
				switch se.Low.(type) {
				case *ast.Ident, *ast.BasicLit:
					loOK = true
				}
			}
			if se.High != nil {
				switch se.High.(type) {
				case *ast.Ident, *ast.BasicLit:
					hiOK = true
				}
			}
			if loOK && hiOK {
				base = se.X
				if se.Low != nil {
					from, err = e.expr(se.Low)
					if err != nil {
						return "", true, err
					}
				}
				if se.High != nil {
					to, err = e.expr(se.High)
					if err != nil {
						return "", true, err
					}
				}
			}
		}
		a, err := e.strExpr(base)
		if err != nil {
			return "", true, err
		}
		e.useStringSai = true
		if e.pureExpr(base) {
			toText := "STR_LEN(" + a + ")"
			if to != "" {
				toText = to + " as u64"
			}
			return fmt.Sprintf("(sa_string_index_byte_range(STR_PTR(%s), STR_LEN(%s), %s as u64, %s, %s as u64) as i64)", a, a, from, toText, cv), true, nil
		}
		e.needStrIndexByteRange = true
		toText := "str_len(" + a + ") as i64"
		if to != "" {
			toText = to
		}
		return fmt.Sprintf("__gosla_str_index_byte_range(%s, %s, %s, %s)", a, from, toText, cv), true, nil
	case "strings.ToLower":
		if len(c.Args) != 1 {
			return "", true, e.refuse(c.Pos(), "strings.ToLower needs 1 arg")
		}
		a, err := e.strExpr(c.Args[0])
		if err != nil {
			return "", true, err
		}
		e.needStrToLower = true
		return fmt.Sprintf("__gosla_str_to_lower(%s)", a), true, nil
	case "bytes.Contains":
		if len(c.Args) != 2 {
			return "", true, e.refuse(c.Pos(), "bytes.Contains needs 2 args")
		}
		a, err := e.expr(c.Args[0])
		if err != nil {
			return "", true, err
		}
		b, err := e.expr(c.Args[1])
		if err != nil {
			return "", true, err
		}
		e.useVec = true
		e.needBytesContains = true
		return fmt.Sprintf("__gosla_bytes_contains(%s, %s)", a, b), true, nil
	case "bytes.IndexByte":
		if len(c.Args) != 2 {
			return "", true, e.refuse(c.Pos(), "bytes.IndexByte needs 2 args")
		}
		a, err := e.expr(c.Args[0])
		if err != nil {
			return "", true, err
		}
		b, err := e.expr(c.Args[1])
		if err != nil {
			return "", true, err
		}
		e.useVec = true
		e.needBytesIndexByte = true
		return fmt.Sprintf("__gosla_bytes_index_byte(%s, %s)", a, b), true, nil
	case "fmt.Scan", "fmt.Scanln", "fmt.Scanf":
		return "", true, e.refuse(c.Pos(), "fmt.Scan is not yet supported (stdin scanning needs a token scanner; use io.ReadAll(os.Stdin) and parse the bytes)")
	case "fmt.Fprint", "fmt.Fprintln":
		return "", true, e.emitFprint(c, name == "Fprintln")
	case "fmt.Fprintf":
		return "", true, e.emitFprintf(c)
	case "filepath.Walk", "filepath.WalkDir":
		return "", true, e.refuse(c.Pos(), "filepath.%s is not yet supported (Walk callbacks cannot be lowered: the SLA language does not pass closures as function arguments; recurse with os.ReadDir instead)", name)
	}
	return "", false, nil
}

// stmtEndsWithReturn reports whether every path through the statement
// ends in a return (or an os.Exit, which lowers to a return). main's
// trailing `return 0;` is skipped then: code after an unconditional
// return starts a basic block with no terminator and the .sa codegen
// rejects it (FallthroughForbidden, p_exit probe).
func (e *emitter) stmtEndsWithReturn(s ast.Stmt) bool {
	switch st := s.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		c, ok := ast.Unparen(st.X).(*ast.CallExpr)
		return ok && e.isPkgSel(c.Fun, "os", "Exit")
	case *ast.BlockStmt:
		// Any statement that ends with return makes the rest of the
		// block dead (block() does not emit it), so the block ends
		// with return even if later dead statements follow.
		for _, s := range st.List {
			if e.stmtEndsWithReturn(s) {
				return true
			}
		}
		return false
	case *ast.IfStmt:
		if st.Else == nil {
			return false
		}
		return e.stmtEndsWithReturn(st.Body) && e.stmtEndsWithReturn(st.Else)
	}
	return false
}

// isOsStdin reports whether x is the os.Stdin selector.
func isOsStdin(x ast.Expr) bool {
	sel, ok := ast.Unparen(x).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Stdin" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "os"
}

// isOsArgs reports whether x is the os.Args selector.
func (e *emitter) isOsArgs(x ast.Expr) bool {
	sel, ok := ast.Unparen(x).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Args" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != "os" {
		return false
	}
	_, isPkg := e.info.Uses[id].(*types.PkgName)
	return isPkg
}

// isPkgSel reports whether x is the pkg.name selector (package-qualified).
func (e *emitter) isPkgSel(x ast.Expr, pkg, name string) bool {
	sel, ok := ast.Unparen(x).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != pkg {
		return false
	}
	_, isPkg := e.info.Uses[id].(*types.PkgName)
	return isPkg
}

// isErrIdent reports whether id names an error value bound by a lowered
// (T, error) call in the current function.
func (e *emitter) isErrIdent(id *ast.Ident) bool {
	return id != nil && e.errVars[id.Name]
}

// asErrIdent returns the name when x is an identifier holding a lowered
// error value, or "" otherwise.
func asErrIdent(e *emitter, x ast.Expr) string {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok || !e.isErrIdent(id) {
		return ""
	}
	return id.Name
}

// isNilIdent reports whether x is the nil identifier.
func isNilIdent(x ast.Expr) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	return ok && id.Name == "nil"
}

// ioErrObjects collects the error-result objects of recognised (T, error)
// calls, so refuseInterfaces exempts them (the error lowers to an i32
// code, never a dynamic value). Refuse-only kinds are exempted too, so
// their specific downstream refusal surfaces instead of the generic
// interface message.
func (e *emitter) ioErrObjects(file *ast.File) map[types.Object]bool {
	out := map[types.Object]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 {
			return true
		}
		c, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
		if !ok {
			return true
		}
		kind, ok := e.classifyIOCall(c)
		if !ok {
			return true
		}
		// filepath.Walk returns a lone error; exempt its result
		// ident so the specific Walk refusal surfaces.
		lhsIdx := 1
		if kind == ioWalk {
			lhsIdx = 0
		}
		if len(as.Lhs) != lhsIdx+1 {
			return true
		}
		id, ok := as.Lhs[lhsIdx].(*ast.Ident)
		if !ok || id.Name == "_" {
			return true
		}
		if obj := e.info.Defs[id]; obj != nil {
			out[obj] = true
		}
		return true
	})
	return out
}

// assignIOCall lowers `v, err := <(T, error) call>` and
// `v, _ := <(T, error) call>` (DEFINE or ASSIGN). The error lowers to an
// i32 code in a temp; a named err receives it at the end. The value is
// bound to its zero value first, so a failed call leaves the Go zero
// value (empty slice / 0) behind, matching the Go (nil, err) result.
func (e *emitter) assignIOCall(st *ast.AssignStmt, kind ioKind, c *ast.CallExpr) error {
	switch kind {
	case ioWalk:
		return e.refuse(c.Pos(), "filepath.Walk/WalkDir is not yet supported (Walk callbacks cannot be lowered: the SLA language does not pass closures as function arguments; recurse with os.ReadDir instead)")
	case ioReadAll:
		return e.refuse(c.Pos(), "io.ReadAll is only supported for os.Stdin in this segment")
	case ioScan:
		return e.refuse(c.Pos(), "fmt.Scan is not yet supported (stdin scanning needs a token scanner; use io.ReadAll(os.Stdin) and parse the bytes)")
	}
	if st.Tok != token.DEFINE && st.Tok != token.ASSIGN {
		return e.refuse(st.Pos(), "unsupported assignment operator %s for a (T, error) call", st.Tok)
	}
	define := st.Tok == token.DEFINE
	valID, ok := st.Lhs[0].(*ast.Ident)
	if !ok {
		return e.refuse(st.Lhs[0].Pos(), "unsupported (T, error) assignment target %T", st.Lhs[0])
	}
	errID, _ := st.Lhs[1].(*ast.Ident)
	errName := ""
	if errID != nil && errID.Name != "_" {
		errName = errID.Name
	}
	// The error code temp: every lowering writes it, the named err (if
	// any) receives it at the end.
	errTmp := e.tmp()
	e.line("let %s: i32 = 0;", errTmp)
	switch kind {
	case ioReadFile:
		valObj := e.info.Defs[valID]
		if valObj == nil {
			valObj = e.info.Uses[valID]
		}
		if err := e.emitReadFile(st, c, valID.Name, valObj, errName, define, errTmp); err != nil {
			return err
		}
	case ioReadAllStdin:
		if err := e.emitReadAllStdin(st, c, valID.Name, errName, define, errTmp); err != nil {
			return err
		}
	case ioAtoi:
		if err := e.emitAtoi(st, c, valID.Name, errName, define, errTmp); err != nil {
			return err
		}
	case ioReadDir:
		if err := e.emitReadDir(st, c, valID.Name, errName, define, errTmp); err != nil {
			return err
		}
	case ioStat:
		if err := e.emitStat(st, c, valID.Name, errName, define, errTmp); err != nil {
			return err
		}
	default:
		return e.refuse(st.Pos(), "unsupported (T, error) call")
	}
	if errName != "" {
		if define {
			e.line("let %s: i32 = %s;", errName, errTmp)
		} else {
			e.line("%s = %s;", errName, errTmp)
		}
		e.errVars[errName] = true
	}
	return nil
}

// ioPathStr binds a Go string expression to a Str temp and returns the
// STR_PTR / STR_LEN texts over that temp, so an extern expecting a
// borrowed pointer sees the value exactly once.
func (e *emitter) ioPathStr(x ast.Expr) (ptr, length string, err error) {
	t, err := e.bindStrTemp(x)
	if err != nil {
		return "", "", err
	}
	return "STR_PTR(" + t + ")", "STR_LEN(" + t + ")", nil
}

// bindStrTemp binds a string expression to a fresh Str temp and
// returns the temp name. A bare Str place (variable, field, element)
// bound with let is MOVED by the .sla checker, so a later use of the
// place fails the build (UseAfterMove, sagrep re-check:
// os.ReadFile(name) then append(names, name)). Header-copy pure
// places instead; strExpr already header-copies literals and slice
// elements.
func (e *emitter) bindStrTemp(x ast.Expr) (string, error) {
	e.useStr = true
	v, err := e.strExpr(x)
	if err != nil {
		return "", err
	}
	if e.yieldsStr(x) && e.pureExpr(x) && !strings.HasPrefix(v, "Str {") {
		v = fmt.Sprintf("Str { ptr: STR_PTR(%s) as u64, len: STR_LEN(%s) }", v, v)
	}
	t := e.tmp()
	e.line("let %s: Str = %s;", t, v)
	return t, nil
}

// emitReadFile lowers `b, err := os.ReadFile(path)`:
// sa_fs_read_file -> Result<u64, i32>; on Ok, the buffer bytes are
// bulk-appended into a Vec<u8> with sa_vec_u8_extend_packed
// (scan-opt 49743: the old str_byte_at push loop ran ~18MB/s,
// 5.47s/100MB; bulk copy measures 0.23s/100MB); on Err the code is
// kept and b stays empty.
// readView is a ReadFile variable fused into a borrowed Str view
// (51999): ptrVar/lenVar name the hidden stash variables emitReadFile
// fills from the runtime read buffer; stringConv renders the view.
type readView struct {
	ptrVar string
	lenVar string
}

// scanReadViews finds []byte variables whose sole producer is one
// os.ReadFile assignment and whose sole use is one string(data)
// conversion, with no other occurrence in the function. For those,
// both bulk copies (read buffer -> Vec -> string) are elided: the
// conversion emits a borrowed Str view over the runtime read buffer,
// which the emitter never frees (same lifetime as today; the string
// is immutable and data is dead, so Go's copy is unobservable in safe
// code — the same elision the Go compiler applies to string([]byte)
// in comparisons). Anything else (extra uses, reassignment, closure
// capture, multiple conversions) keeps the copying path.
func (e *emitter) scanReadViews(body *ast.BlockStmt) map[types.Object]*readView {
	occ := map[types.Object]int{}
	defs := map[types.Object]int{}
	convs := map[types.Object]int{}
	litDepth := 0
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			litDepth++
			return true
		case nil:
			// Inspect calls f(nil) after children; FuncLit exit is
			// not distinguishable here, so litDepth only grows:
			// candidates after any closure in the function are
			// conservatively skipped.
			return true
		case *ast.Ident:
			if obj := e.info.Defs[n]; obj != nil {
				occ[obj]++
			} else if obj := e.info.Uses[n]; obj != nil {
				occ[obj]++
			}
		case *ast.AssignStmt:
			if litDepth == 0 && len(n.Rhs) == 1 && len(n.Lhs) == 2 {
				if c, ok := ast.Unparen(n.Rhs[0]).(*ast.CallExpr); ok {
					if kind, ok := e.classifyIOCall(c); ok && kind == ioReadFile {
						if id, ok := n.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
							obj := e.info.Defs[id]
							if obj == nil {
								obj = e.info.Uses[id]
							}
							if obj != nil {
								defs[obj]++
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			if litDepth == 0 && len(n.Args) == 1 {
				if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok && id.Name == "string" {
					if _, isConv := e.info.Uses[id].(*types.TypeName); isConv {
						if arg, ok := ast.Unparen(n.Args[0]).(*ast.Ident); ok {
							if obj := e.info.Uses[arg]; obj != nil {
								convs[obj]++
							}
						}
					}
				}
			}
		}
		return true
	})
	out := map[types.Object]*readView{}
	for obj, d := range defs {
		if d == 1 && convs[obj] == 1 && occ[obj] == 2 {
			out[obj] = &readView{}
		}
	}
	return out
}

// lowerView is a string variable fused into fold-index (52059): its
// definitions are only aliases of one source string or
// strings.ToLower(source), and its only uses are strings.Index /
// strings.Contains haystack positions. The ToLower whole copy is
// elided: the variable holds the source header and flagVar records
// whether the current value is the lowered form; Index then calls
// __gosla_str_index_maybe_fold, which dispatches to the runtime
// sa_string_index_of_fold (ASCII fold Horspool) or plain index_of.
// Strings are immutable, so aliasing the source header is
// unobservable except through the elided copy; fold-index on the
// source returns exactly Index(ToLower(source), needle) offsets
// because ASCII lowering preserves length and fold compare matches
// lowered compare byte for byte. Anything else (extra uses,
// other definition shapes, closure capture) keeps the copying path.
type lowerView struct {
	flagVar  string
	declared bool
}

func (e *emitter) lowerViewOf(x ast.Expr) *lowerView {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return nil
	}
	obj := e.info.Uses[id]
	if obj == nil {
		return nil
	}
	return e.lowerViews[obj]
}

// scanLowerViews finds lowerView candidates in one function body.
func (e *emitter) scanLowerViews(body *ast.BlockStmt) map[types.Object]*lowerView {
	occ := map[types.Object]int{}
	defs := map[types.Object]int{}
	lowerDefs := map[types.Object]int{}
	litDefPos := map[types.Object]token.Pos{}
	firstDefPos := map[types.Object]token.Pos{}
	srcOf := map[types.Object]types.Object{}
	badSrc := map[types.Object]bool{}
	indexUses := map[types.Object]int{}
	litDepth := 0
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			litDepth++
			return true
		case nil:
			return true
		case *ast.Ident:
			if obj := e.info.Defs[n]; obj != nil {
				occ[obj]++
			} else if obj := e.info.Uses[n]; obj != nil {
				occ[obj]++
			}
		case *ast.AssignStmt:
			if litDepth == 0 && len(n.Lhs) == 1 && len(n.Rhs) == 1 {
				if id, ok := n.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
					obj := e.info.Defs[id]
					if obj == nil {
						obj = e.info.Uses[id]
					}
					if obj != nil && e.isString(obj.Type()) {
						rhs := ast.Unparen(n.Rhs[0])
						if lit, ok := rhs.(*ast.BasicLit); ok && lit.Kind == token.STRING {
							// Zero/empty initialiser before the
							// alias/ToLower definitions (the
							// branch shape avoiding UseAfterMove).
							defs[obj]++
							if litDefPos[obj] == 0 || n.Pos() > litDefPos[obj] {
								litDefPos[obj] = n.Pos()
							}
						}
						if c, ok := rhs.(*ast.CallExpr); ok && e.isPkgSel(c.Fun, "strings", "ToLower") && len(c.Args) == 1 {
							if arg, ok := ast.Unparen(c.Args[0]).(*ast.Ident); ok {
								if src := e.info.Uses[arg]; src != nil && src != obj {
									defs[obj]++
									lowerDefs[obj]++
									if firstDefPos[obj] == 0 || n.Pos() < firstDefPos[obj] {
										firstDefPos[obj] = n.Pos()
									}
									if prev, seen := srcOf[obj]; seen && prev != src {
										badSrc[obj] = true
									}
									srcOf[obj] = src
								}
							}
						} else if arg, ok := rhs.(*ast.Ident); ok {
							if src := e.info.Uses[arg]; src != nil && src != obj {
								defs[obj]++
								if firstDefPos[obj] == 0 || n.Pos() < firstDefPos[obj] {
									firstDefPos[obj] = n.Pos()
								}
								if prev, seen := srcOf[obj]; seen && prev != src {
									badSrc[obj] = true
								}
								srcOf[obj] = src
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			if litDepth == 0 && len(n.Args) == 2 &&
				(e.isPkgSel(n.Fun, "strings", "Index") || e.isPkgSel(n.Fun, "strings", "Contains")) {
				hay := ast.Unparen(n.Args[0])
				if se, ok := hay.(*ast.SliceExpr); ok && se.High == nil && se.Low != nil && !se.Slice3 {
					hay = ast.Unparen(se.X)
				}
				if id, ok := hay.(*ast.Ident); ok {
					if obj := e.info.Uses[id]; obj != nil {
						indexUses[obj]++
					}
				}
			}
		}
		return true
	})
	out := map[types.Object]*lowerView{}
	for obj, d := range defs {
		if lowerDefs[obj] >= 1 && !badSrc[obj] && indexUses[obj] >= 1 &&
			occ[obj] == d+indexUses[obj] &&
			(litDefPos[obj] == 0 || litDefPos[obj] < firstDefPos[obj]) {
			out[obj] = &lowerView{}
		}
	}
	return out
}

const helperStrIndexMaybeFold = `
fn __gosla_str_index_maybe_fold(hay: Str, needle: Str, from: i64, fold: bool) -> i64 {
    let hn: u64 = str_len(hay);
    let nn: u64 = str_len(needle);
    if from < 0 {
        return -1;
    };
    if from as u64 > hn {
        return -1;
    };
    if nn == 0 {
        return 0;
    };
    if nn > hn {
        return -1;
    };
    let r: i32 = 0;
    if fold {
        r = sa_string_index_of_fold(STR_PTR(hay), hn, STR_PTR(needle), nn, from as u64);
    } else {
        r = sa_string_index_of(STR_PTR(hay), hn, STR_PTR(needle), nn, from as u64);
    };
    if r < 0 {
        return -1;
    };
    return r as i64 - from;
}
`

func (e *emitter) emitReadFile(st *ast.AssignStmt, c *ast.CallExpr, valName string, valObj types.Object, errName string, define bool, errTmp string) error {
	e.useFs = true
	e.useStr = true
	rv := e.readViews[valObj]
	if rv == nil {
		e.useVecPacked = true
	}
	ptr, length, err := e.ioPathStr(c.Args[0])
	if err != nil {
		return err
	}
	e.bindVec(valName, "u8", define)
	if rv != nil {
		// View fusion (55661): one sa_fs_read_file_view call fills
		// the stash header directly; the Vec stays empty (never
		// read — scanReadViews proved it). On error the stash
		// keeps the empty-string header, matching Go's
		// string(nil) == "".
		rv.ptrVar = e.tmp()
		rv.lenVar = e.tmp()
		e.line("let %s: u64 = STR_PTR(\"\") as u64;", rv.ptrVar)
		e.line("let %s: u64 = 0;", rv.lenVar)
		rc := e.tmp()
		e.line("let %s: i32 = sa_fs_read_file_view(%s, %s, 1099511627776, &%s, &%s);", rc, ptr, length, rv.ptrVar, rv.lenVar)
		e.line("if %s != 0 { %s = %s; %s = STR_PTR(\"\") as u64; %s = 0; };", rc, errTmp, rc, rv.ptrVar, rv.lenVar)
		return nil
	}
	res := e.tmp()
	e.line("let %s: Result<u64, i32> = sa_fs_read_file(%s, %s, 1099511627776);", res, ptr, length)
	h := e.tmp()
	e.line("match %s {", res)
	e.ind++
	e.line("Ok(%s) => {", h)
	e.ind++
	blen := e.tmp()
	e.line("let %s: u64 = sa_fs_read_buffer_len(%s);", blen, h)
	bptr := e.tmp()
	e.line("let %s = sa_fs_read_buffer_data(%s);", bptr, h)
	e.line("%s = sa_vec_u8_extend_packed(%s, %s as ptr, %s);", valName, valName, bptr, blen)
	e.ind--
	e.line("},")
	et := e.tmp()
	e.line("Err(%s) => {", et)
	e.ind++
	e.line("%s = %s;", errTmp, et)
	e.ind--
	e.line("},")
	e.ind--
	e.line("};")
	return nil
}

// emitReadAllStdin lowers `b, err := io.ReadAll(os.Stdin)`: raw chunk
// reads into a [u8; 4096] array until n==0 (EOF) or a nonzero rc.
func (e *emitter) emitReadAllStdin(st *ast.AssignStmt, c *ast.CallExpr, valName, errName string, define bool, errTmp string) error {
	e.useIo = true
	e.bindVec(valName, "u8", define)
	stdin := e.tmp()
	e.line("let %s: u64 = sa_io_stdin();", stdin)
	buf := e.tmp()
	e.line("let %s: [u8; 4096] = [0; 4096];", buf)
	n := e.tmp()
	e.line("let %s: u64 = 0;", n)
	e.line("while true {")
	e.ind++
	rc := e.tmp()
	e.line("let %s: i32 = sa_io_read(%s, &%s, 4096, &%s);", rc, stdin, buf, n)
	e.line("if %s != 0 {", rc)
	e.ind++
	e.line("%s = %s;", errTmp, rc)
	e.line("break;")
	e.ind--
	e.line("};")
	e.line("if %s == 0 {", n)
	e.ind++
	e.line("break;")
	e.ind--
	e.line("};")
	// Chunk copy stays a push loop: array-element address is a
	// capability argument extend_packed rejects, and stdin
	// already measures ~155MB/s (scan-opt 49743).
	ctr := e.tmp()
	e.line("let %s: u64 = 0;", ctr)
	e.line("while %s < %s {", ctr, n)
	e.ind++
	e.line("%s.push(%s[%s]);", valName, buf, ctr)
	e.line("%s = %s + 1;", ctr, ctr)
	e.ind--
	e.line("}")
	e.ind--
	e.line("}")
	return nil
}

// emitAtoi lowers `n, err := strconv.Atoi(s)`: ASCII decimal parse with
// sign, syntax errors (code 1) and range errors (code 2, value clamped
// to MaxInt64 / MinInt64, matching Go).
func (e *emitter) emitAtoi(st *ast.AssignStmt, c *ast.CallExpr, valName, errName string, define bool, errTmp string) error {
	e.useStr = true
	stmp, err := e.bindStrTemp(c.Args[0])
	if err != nil {
		return err
	}
	if define {
		e.line("let %s: i64 = 0;", valName)
	} else {
		e.line("%s = 0;", valName)
	}
	slen := e.tmp()
	e.line("let %s: u64 = str_len(%s);", slen, stmp)
	idx := e.tmp()
	e.line("let %s: u64 = 0;", idx)
	neg := e.tmp()
	e.line("let %s: bool = false;", neg)
	e.line("if %s == 0 {", slen)
	e.ind++
	e.line("%s = 1;", errTmp)
	e.ind--
	e.line("} else {")
	e.ind++
	e.line("if str_byte_at(%s, 0) == 45 {", stmp)
	e.ind++
	e.line("%s = true;", neg)
	e.line("%s = 1;", idx)
	e.ind--
	e.line("} else if str_byte_at(%s, 0) == 43 {", stmp)
	e.ind++
	e.line("%s = 1;", idx)
	e.ind--
	e.line("};")
	e.line("if %s == %s {", idx, slen)
	e.ind++
	e.line("%s = 1;", errTmp)
	e.ind--
	e.line("};")
	e.line("while %s == 0 && %s < %s {", errTmp, idx, slen)
	e.ind++
	d := e.tmp()
	e.line("let %s = str_byte_at(%s, %s);", d, stmp, idx)
	e.line("if %s >= 48 && %s <= 57 {", d, d)
	e.ind++
	e.line("if %s > (9223372036854775807 - (%s - 48) as i64) / 10 {", valName, d)
	e.ind++
	e.line("if %s {", neg)
	e.ind++
	e.line("%s = 0 - 9223372036854775807 - 1;", valName)
	e.ind--
	e.line("} else {")
	e.ind++
	e.line("%s = 9223372036854775807;", valName)
	e.ind--
	e.line("};")
	e.line("%s = 2;", errTmp)
	e.ind--
	e.line("} else {")
	e.ind++
	e.line("%s = %s * 10 + (%s - 48) as i64;", valName, valName, d)
	e.ind--
	e.line("};")
	e.line("%s = %s + 1;", idx, idx)
	e.ind--
	e.line("} else {")
	e.ind++
	e.line("%s = 1;", errTmp)
	e.ind--
	e.line("};")
	e.ind--
	e.line("}")
	// Go returns 0 on a syntax error (the clamped value only on a
	// range error); drop the partially accumulated digits.
	e.line("if %s == 1 {", errTmp)
	e.ind++
	e.line("%s = 0;", valName)
	e.ind--
	e.line("};")
	e.line("if %s && %s == 0 {", neg, errTmp)
	e.ind++
	e.line("%s = 0 - %s;", valName, valName)
	e.ind--
	e.line("};")
	e.ind--
	e.line("};")
	return nil
}

// emitReadDir lowers `entries, err := os.ReadDir(path)`:
// sa_fs_read_dir_entries -> Result<u64, i32>; the whole Vec is
// reserved and filled by one sa_fs_dir_entries_bulk extern
// (muse 56246, replacing the per-entry sa_fs_dir_entries_entry
// loop from 53636) writing 32-byte __gosla_dir_entry records
// whose name Str borrows the snapshot name blob, kind maps
// 1=file 2=dir 3=symlink 255=other. The entries handle is deliberately not freed:
// the borrowed names must outlive the loop, and the old lowering
// leaked one registered buffer per name instead, so keeping one
// handle+blob per ReadDir call is strictly less. The runtime
// returns entries sorted by name (muse 53545 native sort in
// readDirEntries), matching Go os.ReadDir order without an emitted
// quicksort.
func (e *emitter) emitReadDir(st *ast.AssignStmt, c *ast.CallExpr, valName, errName string, define bool, errTmp string) error {
	if valName == "_" {
		valName = e.tmp()
		define = true
	}
	e.useFs = true
	e.useStr = true
	e.useVec = true
	e.useVecPacked = true
	e.needDirEntry = true
	ptr, length, err := e.ioPathStr(c.Args[0])
	if err != nil {
		return err
	}
	res := e.tmp()
	e.line("let %s: Result<u64, i32> = sa_fs_read_dir_entries(%s, %s, 1099511627776);", res, ptr, length)
	e.bindVec(valName, "__gosla_dir_entry", define)
	h := e.tmp()
	e.line("match %s {", res)
	e.ind++
	e.line("Ok(%s) => {", h)
	e.ind++
	// Bulk fill (56246) inside a helper: inline reserve/
	// set-len in the Ok arm trips PhiStateConflict 1015
	// against the Err arm's Vec state.
	e.needDirEntryFill = true
	e.line("%s = __gosla_dir_entries_fill(%s, %s);", valName, h, valName)
	e.ind--
	e.line("},")
	et := e.tmp()
	e.line("Err(%s) => {", et)
	e.ind++
	e.line("%s = %s;", errTmp, et)
	e.ind--
	e.line("},")
	e.ind--
	e.line("};")
	return nil
}

// emitStat lowers `info, err := os.Stat(path)` via sa_fs_metadata.
// Name is the path base element (Go FileInfo.Name), Size and IsDir
// come from the metadata handle. On error info is the zero struct.
func (e *emitter) emitStat(st *ast.AssignStmt, c *ast.CallExpr, valName, errName string, define bool, errTmp string) error {
	if valName == "_" {
		valName = e.tmp()
		define = true
	}
	e.useFs = true
	e.useStr = true
	e.needFileInfo = true
	e.needPathBase = true
	pathTmp, err := e.bindStrTemp(c.Args[0])
	if err != nil {
		return err
	}
	zero := `__gosla_file_info { name: Str { ptr: STR_PTR("") as u64, len: STR_LEN("") }, size: 0, is_dir: false }`
	if define {
		e.line("let %s: __gosla_file_info = %s;", valName, zero)
	} else {
		e.line("%s = %s;", valName, zero)
	}
	res := e.tmp()
	e.line("let %s: Result<u64, i32> = sa_fs_metadata(STR_PTR(%s), STR_LEN(%s));", res, pathTmp, pathTmp)
	h := e.tmp()
	e.line("match %s {", res)
	e.ind++
	e.line("Ok(%s) => {", h)
	e.ind++
	isDir := e.tmp()
	e.line("let %s: u8 = sa_fs_metadata_is_directory(%s);", isDir, h)
	sz := e.tmp()
	e.line("let %s: u64 = sa_fs_metadata_len(%s);", sz, h)
	e.line("%s = __gosla_file_info { name: __gosla_path_base(%s), size: %s as i64, is_dir: %s != 0 };", valName, pathTmp, sz, isDir)
	fr := e.tmp()
	// sa_fs_metadata_free is fallible (i32! in fs.sai): bind
	// unannotated, the Result value is discarded.
	e.line("let %s = sa_fs_metadata_free(%s);", fr, h)
	e.ind--
	e.line("},")
	et := e.tmp()
	e.line("Err(%s) => {", et)
	e.ind++
	e.line("%s = %s;", errTmp, et)
	e.ind--
	e.line("},")
	e.ind--
	e.line("};")
	return nil
}

// stdStream reports whether x is os.Stderr / os.Stdout and returns the
// sa_io accessor name.
func (e *emitter) stdStream(x ast.Expr) (string, bool) {
	if e.isPkgSel(x, "os", "Stderr") {
		return "sa_io_stderr", true
	}
	if e.isPkgSel(x, "os", "Stdout") {
		return "sa_io_stdout", true
	}
	return "", false
}

// writeStrPiece emits one sa_io_write_all of a Str-valued text to the
// stream handle temp.
func (e *emitter) writeStrPiece(handle, strText string) {
	t := e.tmp()
	e.line("let %s: Str = %s;", t, strText)
	rc := e.tmp()
	e.line("let %s: i32 = sa_io_write_all(%s, STR_PTR(%s), STR_LEN(%s));", rc, handle, t, t)
}

// writeLitPiece emits one sa_io_write_all of a literal byte string.
func (e *emitter) writeLitPiece(handle, lit string) {
	if lit == "" {
		return
	}
	e.writeStrPiece(handle, fmt.Sprintf("Str { ptr: STR_PTR(%q) as u64, len: STR_LEN(%q) }", lit, lit))
}

// printPiece is one Str-valued piece of an Fprint/Fprintf call.
// Literal pieces carry their bytes so adjacent literals merge into
// one iovec.
type printPiece struct {
	text  string
	lit   string
	isLit bool
}

func litPieceText(lit string) string {
	return fmt.Sprintf("Str { ptr: STR_PTR(%q) as u64, len: STR_LEN(%q) }", lit, lit)
}

func appendLitPiece(pieces []printPiece, lit string) []printPiece {
	if lit == "" {
		return pieces
	}
	if n := len(pieces); n > 0 && pieces[n-1].isLit {
		pieces[n-1].lit += lit
		pieces[n-1].text = litPieceText(pieces[n-1].lit)
		return pieces
	}
	return append(pieces, printPiece{text: litPieceText(lit), lit: lit, isLit: true})
}

// argPieces collects one Fprint/Fprintf operand as Str pieces:
// string as-is with + chains flattened (no concat copy), int via
// __gosla_i64_str. ok=false for a bool operand, whose branch shape
// keeps the per-piece write path. Anything else refuses.
func (e *emitter) argPieces(a ast.Expr) ([]printPiece, bool, error) {
	at := e.info.TypeOf(a)
	if at == nil {
		return nil, false, e.refuse(a.Pos(), "fmt.Fprint operand of unknown type")
	}
	if e.isString(at) {
		if ops, ok := e.flattenConcatChain(a, 64); ok {
			pieces := make([]printPiece, 0, len(ops))
			for _, op := range ops {
				v, err := e.strExpr(op)
				if err != nil {
					return nil, false, err
				}
				pieces = append(pieces, printPiece{text: v})
			}
			return pieces, true, nil
		}
		v, err := e.strExpr(a)
		if err != nil {
			return nil, false, err
		}
		return []printPiece{{text: v}}, true, nil
	}
	if b, ok := at.Underlying().(*types.Basic); ok {
		switch {
		case b.Info()&types.IsInteger != 0:
			v, err := e.expr(a)
			if err != nil {
				return nil, false, err
			}
			e.needI64Str = true
			return []printPiece{{text: fmt.Sprintf("__gosla_i64_str(%s as i64)", v)}}, true, nil
		case b.Kind() == types.Bool:
			return nil, false, nil
		}
	}
	return nil, false, e.refuse(a.Pos(), "fmt.Fprint operand of type %s not yet supported (string, int and bool only)", at)
}

// writePieces emits collected Fprint/Fprintf pieces: one piece is a
// plain sa_io_write_all; 2..64 pieces fuse into one
// __gosla_write_concatN gather-write (53484: per-piece write_all
// measured ~0.94us/piece at 625k calls); longer lists chunk by 64.
// Operands evaluate left to right as call arguments, then write
// once, matching the WriteString concat fusion.
func (e *emitter) writePieces(handle string, pieces []printPiece) {
	for len(pieces) > 0 {
		n := len(pieces)
		if n > 64 {
			n = 64
		}
		chunk := pieces[:n]
		pieces = pieces[n:]
		if n == 1 {
			e.writeStrPiece(handle, chunk[0].text)
			continue
		}
		if e.needWriteConcat == nil {
			e.needWriteConcat = map[int]bool{}
		}
		e.needWriteConcat[n] = true
		parts := make([]string, n)
		for i, p := range chunk {
			parts[i] = p.text
		}
		rc := e.tmp()
		e.line("let %s: i32 = __gosla_write_concat%d(%s, %s);", rc, n, handle, strings.Join(parts, ", "))
	}
}

// writeArgPiece emits one Fprint/Fprintf operand: string as-is, int
// via __gosla_i64_str, bool as true/false. Anything else refuses.
func (e *emitter) writeArgPiece(handle string, a ast.Expr) error {
	at := e.info.TypeOf(a)
	if at == nil {
		return e.refuse(a.Pos(), "fmt.Fprint operand of unknown type")
	}
	if e.isString(at) {
		v, err := e.strExpr(a)
		if err != nil {
			return err
		}
		e.writeStrPiece(handle, v)
		return nil
	}
	if b, ok := at.Underlying().(*types.Basic); ok {
		switch {
		case b.Info()&types.IsInteger != 0:
			v, err := e.expr(a)
			if err != nil {
				return err
			}
			e.needI64Str = true
			e.writeStrPiece(handle, fmt.Sprintf("__gosla_i64_str(%s as i64)", v))
			return nil
		case b.Kind() == types.Bool:
			v, err := e.expr(a)
			if err != nil {
				return err
			}
			// Branch so the operand evaluates exactly once.
			e.line("if %s {", v)
			e.ind++
			e.writeLitPiece(handle, "true")
			e.ind--
			e.line("} else {")
			e.ind++
			e.writeLitPiece(handle, "false")
			e.ind--
			e.line("};")
			return nil
		}
	}
	return e.refuse(a.Pos(), "fmt.Fprint operand of type %s not yet supported (string, int and bool only)", at)
}

// emitFprint lowers fmt.Fprint/Fprintln(os.Stderr|os.Stdout, args...)
// to sa_io_write_all pieces. Go spacing: Fprintln puts spaces between
// all operands and a trailing newline; Fprint puts spaces only
// between operands neither of which is a string.
func (e *emitter) emitFprint(c *ast.CallExpr, println bool) error {
	if len(c.Args) < 1 {
		return e.refuse(c.Pos(), "fmt.Fprint needs a writer argument")
	}
	accessor, ok := e.stdStream(c.Args[0])
	if !ok {
		return e.refuse(c.Args[0].Pos(), "fmt.Fprint writer is only supported for os.Stderr and os.Stdout")
	}
	e.useIo = true
	e.useStr = true
	handle := e.tmp()
	e.line("let %s: u64 = %s();", handle, accessor)
	// Fused path (53484): collect pieces and gather-write once.
	// A bool operand keeps the per-piece branch path below.
	var pieces []printPiece
	fused := true
	for _, a := range c.Args[1:] {
		if at := e.info.TypeOf(a); at != nil {
			if b, ok := at.Underlying().(*types.Basic); ok && b.Kind() == types.Bool {
				fused = false
			}
		}
	}
	for i, a := range c.Args[1:] {
		if !fused {
			break
		}
		if i > 0 {
			prevStr := e.isString(e.info.TypeOf(c.Args[i]))
			curStr := e.isString(e.info.TypeOf(a))
			if println || (!prevStr && !curStr) {
				pieces = appendLitPiece(pieces, " ")
			}
		}
		ps, ok, err := e.argPieces(a)
		if err != nil {
			return err
		}
		if !ok {
			fused = false
			break
		}
		pieces = append(pieces, ps...)
	}
	if fused {
		if println {
			pieces = appendLitPiece(pieces, "\n")
		}
		e.writePieces(handle, pieces)
		return nil
	}
	for i, a := range c.Args[1:] {
		if i > 0 {
			prevStr := e.isString(e.info.TypeOf(c.Args[i]))
			curStr := e.isString(e.info.TypeOf(a))
			if println || (!prevStr && !curStr) {
				e.writeLitPiece(handle, " ")
			}
		}
		if err := e.writeArgPiece(handle, a); err != nil {
			return err
		}
	}
	if println {
		e.writeLitPiece(handle, "\n")
	}
	return nil
}

// emitFprintf lowers fmt.Fprintf(os.Stderr|os.Stdout, format, args...)
// with a string-literal format: %d/%v/%s verbs and %% only (the
// fmt.Printf subset), written as exact byte pieces (newlines kept).
func (e *emitter) emitFprintf(c *ast.CallExpr) error {
	if len(c.Args) < 2 {
		return e.refuse(c.Pos(), "fmt.Fprintf needs a writer and a format argument")
	}
	accessor, ok := e.stdStream(c.Args[0])
	if !ok {
		return e.refuse(c.Args[0].Pos(), "fmt.Fprintf writer is only supported for os.Stderr and os.Stdout")
	}
	lit, ok := c.Args[1].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return e.refuse(c.Args[1].Pos(), "fmt.Fprintf format must be a string literal")
	}
	format, err := strconv.Unquote(lit.Value)
	if err != nil {
		return e.refuse(c.Args[1].Pos(), "fmt.Fprintf format literal does not unquote")
	}
	// Validate verbs before emitting anything.
	verbs := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		if i >= len(format) {
			return e.refuse(c.Args[1].Pos(), "fmt.Fprintf format ends with a bare %%")
		}
		switch format[i] {
		case '%':
		case 'd', 'v', 's':
			verbs++
		default:
			return e.refuse(c.Args[1].Pos(), "fmt.Fprintf verb %%%c not yet supported", format[i])
		}
	}
	if verbs != len(c.Args)-2 {
		return e.refuse(c.Pos(), "fmt.Fprintf format has %d verbs for %d args", verbs, len(c.Args)-2)
	}
	e.useIo = true
	e.useStr = true
	handle := e.tmp()
	e.line("let %s: u64 = %s();", handle, accessor)
	// Fused path (53484) as in emitFprint; a bool verb operand
	// keeps the per-piece branch path below.
	var pieces []printPiece
	fused := true
	for _, a := range c.Args[2:] {
		if at := e.info.TypeOf(a); at != nil {
			if b, ok := at.Underlying().(*types.Basic); ok && b.Kind() == types.Bool {
				fused = false
			}
		}
	}
	argIdx := 2
	start := 0
	for i := 0; i < len(format) && fused; i++ {
		if format[i] != '%' {
			continue
		}
		pieces = appendLitPiece(pieces, format[start:i])
		i++
		if format[i] == '%' {
			pieces = appendLitPiece(pieces, "%")
		} else {
			ps, ok, err := e.argPieces(c.Args[argIdx])
			if err != nil {
				return err
			}
			if !ok {
				fused = false
				break
			}
			pieces = append(pieces, ps...)
			argIdx++
		}
		start = i + 1
	}
	if fused {
		pieces = appendLitPiece(pieces, format[start:])
		e.writePieces(handle, pieces)
		return nil
	}
	argIdx = 2
	start = 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		e.writeLitPiece(handle, format[start:i])
		i++
		if format[i] == '%' {
			e.writeLitPiece(handle, "%")
		} else {
			if err := e.writeArgPiece(handle, c.Args[argIdx]); err != nil {
				return err
			}
			argIdx++
		}
		start = i + 1
	}
	e.writeLitPiece(handle, format[start:])
	return nil
}

// callValueMethod intercepts method calls on lowered DirEntry /
// FileInfo values and os.Stderr/os.Stdout WriteString/Write. It
// returns handled=false when the selector is not one of those.
func (e *emitter) callValueMethod(c *ast.CallExpr, sel *ast.SelectorExpr) (string, bool, error) {
	// os.Stderr.WriteString(s) / os.Stdout.WriteString(s)
	if accessor, ok := e.stdStream(sel.X); ok {
		switch sel.Sel.Name {
		case "WriteString":
			if len(c.Args) != 1 {
				return "", true, e.refuse(c.Pos(), "WriteString needs 1 arg")
			}
			e.useIo = true
			e.useStr = true
			handle := e.tmp()
			e.line("let %s: u64 = %s();", handle, accessor)
			// 52726 high print concat: WriteString(a+b+...+z) with
			// 2+ operands fuses into __gosla_write_concatN, which
			// extends one Vec<u8> and writes it directly, skipping
			// the str_from_bytes_v copy + registry round-trip the
			// __gosla_str_concatN result paid before WriteString.
			// Arity capped at 64 for the unrolled helpers;
			// longer chains keep the leftmost remainder as one
			// nested concat operand. Exception (54889 writev
			// flush batch): a slice chain whose bounds are
			// consecutive vec pairs (base[se[0]:se[1]] +
			// base[se[2]:se[3]] + ...) with arity > 64 fuses
			// into the __gosla_write_slice_pairs loop helper,
			// so one writev carries up to 1024 lines; the
			// unrolled concat256 blew the fn-size guard
			// (scanSource 32771 insns > 10000). C floor
			// wv256/wv1024 beat wv64 in both det windows.
			if ops, ok := e.flattenConcatChain(c.Args[0], 1024); ok {
				// 56985 prefix-pairs print: prefix + base[se[0]:se[1]]
				// + prefix + base[se[2]:se[3]] + ... (bounds may carry
				// one shared offset ident, se[si]:se[si+1]...) fuses
				// into the runtime prefix-pairs gather-write, so the
				// multi-source shape pays neither parts-slot stores
				// nor Vec index-read clones at flush (det23: parts
				// ~390ns/match + clone ~340ns on flat5000).
				// 57880 num-pairs print: [prefix +] strconv.Itoa(se[3i])
				// + ":" + base[se[3i+1]:se[3i+2]] + ... fuses into the
				// runtime num-pairs gather-write (itoa into stack
				// buffers), so the -n shape pays neither the fresh
				// []byte itoa alloc nor parts-slot stores per match.
				if prefix, base, vec, offset, count, ok := e.numSlicePairs(ops); ok {
					e.needWriteNumPairs = true
					rc := e.tmp()
					e.line("let %s: i32 = __gosla_write_num_pairs(%s, %s, %s, &%s, %s, %d);", rc, handle, prefix, base, vec, offset, count)
					return "", true, nil
				}
				if prefix, base, vec, offset, count, ok := e.prefixSlicePairs(ops); ok {
					e.needWritePairsPrefix = true
					rc := e.tmp()
					e.line("let %s: i32 = __gosla_write_slice_pairs_prefix(%s, %s, %s, &%s, %s, %d);", rc, handle, prefix, base, vec, offset, count)
					return "", true, nil
				}
				if base, _, ok := e.sliceChainBounds(ops); ok {
					if vec, offset, ok := e.slicePairsVecOffset(ops); ok && offset != "" {
						e.needWriteSlicePairsAt = true
						rc := e.tmp()
						e.line("let %s: i32 = __gosla_write_slice_pairs_at(%s, %s, &%s, %s, %d);", rc, handle, base, vec, offset, len(ops))
						return "", true, nil
					}
				}
				if len(ops) > 64 {
					if base, _, ok := e.sliceChainBounds(ops); ok {
						if vec, ok := slicePairsVec(ops); ok {
							e.needWriteSlicePairs = true
							rc := e.tmp()
							e.line("let %s: i32 = __gosla_write_slice_pairs(%s, %s, &%s, %d);", rc, handle, base, vec, len(ops))
							return "", true, nil
						}
					}
					ops, _ = e.flattenConcatChain(c.Args[0], 64)
				}
				// 53794 high scan kernel: a chain of slices of one
				// base string (text[a:b]+text[c:d]+...) fuses into
				// __gosla_write_slice_concatN, which builds iovecs
				// straight from the base buffer + bounds. The
				// generic path materialises each slice through
				// str_slice (alloc + copy + registry, ~84ns/line
				// with the parts append at 625k hits).
				if base, bounds, ok := e.sliceChainBounds(ops); ok {
					if e.needWriteSliceConcat == nil {
						e.needWriteSliceConcat = map[int]bool{}
					}
					e.needWriteSliceConcat[len(ops)] = true
					rc := e.tmp()
					e.line("let %s: i32 = __gosla_write_slice_concat%d(%s, %s, %s);", rc, len(ops), handle, base, strings.Join(bounds, ", "))
					return "", true, nil
				}
				parts := make([]string, len(ops))
				for i, op := range ops {
					v, err := e.strExpr(op)
					if err != nil {
						return "", true, err
					}
					parts[i] = v
				}
				if e.needWriteConcat == nil {
					e.needWriteConcat = map[int]bool{}
				}
				e.needWriteConcat[len(ops)] = true
				rc := e.tmp()
				e.line("let %s: i32 = __gosla_write_concat%d(%s, %s);", rc, len(ops), handle, strings.Join(parts, ", "))
				return "", true, nil
			}
			v, err := e.strExpr(c.Args[0])
			if err != nil {
				return "", true, err
			}
			e.writeStrPiece(handle, v)
			return "", true, nil
		default:
			return "", true, e.refuse(c.Pos(), "os.Stderr/os.Stdout method %s not yet supported (WriteString only)", sel.Sel.Name)
		}
	}
	rt := e.info.TypeOf(sel.X)
	if rt == nil {
		return "", false, nil
	}
	if isDirEntryType(rt) {
		e.needDirEntry = true
		e.useStr = true
		switch sel.Sel.Name {
		case "Name":
			if len(c.Args) != 0 {
				return "", true, e.refuse(c.Pos(), "DirEntry.Name needs 0 args")
			}
			v, err := e.expr(sel.X)
			if err != nil {
				return "", true, err
			}
			return fmt.Sprintf("Str { ptr: %s.name.ptr, len: %s.name.len }", v, v), true, nil
		case "IsDir":
			if len(c.Args) != 0 {
				return "", true, e.refuse(c.Pos(), "DirEntry.IsDir needs 0 args")
			}
			v, err := e.expr(sel.X)
			if err != nil {
				return "", true, err
			}
			return v + ".is_dir", true, nil
		case "Type":
			if len(c.Args) != 0 {
				return "", true, e.refuse(c.Pos(), "DirEntry.Type needs 0 args")
			}
			e.needDirEntryType = true
			v, err := e.expr(sel.X)
			if err != nil {
				return "", true, err
			}
			return fmt.Sprintf("__gosla_dir_entry_type(%s.kind)", v), true, nil
		default:
			return "", true, e.refuse(c.Pos(), "DirEntry.%s is not yet supported (Name, IsDir and Type only)", sel.Sel.Name)
		}
	}
	if isFileModeType(rt) {
		switch sel.Sel.Name {
		case "IsRegular":
			if len(c.Args) != 0 {
				return "", true, e.refuse(c.Pos(), "FileMode.IsRegular needs 0 args")
			}
			v, err := e.expr(sel.X)
			if err != nil {
				return "", true, err
			}
			// Type() carries type bits only (no perm bits), so
			// regular is exactly 0, as in Go.
			return "(" + v + " == 0)", true, nil
		case "IsDir":
			if len(c.Args) != 0 {
				return "", true, e.refuse(c.Pos(), "FileMode.IsDir needs 0 args")
			}
			v, err := e.expr(sel.X)
			if err != nil {
				return "", true, err
			}
			// ModeDir is the top type bit (1<<31); no other
			// FileMode bit reaches it.
			return "(" + v + " >= 2147483648)", true, nil
		default:
			return "", true, e.refuse(c.Pos(), "FileMode.%s is not yet supported (IsRegular and IsDir only)", sel.Sel.Name)
		}
	}
	if isFileInfoType(rt) {
		e.needFileInfo = true
		e.useStr = true
		switch sel.Sel.Name {
		case "Name":
			if len(c.Args) != 0 {
				return "", true, e.refuse(c.Pos(), "FileInfo.Name needs 0 args")
			}
			v, err := e.expr(sel.X)
			if err != nil {
				return "", true, err
			}
			return fmt.Sprintf("Str { ptr: %s.name.ptr, len: %s.name.len }", v, v), true, nil
		case "Size":
			if len(c.Args) != 0 {
				return "", true, e.refuse(c.Pos(), "FileInfo.Size needs 0 args")
			}
			v, err := e.expr(sel.X)
			if err != nil {
				return "", true, err
			}
			return v + ".size", true, nil
		case "IsDir":
			if len(c.Args) != 0 {
				return "", true, e.refuse(c.Pos(), "FileInfo.IsDir needs 0 args")
			}
			v, err := e.expr(sel.X)
			if err != nil {
				return "", true, err
			}
			return v + ".is_dir", true, nil
		default:
			return "", true, e.refuse(c.Pos(), "FileInfo.%s is not yet supported (Name, Size and IsDir only)", sel.Sel.Name)
		}
	}
	return "", false, nil
}

// emitHelpers writes the synthesised .sla helpers the flags request, after
// the user's functions (forward references are proven: raw probe r7 calls
// a helper defined after main).
func (e *emitter) emitHelpers() {
	if e.needHexVal {
		e.sb.WriteString(helperHexVal)
	}
	if e.needArgs {
		e.useEnv = true
		e.useStr = true
		e.useVec = true
		e.sb.WriteString(helperOsArgs)
	}
	if e.needStrContains || e.needStrIndex {
		e.useStr = true
		e.useVec = true
		e.sb.WriteString(helperStrIndex)
	}
	if e.needStrIndexFrom {
		e.useStr = true
		e.useVec = true
		e.sb.WriteString(helperStrIndexFrom)
	}
	if e.needStrIndexMaybeFold {
		e.useStr = true
		e.useVec = true
		e.sb.WriteString(helperStrIndexMaybeFold)
	}
	if e.needStrLastByte {
		e.useStr = true
		e.sb.WriteString(helperStrLastByte)
	}
	if e.needStrIndexByteRange {
		e.useStr = true
		e.sb.WriteString(helperStrIndexByteRange)
	}
	if e.needIndexNul {
		e.useStr = true
		e.sb.WriteString(helperIndexNul)
	}
	if e.needStrFromBytes {
		e.useStr = true
		e.useVec = true
		e.useVecPacked = true
		e.sb.WriteString(helperStrFromBytes)
	}
	if e.needStrContains {
		e.sb.WriteString(helperStrContains)
	}
	if e.needDirEntryType {
		e.sb.WriteString(helperDirEntryType)
	}
	if e.needDirEntryFill {
		e.useVec = true
		e.useVecPacked = true
		e.sb.WriteString(helperDirEntriesFill)
	}
	if e.needStrToLower {
		e.useStr = true
		e.useStringSai = true
		e.sb.WriteString(helperStrToLower)
	}
	if e.needBytesContains {
		e.useVec = true
		e.sb.WriteString(helperBytesContains)
	}
	if e.needBytesIndexByte {
		e.useVec = true
		e.sb.WriteString(helperBytesIndexByte)
	}
	if e.needPathBase {
		e.useStr = true
		e.sb.WriteString(helperPathBase)
	}
	if e.needI64Str {
		e.useStr = true
		e.useVec = true
		e.sb.WriteString(helperI64Str)
	}
	for n := 3; n <= 16; n++ {
		if e.needConcat[n] {
			e.useStr = true
			e.useVec = true
			e.useVecPacked = true
			e.sb.WriteString(strConcatHelper(n))
		}
	}
	for n := 2; n <= 64; n++ {
		if e.needWriteConcat[n] {
			e.useStr = true
			e.useVec = true
			e.useVecPacked = true
			e.useIo = true
			e.sb.WriteString(writeConcatHelper(n))
		}
	}
	for n := 2; n <= 64; n++ {
		if e.needWriteSliceConcat[n] {
			e.useStr = true
			e.useIo = true
			e.sb.WriteString(writeSliceConcatHelper(n))
		}
	}
	if e.needWriteSlicePairs {
		e.useStr = true
		e.useIo = true
		e.sb.WriteString(helperWriteSlicePairs)
	}
	if e.needWriteSlicePairsAt {
		e.useStr = true
		e.sb.WriteString(helperWriteSlicePairsAt)
	}
	if e.needWritePairsPrefix {
		e.useStr = true
		e.useIo = true
		e.sb.WriteString(helperWritePairsPrefix)
	}
	if e.needWriteNumPairs {
		e.useStr = true
		e.useIo = true
		e.sb.WriteString(helperWriteNumPairs)
	}
}

// sliceChainBounds reports whether every operand is a slice of the
// same simple string base (53794). Bounds are emitted as u64 texts
// in operand order (lo, hi, lo, hi, ...); implicit bounds take 0 /
// str_len(base), matching sliceExpr. The base text is emitted once
// as the helper's base argument; simpleStrBase guarantees the
// repeated bound-side base reference is side-effect-free.
func (e *emitter) sliceChainBounds(ops []ast.Expr) (string, []string, bool) {
	base := ""
	bounds := make([]string, 0, 2*len(ops))
	for _, op := range ops {
		se, ok := op.(*ast.SliceExpr)
		if !ok || se.Slice3 || se.Max != nil || !simpleStrBase(se.X) {
			return "", nil, false
		}
		xt := e.info.TypeOf(se.X)
		if xt == nil || !e.isString(xt) {
			return "", nil, false
		}
		b, err := e.strExpr(se.X)
		if err != nil {
			return "", nil, false
		}
		if base == "" {
			base = b
		} else if b != base {
			return "", nil, false
		}
		lo := "0 as u64"
		if se.Low != nil {
			l, err := e.expr(se.Low)
			if err != nil {
				return "", nil, false
			}
			lo = fmt.Sprintf("%s as u64", l)
		}
		hi := fmt.Sprintf("str_len(%s)", base)
		if se.High != nil {
			h, err := e.expr(se.High)
			if err != nil {
				return "", nil, false
			}
			hi = fmt.Sprintf("%s as u64", h)
		}
		bounds = append(bounds, lo, hi)
	}
	return base, bounds, true
}

// writeSliceConcatHelper renders __gosla_write_slice_concatN for
// fused WriteString slice chains (53794): iovecs point straight
// into the base buffer at each operand's bounds, so no str_slice
// copy is materialised. Bounds clamp to the base length (and hi
// to lo) instead of Go's slice panic; valid ranges write exactly
// the concatenated slices in one sa_io_writev_all.
func writeSliceConcatHelper(n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\nfn __gosla_write_slice_concat%d(handle: u64, base: Str", n)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, ", s%d: u64, e%d: u64", i, i)
	}
	fmt.Fprintf(&b, ") -> i32 {\n    let buf: [u64; %d] = [0; %d];\n", 2*n, 2*n)
	b.WriteString("    let blen: u64 = str_len(base);\n")
	b.WriteString("    let bptr: u64 = STR_PTR(base) as u64;\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "    let lo%d: u64 = s%d;\n", i, i)
		fmt.Fprintf(&b, "    if lo%d > blen { lo%d = blen; };\n", i, i)
		fmt.Fprintf(&b, "    let hi%d: u64 = e%d;\n", i, i)
		fmt.Fprintf(&b, "    if hi%d > blen { hi%d = blen; };\n", i, i)
		fmt.Fprintf(&b, "    if hi%d < lo%d { hi%d = lo%d; };\n", i, i, i, i)
		fmt.Fprintf(&b, "    buf[%d] = bptr + lo%d;\n", 2*i, i)
		fmt.Fprintf(&b, "    buf[%d] = hi%d - lo%d;\n", 2*i+1, i, i)
	}
	fmt.Fprintf(&b, "    return sa_io_writev_all(handle, &buf, %d, 16);\n}\n", n)
	return b.String()
}

// slicePairsVecOffset is slicePairsVec with one shared offset
// ident on every bound: base[se[si]:se[si+1]] +
// base[se[si+2]:se[si+3]] + ... (57358 deferred plain flush
// walks the retained bounds vec instead of resetting it).
// Returns the vec name and the emitted pair-offset text;
// offset is "" for the literal-bounds form.
func (e *emitter) slicePairsVecOffset(ops []ast.Expr) (string, string, bool) {
	vec := ""
	offsetName := ""
	offset := ""
	for i, op := range ops {
		se, ok := ast.Unparen(op).(*ast.SliceExpr)
		if !ok || se.Low == nil || se.High == nil || se.Max != nil {
			return "", "", false
		}
		for j, bound := range []ast.Expr{se.Low, se.High} {
			ix, ok := ast.Unparen(bound).(*ast.IndexExpr)
			if !ok {
				return "", "", false
			}
			id, ok := ast.Unparen(ix.X).(*ast.Ident)
			if !ok {
				return "", "", false
			}
			if vec == "" {
				vec = id.Name
			} else if id.Name != vec {
				return "", "", false
			}
			want := 2*i + j
			switch ix2 := ast.Unparen(ix.Index).(type) {
			case *ast.BasicLit:
				if ix2.Kind != token.INT {
					return "", "", false
				}
				n, err := strconv.Atoi(ix2.Value)
				if err != nil || n != want || offsetName != "" {
					return "", "", false
				}
			case *ast.Ident:
				if want != 0 {
					return "", "", false
				}
				if offsetName == "" {
					offsetName = ix2.Name
					v, err := e.expr(ix2)
					if err != nil {
						return "", "", false
					}
					offset = fmt.Sprintf("(%s as u64) / 2", v)
				} else if ix2.Name != offsetName {
					return "", "", false
				}
			case *ast.BinaryExpr:
				if ix2.Op != token.ADD {
					return "", "", false
				}
				oid, ok := ast.Unparen(ix2.X).(*ast.Ident)
				if !ok {
					return "", "", false
				}
				lit, ok := ast.Unparen(ix2.Y).(*ast.BasicLit)
				if !ok || lit.Kind != token.INT {
					return "", "", false
				}
				n, err := strconv.Atoi(lit.Value)
				if err != nil || n != want {
					return "", "", false
				}
				if offsetName == "" {
					offsetName = oid.Name
					v, err := e.expr(oid)
					if err != nil {
						return "", "", false
					}
					offset = fmt.Sprintf("(%s as u64) / 2", v)
				} else if oid.Name != offsetName {
					return "", "", false
				}
			default:
				return "", "", false
			}
		}
	}
	return vec, offset, vec != ""
}

// slicePairsVec reports whether every operand is a slice whose
// bounds are consecutive index pairs of one vec:
// base[se[0]:se[1]] + base[se[2]:se[3]] + ... (54889). The vec
// name is returned for the __gosla_write_slice_pairs call; the
// base itself is validated by sliceChainBounds.
func slicePairsVec(ops []ast.Expr) (string, bool) {
	vec := ""
	for i, op := range ops {
		se, ok := ast.Unparen(op).(*ast.SliceExpr)
		if !ok || se.Low == nil || se.High == nil || se.Max != nil {
			return "", false
		}
		for j, bound := range []ast.Expr{se.Low, se.High} {
			ix, ok := ast.Unparen(bound).(*ast.IndexExpr)
			if !ok {
				return "", false
			}
			id, ok := ast.Unparen(ix.X).(*ast.Ident)
			if !ok {
				return "", false
			}
			lit, ok := ast.Unparen(ix.Index).(*ast.BasicLit)
			if !ok || lit.Kind != token.INT {
				return "", false
			}
			n, err := strconv.Atoi(lit.Value)
			if err != nil || n != 2*i+j {
				return "", false
			}
			if vec == "" {
				vec = id.Name
			} else if id.Name != vec {
				return "", false
			}
		}
	}
	return vec, vec != ""
}

// helperWriteSlicePairs is the loop form of
// __gosla_write_slice_concatN (54889): one runtime
// sa_io_writev_pairs call gathers iovecs from the bounds vec
// in 1024-entry chunks. The SLA-side loop form measured
// slower than unrolled concat64 (Vec index reads per bound
// ate the syscall saving, focus windows load 45-52), so the
// loop lives in the runtime. The bounds vec is borrowed
// (&Vec): by-value Vec param deep-copied 512 i64 per flush
// (~11us/call measured, focus6 load 23-36).
const helperWriteSlicePairs = `
fn __gosla_write_slice_pairs(handle: u64, base: Str, se: &Vec<i64>, count: u64) -> i32 {
    return sa_io_writev_pairs(handle, STR_PTR(base), str_len(base), VEC_AS_PTR(se), count);
}
`

// helperWritePairsPrefix is the prefix+line form (56985): one
// runtime sa_io_writev_pairs_prefix call alternates the shared
// prefix iovec with each bounds-vec line slice of base.
// helperWriteSlicePairsAt is the offset form of
// __gosla_write_slice_pairs (57358): one runtime
// sa_io_writev_pairs_at call gathers from a pair offset in
// the retained bounds vec.
const helperWriteSlicePairsAt = `
fn __gosla_write_slice_pairs_at(handle: u64, base: Str, se: &Vec<i64>, offset: u64, count: u64) -> i32 {
    return sa_io_writev_pairs_at(handle, STR_PTR(base), str_len(base), VEC_AS_PTR(se), offset, count);
}
`

// helperWriteNumPairs is the -n form (57880): one runtime
// sa_io_writev_num_pairs call renders itoa(num)+":" into
// stack buffers and gathers prefix?/num/line iovecs from
// [num, lo, hi] triples.
const helperWriteNumPairs = `
fn __gosla_write_num_pairs(handle: u64, prefix: Str, base: Str, se: &Vec<i64>, offset: u64, count: u64) -> i32 {
    return sa_io_writev_num_pairs(handle, STR_PTR(prefix), str_len(prefix), STR_PTR(base), str_len(base), VEC_AS_PTR(se), offset, count);
}
`

const helperWritePairsPrefix = `
fn __gosla_write_slice_pairs_prefix(handle: u64, prefix: Str, base: Str, se: &Vec<i64>, offset: u64, count: u64) -> i32 {
    return sa_io_writev_pairs_prefix(handle, STR_PTR(prefix), str_len(prefix), STR_PTR(base), str_len(base), VEC_AS_PTR(se), offset, count);
}
`

// numSlicePairs reports whether ops repeat
// [prefix +] strconv.Itoa(se[3i]) + ":" + base[se[3i+1]:se[3i+2]]
// (57880), bounds optionally under one shared offset ident
// (se[si], se[si+1], se[si+2], se[si+3], ...). Returns
// emitted prefix/base texts (prefix is "" without the prefix
// operand), the vec name, the emitted triple-offset text and
// the line count.
func (e *emitter) numSlicePairs(ops []ast.Expr) (string, string, string, string, int, bool) {
	isItoa := func(x ast.Expr) (ast.Expr, bool) {
		call, ok := ast.Unparen(x).(*ast.CallExpr)
		if !ok || !e.isPkgSel(call.Fun, "strconv", "Itoa") || len(call.Args) != 1 {
			return nil, false
		}
		return call.Args[0], true
	}
	per := 0
	prefixName := ""
	if _, ok := isItoa(ops[0]); ok {
		per = 3
	} else if len(ops) >= 4 {
		pid, ok := ast.Unparen(ops[0]).(*ast.Ident)
		if !ok {
			return "", "", "", "", 0, false
		}
		if t := e.info.TypeOf(ops[0]); t == nil || !e.isString(t) {
			return "", "", "", "", 0, false
		}
		if _, ok := isItoa(ops[1]); !ok {
			return "", "", "", "", 0, false
		}
		per = 4
		prefixName = pid.Name
	} else {
		return "", "", "", "", 0, false
	}
	if len(ops)%per != 0 {
		return "", "", "", "", 0, false
	}
	lines := len(ops) / per
	base := ""
	vec := ""
	offsetName := ""
	offset := "0 as u64"
	// checkIdx verifies expr is vec[want] (literal) or
	// vec[offset+want] under the one shared offset ident.
	checkIdx := func(expr ast.Expr, want int) bool {
		ix, ok := ast.Unparen(expr).(*ast.IndexExpr)
		if !ok {
			return false
		}
		id, ok := ast.Unparen(ix.X).(*ast.Ident)
		if !ok {
			return false
		}
		if vec == "" {
			vec = id.Name
		} else if id.Name != vec {
			return false
		}
		switch ix2 := ast.Unparen(ix.Index).(type) {
		case *ast.BasicLit:
			if ix2.Kind != token.INT {
				return false
			}
			n, err := strconv.Atoi(ix2.Value)
			if err != nil || n != want || offsetName != "" {
				return false
			}
		case *ast.Ident:
			if want != 0 {
				return false
			}
			if offsetName == "" {
				offsetName = ix2.Name
				v, err := e.expr(ix2)
				if err != nil {
					return false
				}
				offset = fmt.Sprintf("(%s as u64) / 3", v)
			} else if ix2.Name != offsetName {
				return false
			}
		case *ast.BinaryExpr:
			if ix2.Op != token.ADD {
				return false
			}
			oid, ok := ast.Unparen(ix2.X).(*ast.Ident)
			if !ok {
				return false
			}
			lit, ok := ast.Unparen(ix2.Y).(*ast.BasicLit)
			if !ok || lit.Kind != token.INT {
				return false
			}
			n, err := strconv.Atoi(lit.Value)
			if err != nil || n != want {
				return false
			}
			if offsetName == "" {
				offsetName = oid.Name
				v, err := e.expr(oid)
				if err != nil {
					return false
				}
				offset = fmt.Sprintf("(%s as u64) / 3", v)
			} else if oid.Name != offsetName {
				return false
			}
		default:
			return false
		}
		return true
	}
	for i := 0; i < lines; i++ {
		opsI := ops[per*i : per*i+per]
		k := 0
		if per == 4 {
			p, ok := ast.Unparen(opsI[0]).(*ast.Ident)
			if !ok || p.Name != prefixName {
				return "", "", "", "", 0, false
			}
			k = 1
		}
		numArg, ok := isItoa(opsI[k])
		if !ok || !checkIdx(numArg, 3*i) {
			return "", "", "", "", 0, false
		}
		lit, ok := ast.Unparen(opsI[k+1]).(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || lit.Value != `":"` {
			return "", "", "", "", 0, false
		}
		se, ok := ast.Unparen(opsI[k+2]).(*ast.SliceExpr)
		if !ok || se.Slice3 || se.Max != nil || se.Low == nil || se.High == nil || !simpleStrBase(se.X) {
			return "", "", "", "", 0, false
		}
		if t := e.info.TypeOf(se.X); t == nil || !e.isString(t) {
			return "", "", "", "", 0, false
		}
		b, err := e.strExpr(se.X)
		if err != nil {
			return "", "", "", "", 0, false
		}
		if base == "" {
			base = b
		} else if b != base {
			return "", "", "", "", 0, false
		}
		if !checkIdx(se.Low, 3*i+1) || !checkIdx(se.High, 3*i+2) {
			return "", "", "", "", 0, false
		}
	}
	if vec == "" || vec == prefixName {
		return "", "", "", "", 0, false
	}
	prefix := `""`
	if per == 4 {
		p, err := e.strExpr(ops[0])
		if err != nil {
			return "", "", "", "", 0, false
		}
		prefix = p
	}
	return prefix, base, vec, offset, lines, true
}

// prefixSlicePairs reports whether ops alternate one string
// ident (prefix) with slices of one string base whose bounds
// are consecutive index pairs of one vec, optionally under one
// shared offset ident: prefix + base[se[si]:se[si+1]] + prefix
// + base[se[si+2]:se[si+3]] + ... (56985). Literal bounds
// (se[0]:se[1]...) are the offset-0 form. Returns emitted
// prefix/base texts, the vec name, the emitted offset text
// and the pair count.
func (e *emitter) prefixSlicePairs(ops []ast.Expr) (string, string, string, string, int, bool) {
	if len(ops) < 2 || len(ops)%2 != 0 {
		return "", "", "", "", 0, false
	}
	pid, ok := ast.Unparen(ops[0]).(*ast.Ident)
	if !ok {
		return "", "", "", "", 0, false
	}
	if t := e.info.TypeOf(ops[0]); t == nil || !e.isString(t) {
		return "", "", "", "", 0, false
	}
	base := ""
	vec := ""
	offsetName := ""
	offset := "0 as u64"
	for i := 0; i < len(ops)/2; i++ {
		p, ok := ast.Unparen(ops[2*i]).(*ast.Ident)
		if !ok || p.Name != pid.Name {
			return "", "", "", "", 0, false
		}
		se, ok := ast.Unparen(ops[2*i+1]).(*ast.SliceExpr)
		if !ok || se.Slice3 || se.Max != nil || se.Low == nil || se.High == nil || !simpleStrBase(se.X) {
			return "", "", "", "", 0, false
		}
		if t := e.info.TypeOf(se.X); t == nil || !e.isString(t) {
			return "", "", "", "", 0, false
		}
		b, err := e.strExpr(se.X)
		if err != nil {
			return "", "", "", "", 0, false
		}
		if base == "" {
			base = b
		} else if b != base {
			return "", "", "", "", 0, false
		}
		for j, bound := range []ast.Expr{se.Low, se.High} {
			ix, ok := ast.Unparen(bound).(*ast.IndexExpr)
			if !ok {
				return "", "", "", "", 0, false
			}
			id, ok := ast.Unparen(ix.X).(*ast.Ident)
			if !ok {
				return "", "", "", "", 0, false
			}
			if vec == "" {
				vec = id.Name
			} else if id.Name != vec {
				return "", "", "", "", 0, false
			}
			want := 2*i + j
			switch ix2 := ast.Unparen(ix.Index).(type) {
			case *ast.BasicLit:
				if ix2.Kind != token.INT {
					return "", "", "", "", 0, false
				}
				n, err := strconv.Atoi(ix2.Value)
				if err != nil || n != want || offsetName != "" {
					return "", "", "", "", 0, false
				}
			case *ast.Ident:
				if want != 0 {
					return "", "", "", "", 0, false
				}
				if offsetName == "" {
					offsetName = ix2.Name
					v, err := e.expr(ix2)
					if err != nil {
						return "", "", "", "", 0, false
					}
					offset = fmt.Sprintf("(%s as u64) / 2", v)
				} else if ix2.Name != offsetName {
					return "", "", "", "", 0, false
				}
			case *ast.BinaryExpr:
				if ix2.Op != token.ADD {
					return "", "", "", "", 0, false
				}
				oid, ok := ast.Unparen(ix2.X).(*ast.Ident)
				if !ok {
					return "", "", "", "", 0, false
				}
				lit, ok := ast.Unparen(ix2.Y).(*ast.BasicLit)
				if !ok || lit.Kind != token.INT {
					return "", "", "", "", 0, false
				}
				n, err := strconv.Atoi(lit.Value)
				if err != nil || n != want {
					return "", "", "", "", 0, false
				}
				if offsetName == "" {
					offsetName = oid.Name
					v, err := e.expr(oid)
					if err != nil {
						return "", "", "", "", 0, false
					}
					offset = fmt.Sprintf("(%s as u64) / 2", v)
				} else if oid.Name != offsetName {
					return "", "", "", "", 0, false
				}
			default:
				return "", "", "", "", 0, false
			}
		}
	}
	if vec == "" || vec == pid.Name {
		return "", "", "", "", 0, false
	}
	prefix, err := e.strExpr(ops[0])
	if err != nil {
		return "", "", "", "", 0, false
	}
	return prefix, base, vec, offset, len(ops) / 2, true
}
// flattenConcatChain splits a left-nested string + chain into its
// operands, keeping at most cap operands (the leftmost remainder
// stays one nested operand). ok=false below 2 operands (53484:
// 2-chains fuse too, the concat copy measured ~0.5us at 625k).
func (e *emitter) flattenConcatChain(x ast.Expr, cap int) ([]ast.Expr, bool) {
	be, ok := x.(*ast.BinaryExpr)
	if !ok || be.Op != token.ADD || !e.isString(e.info.TypeOf(be)) {
		return nil, false
	}
	ops := []ast.Expr{}
	cur := ast.Expr(be)
	for len(ops) < cap-1 {
		inner, ok := cur.(*ast.BinaryExpr)
		if !ok || inner.Op != token.ADD || !e.isString(e.info.TypeOf(inner)) {
			break
		}
		ops = append([]ast.Expr{inner.Y}, ops...)
		cur = inner.X
	}
	ops = append([]ast.Expr{cur}, ops...)
	if len(ops) < 2 {
		return nil, false
	}
	return ops, true
}

// writeConcatHelper renders __gosla_write_concatN for fused
// WriteString + chains (52726, writev 53229): operands are pushed
// into a Vec<u64> of {ptr, len} pairs (Vec<Str> elements are
// 8-byte handles, not inline Str), then one sa_io_writev_all
// gather-writes them; the
// old bulk-extend Vec<u8> build copied every operand byte
// (~112ns/operand measured 53229).
func writeConcatHelper(n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\nfn __gosla_write_concat%d(handle: u64", n)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, ", s%d: Str", i)
	}
	fmt.Fprintf(&b, ") -> i32 {\n    let buf: [u64; %d] = [0; %d];\n", 2*n, 2*n)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "    buf[%d] = STR_PTR(s%d) as u64;\n", 2*i, i)
		fmt.Fprintf(&b, "    buf[%d] = str_len(s%d);\n", 2*i+1, i)
	}
	fmt.Fprintf(&b, "    return sa_io_writev_all(handle, &buf, %d, 16);\n}\n", n)
	return b.String()
}

// strConcatHelper renders __gosla_str_concatN for flattened string
// + chains (scan-opt 49743: nested str_concat costs ~172us/op for
// a 3-chain at 5000 reps vs ~40us/op for one bulk-extend build;
// single concat stays on str_concat). Arity is capped at 16 by
// the call site; longer chains nest helpers.
func strConcatHelper(n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\nfn __gosla_str_concat%d(", n)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "s%d: Str", i)
	}
	b.WriteString(") -> Str {\n    let buf: Vec<u8> = Vec::new();\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "    buf = sa_vec_u8_extend_packed(buf, STR_PTR(s%d) as ptr, str_len(s%d));\n", i, i)
	}
	b.WriteString("    return str_from_bytes_v(buf);\n}\n")
	return b.String()
}

const helperHexVal = `
fn __gosla_hexval(h: u8) -> u64 {
    if h >= 48 && h <= 57 {
        return (h - 48) as u64;
    } else if h >= 97 && h <= 102 {
        return (h - 87) as u64;
    } else if h >= 65 && h <= 70 {
        return (h - 55) as u64;
    };
    return 0;
}
`

// helperOsArgs parses the JSON array sa_env_args_json returns
// (["prog","a","b c","q\"z"]) into a Vec<Str>, handling \" \\ \/ \b \f
// \n \r \t and \uXXXX (with surrogate pairs) and UTF-8-encoding the
// code points. Non-string JSON elements are skipped byte-wise.
const helperOsArgs = `
fn __gosla_os_args() -> Vec<Str> {
    let args: Vec<Str> = Vec::new();
    let buf: u64 = sa_env_args_json();
    let jlen: u64 = sa_env_buffer_len(buf);
    let jptr = sa_env_buffer_data(buf);
    let json: Str = Str { ptr: jptr as u64, len: jlen };
    let i: u64 = 0;
    while i < jlen {
        let c = str_byte_at(json, i);
        if c == 34 {
            i = i + 1;
            let acc: Vec<u8> = Vec::new();
            while i < jlen {
                let d = str_byte_at(json, i);
                if d == 34 {
                    i = i + 1;
                    break;
                } else if d == 92 {
                    i = i + 1;
                    let e = str_byte_at(json, i);
                    if e == 34 {
                        acc.push(34);
                        i = i + 1;
                    } else if e == 92 {
                        acc.push(92);
                        i = i + 1;
                    } else if e == 47 {
                        acc.push(47);
                        i = i + 1;
                    } else if e == 98 {
                        acc.push(8);
                        i = i + 1;
                    } else if e == 102 {
                        acc.push(12);
                        i = i + 1;
                    } else if e == 110 {
                        acc.push(10);
                        i = i + 1;
                    } else if e == 114 {
                        acc.push(13);
                        i = i + 1;
                    } else if e == 116 {
                        acc.push(9);
                        i = i + 1;
                    } else if e == 117 {
                        i = i + 1;
                        let cp: u64 = 0;
                        let k: u64 = 0;
                        while k < 4 {
                            cp = cp * 16 + __gosla_hexval(str_byte_at(json, i));
                            i = i + 1;
                            k = k + 1;
                        }
                        if cp >= 55296 && cp <= 56319 && i + 1 < jlen && str_byte_at(json, i) == 92 && str_byte_at(json, i + 1) == 117 {
                            i = i + 2;
                            let lo: u64 = 0;
                            let k2: u64 = 0;
                            while k2 < 4 {
                                lo = lo * 16 + __gosla_hexval(str_byte_at(json, i));
                                i = i + 1;
                                k2 = k2 + 1;
                            }
                            if lo >= 56320 && lo <= 57343 {
                                cp = 65536 + (cp - 55296) * 1024 + (lo - 56320);
                            };
                        };
                        if cp < 128 {
                            acc.push(cp as u8);
                        } else if cp < 2048 {
                            acc.push((192 + cp / 64) as u8);
                            acc.push((128 + cp % 64) as u8);
                        } else if cp < 65536 {
                            acc.push((224 + cp / 4096) as u8);
                            acc.push((128 + cp / 64 % 64) as u8);
                            acc.push((128 + cp % 64) as u8);
                        } else {
                            acc.push((240 + cp / 262144) as u8);
                            acc.push((128 + cp / 4096 % 64) as u8);
                            acc.push((128 + cp / 64 % 64) as u8);
                            acc.push((128 + cp % 64) as u8);
                        };
                    } else {
                        acc.push(e);
                        i = i + 1;
                    };
                } else {
                    acc.push(d);
                    i = i + 1;
                };
            }
            args.push(str_from_bytes_v(acc));
        } else {
            i = i + 1;
        };
    }
    let _ = sa_env_buffer_free(buf);
    return args;
}
`

// Native search (Index segment DM 50249): the emitted Horspool
// helper probed every byte through the str_byte_at extern on both
// hay and needle, which dominates the scan cells (10MB high-hit
// corpus, 65k matches: helper replica 138ms vs native loop
// 102ms incl. hay build; absent needle 144ms vs 85ms; load ~10).
// sa_string_index_of resolves the registry handles once and scans
// in the runtime. This supersedes the DM 49444 measurement
// (native ~1.69s/10MB absent) from before the F runtime fix
// (DM 50036: registry cursor + smp_allocator). Residuals: the
// runtime scan is a naive per-offset mem.eql loop, so adversarial
// needle/hay pairs degrade quadratically (Horspool degenerated
// there too); the i32 result caps hay at 2GiB, as the previous
// single-byte path already did.
const helperStrIndex = `
fn __gosla_str_index(hay: Str, needle: Str) -> i64 {
    let hn: u64 = str_len(hay);
    let nn: u64 = str_len(needle);
    if nn == 0 {
        return 0;
    };
    if nn > hn {
        return -1;
    };
    let r: i32 = sa_string_index_of(STR_PTR(hay), hn, STR_PTR(needle), nn, 0);
    return r as i64;
}
`

const helperStrContains = `
fn __gosla_str_contains(hay: Str, needle: Str) -> bool {
    return __gosla_str_index(hay, needle) >= 0;
}
`

// Low-wall 50710: Index(hay[from:], needle) without materialising
// the slice; sa_string_index_of already takes a `from` offset.
// Returns the Go-relative index (absolute - from), -1 when absent.
// from > len(hay) panics in Go slice evaluation; here it returns
// -1 (only reachable on a program that would panic in Go).
const helperStrIndexFrom = `
fn __gosla_str_index_from(hay: Str, needle: Str, from: i64) -> i64 {
    let hn: u64 = str_len(hay);
    let nn: u64 = str_len(needle);
    if from < 0 {
        return -1;
    };
    if from as u64 > hn {
        return -1;
    };
    if nn == 0 {
        return 0;
    };
    if nn > hn {
        return -1;
    };
    let r: i32 = sa_string_index_of(STR_PTR(hay), hn, STR_PTR(needle), nn, from as u64);
    if r < 0 {
        return -1;
    };
    return r as i64 - from;
}
`

// Walk-back wall (Muse 53159): non-pure hay for
// strings.LastIndexByte; bound is exclusive, result absolute.
const helperStrLastByte = `
fn __gosla_str_last_byte(hay: Str, bound: i64, c: i64) -> i64 {
    if bound <= 0 {
        return -1;
    };
    let r: i32 = sa_string_last_byte(STR_PTR(hay), str_len(hay), bound as u64, c as u64);
    return r as i64;
}
`

// Bounded IndexByte (57358): non-pure hay for
// strings.IndexByte over a slice range; relative result.
const helperStrIndexByteRange = `
fn __gosla_str_index_byte_range(hay: Str, from: i64, to: i64, c: i64) -> i64 {
    let r: i32 = sa_string_index_byte_range(STR_PTR(hay), str_len(hay), from as u64, to as u64, c as u64);
    return r as i64;
}
`

// Fused index/NUL (57358): non-pure hay/needle for the
// recognised helper idiom; packed result (rel+1, bit32 NUL).
const helperIndexNul = `
fn __gosla_index_nul(hay: Str, needle: Str, from: i64, fold: bool) -> i64 {
    return sa_string_index_rel_nul(STR_PTR(hay), str_len(hay), STR_PTR(needle), str_len(needle), from as u64, fold);
}
`

// isFusedIndexNulDecl recognises the fused index/NUL helper
// idiom (Muse 57358): a local function
//
//	func indexNulPacked(text string, needle string, pos int, fold bool) int {
//		search := text
//		if fold {
//			search = strings.ToLower(text)
//		}
//		rel := strings.Index(search[pos:], needle)
//		end := len(search)
//		if rel >= 0 {
//			end = pos + rel + len(needle)
//		}
//		packed := rel + 1
//		if strings.IndexByte(search[pos:end], 0) >= 0 {
//			packed = packed + 4294967296
//		}
//		return packed
//	}
//
// whose Go body is the exact two-traversal semantics (the
// oracle form). Calls lower to the runtime
// sa_string_index_rel_nul packed extern, which tracks NUL
// bytes inside the needle scan windows (det24: chunked
// interleaving did not beat two traversals under load; the
// fused window compare costs ~one traversal). Any deviation
// from the shape keeps the ordinary body emission. The
// declaration itself is still emitted (dead but valid), so
// taking the function as a value keeps working.
func (e *emitter) isFusedIndexNulDecl(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Body == nil || fn.Type.Params == nil || fn.Type.Results == nil {
		return false
	}
	var params []string
	var ptypes []types.Type
	for _, field := range fn.Type.Params.List {
		for _, n := range field.Names {
			params = append(params, n.Name)
			ptypes = append(ptypes, e.info.TypeOf(field.Type))
		}
	}
	if len(params) != 4 || fn.Type.Results.NumFields() != 1 {
		return false
	}
	if !e.isString(ptypes[0]) || !e.isString(ptypes[1]) || !e.isInt(ptypes[2]) {
		return false
	}
	if b, ok := ptypes[3].Underlying().(*types.Basic); !ok || b.Kind() != types.Bool {
		return false
	}
	if !e.isInt(e.info.TypeOf(fn.Type.Results.List[0].Type)) {
		return false
	}
	text, needle, pos, fold := params[0], params[1], params[2], params[3]
	ident := func(x ast.Expr, name string) bool {
		id, ok := ast.Unparen(x).(*ast.Ident)
		return ok && id.Name == name
	}
	assign := func(s ast.Stmt, tok token.Token) (string, ast.Expr, bool) {
		as, ok := s.(*ast.AssignStmt)
		if !ok || as.Tok != tok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			return "", nil, false
		}
		id, ok := as.Lhs[0].(*ast.Ident)
		if !ok {
			return "", nil, false
		}
		return id.Name, as.Rhs[0], true
	}
	body := fn.Body.List
	if len(body) != 8 {
		return false
	}
	search, rhs, ok := assign(body[0], token.DEFINE)
	if !ok || !ident(rhs, text) {
		return false
	}
	ifStmt, ok := body[1].(*ast.IfStmt)
	if !ok || ifStmt.Init != nil || ifStmt.Else != nil || !ident(ifStmt.Cond, fold) ||
		len(ifStmt.Body.List) != 1 {
		return false
	}
	lhs, rhs, ok := assign(ifStmt.Body.List[0], token.ASSIGN)
	if !ok || lhs != search {
		return false
	}
	call, ok := ast.Unparen(rhs).(*ast.CallExpr)
	if !ok || !e.isPkgSel(call.Fun, "strings", "ToLower") || len(call.Args) != 1 ||
		!ident(call.Args[0], text) {
		return false
	}
	rel, rhs, ok := assign(body[2], token.DEFINE)
	if !ok {
		return false
	}
	call, ok = ast.Unparen(rhs).(*ast.CallExpr)
	if !ok || !e.isPkgSel(call.Fun, "strings", "Index") || len(call.Args) != 2 ||
		!ident(call.Args[1], needle) {
		return false
	}
	se, ok := ast.Unparen(call.Args[0]).(*ast.SliceExpr)
	if !ok || se.Slice3 || se.High != nil || se.Low == nil ||
		!ident(se.X, search) || !ident(se.Low, pos) {
		return false
	}
	end, rhs, ok := assign(body[3], token.DEFINE)
	if !ok {
		return false
	}
	call, ok = ast.Unparen(rhs).(*ast.CallExpr)
	if !ok || !ident(call.Fun, "len") || len(call.Args) != 1 || !ident(call.Args[0], search) {
		return false
	}
	ifStmt, ok = body[4].(*ast.IfStmt)
	if !ok || ifStmt.Init != nil || ifStmt.Else != nil || len(ifStmt.Body.List) != 1 {
		return false
	}
	bin, ok := ast.Unparen(ifStmt.Cond).(*ast.BinaryExpr)
	if !ok || bin.Op != token.GEQ || !ident(bin.X, rel) {
		return false
	}
	if lit, ok := ast.Unparen(bin.Y).(*ast.BasicLit); !ok || lit.Value != "0" {
		return false
	}
	lhs, rhs, ok = assign(ifStmt.Body.List[0], token.ASSIGN)
	if !ok || lhs != end {
		return false
	}
	bin, ok = ast.Unparen(rhs).(*ast.BinaryExpr)
	if !ok || bin.Op != token.ADD {
		return false
	}
	bin2, ok := ast.Unparen(bin.X).(*ast.BinaryExpr)
	if !ok || bin2.Op != token.ADD || !ident(bin2.X, pos) || !ident(bin2.Y, rel) {
		return false
	}
	call, ok = ast.Unparen(bin.Y).(*ast.CallExpr)
	if !ok || !ident(call.Fun, "len") || len(call.Args) != 1 || !ident(call.Args[0], needle) {
		return false
	}
	packed, rhs, ok := assign(body[5], token.DEFINE)
	if !ok {
		return false
	}
	bin, ok = ast.Unparen(rhs).(*ast.BinaryExpr)
	if !ok || bin.Op != token.ADD || !ident(bin.X, rel) {
		return false
	}
	if lit, ok := ast.Unparen(bin.Y).(*ast.BasicLit); !ok || lit.Value != "1" {
		return false
	}
	ifStmt, ok = body[6].(*ast.IfStmt)
	if !ok || ifStmt.Init != nil || ifStmt.Else != nil || len(ifStmt.Body.List) != 1 {
		return false
	}
	bin, ok = ast.Unparen(ifStmt.Cond).(*ast.BinaryExpr)
	if !ok || bin.Op != token.GEQ {
		return false
	}
	if lit, ok := ast.Unparen(bin.Y).(*ast.BasicLit); !ok || lit.Value != "0" {
		return false
	}
	call, ok = ast.Unparen(bin.X).(*ast.CallExpr)
	if !ok || !e.isPkgSel(call.Fun, "strings", "IndexByte") || len(call.Args) != 2 {
		return false
	}
	if lit, ok := ast.Unparen(call.Args[1]).(*ast.BasicLit); !ok || lit.Value != "0" {
		return false
	}
	se, ok = ast.Unparen(call.Args[0]).(*ast.SliceExpr)
	if !ok || se.Slice3 || se.Low == nil || se.High == nil ||
		!ident(se.X, search) || !ident(se.Low, pos) || !ident(se.High, end) {
		return false
	}
	lhs, rhs, ok = assign(ifStmt.Body.List[0], token.ASSIGN)
	if !ok || lhs != packed {
		return false
	}
	bin, ok = ast.Unparen(rhs).(*ast.BinaryExpr)
	if !ok || bin.Op != token.ADD || !ident(bin.X, packed) {
		return false
	}
	if lit, ok := ast.Unparen(bin.Y).(*ast.BasicLit); !ok || lit.Value != "4294967296" {
		return false
	}
	ret, ok := body[7].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 || !ident(ret.Results[0], packed) {
		return false
	}
	return true
}

// Low-wall 50710: string([]byte) via one bulk packed extend into a
// fresh Vec<u8>, then str_from_bytes_v over the packed buffer.
const helperStrFromBytes = `
fn __gosla_str_from_bytes(data: Vec<u8>) -> Str {
    let buf: Vec<u8> = Vec::new();
    buf = sa_vec_u8_extend_from_vec(buf, &data, 0, len(data) as u64);
    return str_from_bytes_v(buf);
}
`

// Scan-opt 49743 bulk-copy + SLA per-byte lower loop measured
// ~0.55s/100MB; -i ASCII fast path 53716: that loop was ~713ms
// of sagrep -i's 716ms delta over plain high (whole-copy
// ToLower, lowerView fusion defeated by the hay parameter).
// Route through the runtime sa_string_to_lower_ascii extern
// (scalar native loop, windows w07 + JS shim mirrors already
// landed); ASCII-only lowering, as before, non-ASCII bytes
// pass through exact. The extern returns a registered buffer
// handle; sa_fmt_buffer_data resolves its data pointer.
const helperStrToLower = `
fn __gosla_str_to_lower(s: Str) -> Str {
    let h: u64 = sa_string_to_lower_ascii(STR_PTR(s), str_len(s));
    return Str { ptr: sa_fmt_buffer_data(h) as u64, len: str_len(s) };
}
`

const helperBytesContains = `
fn __gosla_bytes_contains(hay: Vec<u8>, needle: Vec<u8>) -> bool {
    let hn = len(hay);
    let nn = len(needle);
    if nn == 0 {
        return true;
    };
    if nn > hn {
        return false;
    };
    let skip: [u64; 256] = [nn as u64; 256];
    let j = 0;
    while j + 1 < nn {
        skip[needle[j] as u64] = (nn - 1 - j) as u64;
        j = j + 1;
    }
    let pos = 0;
    while pos + nn <= hn {
        let k = nn;
        let ok: bool = true;
        while k > 0 {
            k = k - 1;
            if hay[pos + k] != needle[k] {
                ok = false;
                break;
            };
        }
        if ok {
            return true;
        };
        pos = pos + skip[hay[pos + nn - 1] as u64] as i64;
    }
    return false;
}
`

const helperBytesIndexByte = `
fn __gosla_bytes_index_byte(hay: Vec<u8>, c: u8) -> i64 {
    let hn = len(hay);
    let i = 0;
    while i < hn {
        if hay[i] == c {
            return i as i64;
        };
        i = i + 1;
    }
    return -1;
}
`

const helperPathBase = `
fn __gosla_path_base(p: Str) -> Str {
    let n: u64 = str_len(p);
    if n == 0 {
        return Str { ptr: STR_PTR(".") as u64, len: STR_LEN(".") };
    };
    let end: u64 = n;
    while end > 1 && str_byte_at(p, end - 1) == 47 {
        end = end - 1;
    }
    let start: u64 = end;
    while start > 0 && str_byte_at(p, start - 1) != 47 {
        start = start - 1;
    }
    if start == end {
        return Str { ptr: STR_PTR("/") as u64, len: STR_LEN("/") };
    };
    return Str { ptr: STR_PTR(p) as u64 + start, len: end - start };
}
`

const helperI64Str = `
fn __gosla_i64_str(v: i64) -> Str {
    if v == 0 {
        return Str { ptr: STR_PTR("0") as u64, len: STR_LEN("0") };
    };
    let neg: bool = v < 0;
    let u: u64 = v as u64;
    if neg {
        u = (0 - (v + 1)) as u64 + 1;
    };
    let rev: Vec<u8> = Vec::new();
    while u > 0 {
        rev.push((48 + u % 10) as u8);
        u = u / 10;
    }
    let out: Vec<u8> = Vec::new();
    if neg {
        out.push(45);
    };
    let i = len(rev);
    while i > 0 {
        i = i - 1;
        out.push(rev[i]);
    }
    return str_from_bytes_v(out);
}
`

// checkHelperNameCollisions refuses a user function named __gosla_*:
// the synthesised helpers own that prefix.
func (e *emitter) checkHelperNameCollisions() error {
	for _, decl := range e.funcDecls {
		if strings.HasPrefix(decl.Name.Name, "__gosla_") {
			return e.refuse(decl.Pos(), "function name %q is reserved for the gosla IO helpers", decl.Name.Name)
		}
	}
	return nil
}

// ReadDir bulk fill (56246): reserve the entries Vec
// (8-byte boxed-handle slots) and let
// sa_fs_dir_entries_bulk write the slot pointers in one
// extern call. Value-threaded so both match arms in
// emitReadDir assign the same variable shape.
const helperDirEntriesFill = `
fn __gosla_dir_entries_fill(h: u64, v: Vec<__gosla_dir_entry>) -> Vec<__gosla_dir_entry> {
    let n: u64 = sa_fs_dir_entries_len(h);
    VEC_RESERVE_GROW(v, n, 8);
    VEC_SET_LEN(v, n);
    let dst: ptr = VEC_AS_PTR(v);
    let written: u64 = sa_fs_dir_entries_bulk(h, dst, n);
    return v;
}
`

// DirEntry.Type (52243): runtime kind (1=file 2=dir 3=symlink
// 255=other) to Go FileMode type bits.
const helperDirEntryType = `
fn __gosla_dir_entry_type(kind: i64) -> i64 {
    if kind == 1 {
        return 0;
    };
    if kind == 2 {
        return 2147483648;
    };
    if kind == 3 {
        return 134217728;
    };
    return 524288;
}
`
