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
package gosla

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// ioKind classifies a (T, error) call the emitter lowers.
type ioKind int

const (
	ioNone ioKind = iota
	ioReadFile
	ioReadAllStdin
	ioAtoi
	ioReadDir // recognised, refused: DirEntry surface pending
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
		return ioReadDir, true
	case "fmt.Scan", "fmt.Scanln", "fmt.Scanf":
		return ioScan, true
	}
	return ioNone, false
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
		a, err := e.strExpr(c.Args[0])
		if err != nil {
			return "", true, err
		}
		b, err := e.strExpr(c.Args[1])
		if err != nil {
			return "", true, err
		}
		if name == "Contains" {
			e.needStrContains = true
			return fmt.Sprintf("__gosla_str_contains(%s, %s)", a, b), true, nil
		}
		e.needStrIndex = true
		return fmt.Sprintf("__gosla_str_index(%s, %s)", a, b), true, nil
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
		if !ok || len(as.Lhs) != 2 || len(as.Rhs) != 1 {
			return true
		}
		c, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
		if !ok {
			return true
		}
		if _, ok := e.classifyIOCall(c); !ok {
			return true
		}
		id, ok := as.Lhs[1].(*ast.Ident)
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
	case ioReadDir:
		return e.refuse(c.Pos(), "os.ReadDir is not yet supported in this segment (directory listing needs a DirEntry surface; Walk/WalkDir callbacks cannot be lowered: the SLA language does not pass closures as function arguments)")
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
		if err := e.emitReadFile(st, c, valID.Name, errName, define, errTmp); err != nil {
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
// sa_fs_read_file -> Result<u64, i32>; on Ok, the buffer bytes are copied
// into a Vec<u8> via str_byte_at (raw u8 load); on Err the code is kept
// and b stays empty.
func (e *emitter) emitReadFile(st *ast.AssignStmt, c *ast.CallExpr, valName, errName string, define bool, errTmp string) error {
	e.useFs = true
	e.useStr = true
	ptr, length, err := e.ioPathStr(c.Args[0])
	if err != nil {
		return err
	}
	res := e.tmp()
	e.line("let %s: Result<u64, i32> = sa_fs_read_file(%s, %s, 1099511627776);", res, ptr, length)
	e.bindVec(valName, "u8", define)
	h := e.tmp()
	e.line("match %s {", res)
	e.ind++
	e.line("Ok(%s) => {", h)
	e.ind++
	blen := e.tmp()
	e.line("let %s: u64 = sa_fs_read_buffer_len(%s);", blen, h)
	bptr := e.tmp()
	e.line("let %s = sa_fs_read_buffer_data(%s);", bptr, h)
	bstr := e.tmp()
	e.line("let %s: Str = Str { ptr: %s as u64, len: %s };", bstr, bptr, blen)
	ctr := e.tmp()
	e.line("let %s: u64 = 0;", ctr)
	e.line("while %s < %s {", ctr, blen)
	e.ind++
	e.line("%s.push(str_byte_at(%s, %s));", valName, bstr, ctr)
	e.line("%s = %s + 1;", ctr, ctr)
	e.ind--
	e.line("}")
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
	if e.needStrContains {
		e.useStr = true
		e.sb.WriteString(helperStrContains)
	}
	if e.needStrIndex {
		e.useStr = true
		e.sb.WriteString(helperStrIndex)
	}
	if e.needStrToLower {
		e.useStr = true
		e.useVec = true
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

const helperStrContains = `
fn __gosla_str_contains(hay: Str, needle: Str) -> bool {
    let hn: u64 = str_len(hay);
    let nn: u64 = str_len(needle);
    if nn == 0 {
        return true;
    };
    if nn > hn {
        return false;
    };
    let i: u64 = 0;
    while i + nn <= hn {
        let j: u64 = 0;
        let ok: bool = true;
        while j < nn {
            if str_byte_at(hay, i + j) != str_byte_at(needle, j) {
                ok = false;
                break;
            };
            j = j + 1;
        }
        if ok {
            return true;
        };
        i = i + 1;
    }
    return false;
}
`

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
    let i: u64 = 0;
    while i + nn <= hn {
        let j: u64 = 0;
        let ok: bool = true;
        while j < nn {
            if str_byte_at(hay, i + j) != str_byte_at(needle, j) {
                ok = false;
                break;
            };
            j = j + 1;
        }
        if ok {
            return i as i64;
        };
        i = i + 1;
    }
    return -1;
}
`

const helperStrToLower = `
fn __gosla_str_to_lower(s: Str) -> Str {
    let n: u64 = str_len(s);
    let out: Vec<u8> = Vec::new();
    let i: u64 = 0;
    while i < n {
        let b = str_byte_at(s, i);
        if b >= 65 && b <= 90 {
            out.push(b + 32);
        } else {
            out.push(b);
        };
        i = i + 1;
    }
    return str_from_bytes_v(out);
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
    let i = 0;
    while i + nn <= hn {
        let j = 0;
        let ok: bool = true;
        while j < nn {
            if hay[i + j] != needle[j] {
                ok = false;
                break;
            };
            j = j + 1;
        }
        if ok {
            return true;
        };
        i = i + 1;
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
