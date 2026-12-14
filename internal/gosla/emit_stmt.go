package gosla

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// isMakeOrAppend reports whether x is a make()/append() call needing
// statement-level emission, and returns the call.
func asCall(x ast.Expr) *ast.CallExpr {
	c, _ := x.(*ast.CallExpr)
	return c
}

func builtinName(c *ast.CallExpr) string {
	if c == nil {
		return ""
	}
	if id, ok := c.Fun.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// bindTarget emits a let/assignment of value to name, handling make() specially.
func (e *emitter) bind(name, value string, define bool) {
	if define {
		e.line("let %s = %s;", name, value)
	} else {
		e.line("%s = %s;", name, value)
	}
}

// bindVec emits a Vec::new() binding. For a []string Vec the declaration
// is annotated `let name: Vec<Str> = Vec::new();`: the annotation pins
// the element type at declaration, because the codegen cannot resolve an
// indexed field access (e.g. the Str copy form's seen[k].ptr) when the
// element type is only inferred from a later push (probes W12/W13: an
// unannotated Vec<Str> whose first push comes after the first indexed
// use fails codegen with a detail-free CodegenError; the annotated form
// builds and runs). Re-assignment (define=false) needs no annotation —
// the type is already established.
func (e *emitter) bindVec(name, elemTy string, define bool) {
	if define {
		e.line("let %s: Vec<%s> = Vec::new();", name, elemTy)
	} else {
		e.line("%s = Vec::new();", name)
	}
}

// emitMakeSlice emits `Vec::new()` + zero fill for make([]T, n).
func (e *emitter) emitMakeSlice(name string, c *ast.CallExpr, define bool) error {
	if len(c.Args) < 1 || len(c.Args) > 2 {
		return e.refuse(c.Pos(), "make with %d args not yet supported", len(c.Args))
	}
	e.useVec = true
	st, ok := e.info.TypeOf(c.Args[0]).Underlying().(*types.Slice)
	if !ok {
		return e.refuse(c.Pos(), "make: unsupported slice type")
	}
	// A []string Vec is annotated Vec<Str> at declaration (see
	// bindVec): the annotation pins the element type before any push
	// or indexed use, so the codegen can resolve indexed field access
	// on Str elements. A []byte Vec is annotated Vec<u8> the same way:
	// without it the zero fill pushes a bare 0 (an i64 literal) and
	// the Vec infers Vec<i64>, so a later str_from_bytes_v reads
	// 8-byte elements as bytes (I3d probe: "h\0" instead of "hi").
	if e.isString(st.Elem()) {
		e.useStr = true
		e.bindVec(name, "Str", define)
	} else if b, ok := st.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Uint8 {
		e.bindVec(name, "u8", define)
	} else {
		e.bind(name, "Vec::new()", define)
	}
	if len(c.Args) == 2 {
		// The fill value is the element type's zero value, not a
		// hardcoded 0: make([]bool, n) must push false, make([]string, n)
		// must push "". An element type with no renderable zero value is
		// a located refusal, never a silent 0.
		zv, ok := e.zeroValue(st.Elem())
		if !ok {
			return e.refuse(c.Pos(), "make: zero value for element type %s not yet supported", st.Elem())
		}
		// A []string fill must push the empty Str, not "" (the Vec
		// holds Str values).
		if e.isString(st.Elem()) {
			e.useStr = true
			zv = `Str { ptr: STR_PTR("") as u64, len: STR_LEN("") }`
		}
		n, err := e.expr(c.Args[1])
		if err != nil {
			return err
		}
		ctr := e.tmp()
		e.line("let %s = 0;", ctr)
		e.line("while %s < %s {", ctr, n)
		e.ind++
		e.line("%s.push(%s);", name, zv)
		e.line("%s = %s + 1;", ctr, ctr)
		e.ind--
		e.line("}")
	}
	return nil
}

func (e *emitter) stmt(s ast.Stmt) error {
	switch st := s.(type) {
	case *ast.DeclStmt:
		gd, ok := st.Decl.(*ast.GenDecl)
		if !ok {
			return e.refuse(s.Pos(), "unsupported declaration statement")
		}
		if gd.Tok == token.CONST {
			return nil // folded at use sites
		}
		if gd.Tok != token.VAR {
			return e.refuse(s.Pos(), "unsupported declaration statement %s", gd.Tok)
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if i < len(vs.Values) {
					if err := e.bindValue(n.Name, vs.Values[i], true); err != nil {
						return err
					}
				} else {
					zt, ok := e.zeroValue(e.info.TypeOf(vs.Type))
					if !ok {
						return e.refuse(s.Pos(), "var without value of this type not yet supported")
					}
					e.bind(n.Name, zt, true)
				}
			}
		}
		return nil
	case *ast.AssignStmt:
		return e.assign(st)
	case *ast.IncDecStmt:
		return e.incDec(st)
	case *ast.GoStmt:
		return e.goStmt(st)
	case *ast.SendStmt:
		return e.sendStmt(st)
	case *ast.SelectStmt:
		return e.selectStmt(st)
	case *ast.ReturnStmt:
		if e.liveGo() {
			return e.refuse(s.Pos(), "return with live goroutines/channels not yet supported")
		}
		if len(st.Results) == 0 {
			if e.inMain {
				// A bare return in main exits 0. Emitting `return;`
				// in a fn declared -> i32 is a type error
				// (TypeMismatch in return void, p_readfile probe).
				e.line("return 0;")
			} else {
				e.line("return;")
			}
			return nil
		}
		if len(st.Results) > 1 {
			return e.refuse(s.Pos(), "multiple return values not yet supported")
		}
		// I2 (G4): a string result is declared Str, so a string-typed
		// return expression is converted via strExpr (literal -> struct
		// literal at the site; native-String local -> STR_PTR/STR_LEN
		// wrap; already-Str values pass through, including the
		// field-by-field copy for Vec<Str> elements).
		var v string
		var err error
		if e.fnRetStr && e.isString(e.info.TypeOf(st.Results[0])) {
			v, err = e.strExpr(st.Results[0])
		} else {
			v, err = e.expr(st.Results[0])
		}
		if err != nil {
			return err
		}
		e.line("return %s;", v)
		return nil
	case *ast.ExprStmt:
		if c := asCall(st.X); builtinName(c) == "delete" {
			if len(c.Args) != 2 {
				return e.refuse(s.Pos(), "delete needs 2 args")
			}
			mv, err := e.expr(c.Args[0])
			if err != nil {
				return err
			}
			kv, err := e.expr(c.Args[1])
			if err != nil {
				return err
			}
			e.useMap = true
			e.line("%s.remove(%s);", mv, kv)
			return nil
		}
		v, err := e.expr(st.X)
		if err != nil {
			return err
		}
		if v != "" {
			e.line("%s;", v)
		}
		return nil
	case *ast.BranchStmt:
		switch st.Tok {
		case token.BREAK:
			if st.Label != nil {
				return e.refuse(s.Pos(), "labelled break not yet supported")
			}
			e.line("break;")
			return nil
		case token.CONTINUE:
			if st.Label != nil {
				return e.refuse(s.Pos(), "labelled continue not yet supported")
			}
			if n := len(e.loopContinue); n > 0 && e.loopContinue[n-1] != "" {
				e.line("%s", e.loopContinue[n-1])
			}
			e.line("continue;")
			return nil
		default:
			return e.refuse(s.Pos(), "unsupported branch statement %s", st.Tok)
		}
	case *ast.IfStmt:
		return e.ifStmt(st)
	case *ast.ForStmt:
		return e.forStmt(st)
	case *ast.RangeStmt:
		return e.rangeStmt(st)
	case *ast.SwitchStmt:
		return e.switchStmt(st)
	case *ast.BlockStmt:
		return e.block(st, true)
	default:
		return e.refuse(s.Pos(), "unsupported statement %T", s)
	}
}

// zeroValue renders the Go zero value for arrays and scalars.
func (e *emitter) zeroValue(t types.Type) (string, bool) {
	if t == nil {
		return "", false
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
			types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64, types.Uintptr:
			return "0", true
		case types.Float32, types.Float64:
			return "0.0", true
		case types.Bool:
			return "false", true
		case types.String:
			return `""`, true
		}
	case *types.Array:
		ez, ok := e.zeroValue(u.Elem())
		if !ok {
			return "", false
		}
		out := "["
		for i := int64(0); i < u.Len(); i++ {
			if i > 0 {
				out += ", "
			}
			out += ez
		}
		return out + "]", true
	case *types.Pointer:
		// G6 (task 170, Muse DM 48204): a *T zero value is the null
		// pointer. ptr::null::<T>() is the SLA null (determination
		// s04d; raw probe r7). This also narrows the G8 missing-field
		// refusal: S{} with a *T field now emits p: ptr::null::<T>()
		// instead of refusing. A type with no SLA rendering still
		// refuses (ok=false).
		et, ok := e.slaType(u.Elem())
		if !ok {
			return "", false
		}
		e.usePtr = true
		return fmt.Sprintf("ptr::null::<%s>()", et), true
	}
	return "", false
}

// emitSliceLit emits `name = Vec::new()` + one push per element for a
// []T{...} literal in binding position. String elements are converted
// to Str (Vec<Str>). A slice literal anywhere else is a positioned
// refusal (compositeLit only handles structs/arrays as expressions).
func (e *emitter) emitSliceLit(name string, ex *ast.CompositeLit, define bool) error {
	t := e.info.TypeOf(ex)
	if t == nil {
		return e.refuse(ex.Pos(), "slice literal of unknown type")
	}
	st, ok := t.Underlying().(*types.Slice)
	if !ok {
		return e.refuse(ex.Pos(), "slice literal of non-slice type")
	}
	e.useVec = true
	elemStr := e.isString(st.Elem())
	// A []string Vec is annotated Vec<Str> at declaration (see
	// bindVec). A []byte Vec is annotated Vec<u8> the same way:
	// without it the push of an i64 literal (104) infers Vec<i64>,
	// and a later str_from_bytes_v reads 8-byte elements as bytes
	// (I3d probe: "h\0" instead of "hi").
	if elemStr {
		e.useStr = true
		e.bindVec(name, "Str", define)
	} else if b, ok := st.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Uint8 {
		e.bindVec(name, "u8", define)
	} else {
		e.bind(name, "Vec::new()", define)
	}
	for _, elt := range ex.Elts {
		if _, isKV := elt.(*ast.KeyValueExpr); isKV {
			return e.refuse(ex.Pos(), "indexed slice literal elements not yet supported")
		}
		var v string
		var err error
		if elemStr {
			v, err = e.strExpr(elt)
		} else {
			v, err = e.expr(elt)
		}
		if err != nil {
			return err
		}
		e.line("%s.push(%s);", name, v)
	}
	return nil
}

func (e *emitter) bindValue(name string, val ast.Expr, define bool) error {
	if c := asCall(val); c != nil {
		switch builtinName(c) {
		case "make":
			return e.bindMake(name, c, define)
		case "append":
			return e.refuse(val.Pos(), "append outside an assignment not yet supported")
		}
	}
	// []T{...} literal in binding position: Vec::new() + pushes.
	if cl, ok := val.(*ast.CompositeLit); ok {
		if ct := e.info.TypeOf(cl); ct != nil {
			if _, isSlice := ct.Underlying().(*types.Slice); isSlice {
				return e.emitSliceLit(name, cl, define)
			}
		}
	}
	// String bindings: a Str-target name, or a name already holding Str,
	// binds a Str value (strExpr converts a native String); a
	// Str-yielding value is already Str. Anything else stays native.
	if e.isString(e.info.TypeOf(val)) {
		if e.strTargets[name] || e.strVars[name] {
			e.strVars[name] = true
			v, err := e.strExpr(val)
			if err != nil {
				return err
			}
			e.bind(name, v, define)
			return nil
		}
		if e.yieldsStr(val) {
			e.strVars[name] = true
		}
	}
	// DirEntry element binding: a plain let-copy of the struct
	// double-frees the name Str at scope exit (raw probe r10);
	// bind a header-copy literal instead.
	if isDirEntryType(e.info.TypeOf(val)) {
		v, err := e.expr(val)
		if err != nil {
			return err
		}
		e.needDirEntry = true
		e.useStr = true
		e.bind(name, fmt.Sprintf("__gosla_dir_entry { name: Str { ptr: %s.name.ptr, len: %s.name.len }, is_dir: %s.is_dir, kind: %s.kind }", v, v, v, v), define)
		return nil
	}
	v, err := e.assignmentExpr(val)
	if err != nil {
		return err
	}
	if v == "" {
		// Statement-level calls (fmt.Fprintln, os.Exit, ...) emit
		// their effect and return no value text; binding that
		// would emit `let name = ;`. Refuse loudly.
		return e.refuse(val.Pos(), "this call has no usable result value here (statement position only)")
	}
	e.bind(name, v, define)
	return nil
}

func (e *emitter) bindMake(name string, c *ast.CallExpr, define bool) error {
	ct := e.info.TypeOf(c)
	if ct == nil {
		return e.refuse(c.Pos(), "make: unknown type")
	}
	switch ct.Underlying().(type) {
	case *types.Slice:
		return e.emitMakeSlice(name, c, define)
	case *types.Chan:
		return e.makeChan(name, c, define)
	case *types.Map:
		e.useMap = true
		e.bind(name, "HashMap::new()", define)
		return nil
	default:
		return e.refuse(c.Pos(), "make of %T not yet supported", ct.Underlying())
	}
}

func (e *emitter) assign(st *ast.AssignStmt) error {
	// Receive assignment: v := <-ch / v, ok := <-ch (any target count).
	if len(st.Rhs) == 1 {
		if chX, isRecv := recvChan(st.Rhs[0]); isRecv {
			return e.recvAssign(st.Lhs, chX, st.Tok == token.DEFINE, st.Pos())
		}
	}
	// IO unlock: `v, err := <(T, error) call>` / `v, _ := ...`.
	if len(st.Lhs) == 2 && len(st.Rhs) == 1 {
		if c, ok := ast.Unparen(st.Rhs[0]).(*ast.CallExpr); ok {
			if kind, ok := e.classifyIOCall(c); ok {
				return e.assignIOCall(st, kind, c)
			}
		}
	}
	if len(st.Lhs) != 1 || len(st.Rhs) != 1 {
		// DirEntry/FileInfo method calls in multi-assign position
		// (info, _ := e.Info()) refuse with their specific message.
		if len(st.Rhs) == 1 {
			if c, ok := ast.Unparen(st.Rhs[0]).(*ast.CallExpr); ok {
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
					if _, handled, err := e.callValueMethod(c, sel); handled {
						return err
					}
				}
			}
		}
		return e.refuse(st.Pos(), "multiple assignment not yet supported")
	}
	// Lower-view fusion (52059): hay = src / hay = strings.ToLower(src)
	// where hay is a lowerView binds the source header and sets the
	// fold flag instead of materialising the lowered copy.
	if len(st.Lhs) == 1 && len(st.Rhs) == 1 && (st.Tok == token.DEFINE || st.Tok == token.ASSIGN) {
		if id, ok := st.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
			obj := e.info.Defs[id]
			if obj == nil {
				obj = e.info.Uses[id]
			}
			if lv := e.lowerViews[obj]; lv != nil {
				rhs := ast.Unparen(st.Rhs[0])
				fold := false
				srcExpr := rhs
				if c, ok := rhs.(*ast.CallExpr); ok && e.isPkgSel(c.Fun, "strings", "ToLower") && len(c.Args) == 1 {
					fold = true
					srcExpr = ast.Unparen(c.Args[0])
				}
				// Header copy, not a move: the source stays live
				// for printing (sagrep prints original lines).
				v, err := e.strExpr(srcExpr)
				if err != nil {
					return err
				}
				if srcID, ok := srcExpr.(*ast.Ident); ok && e.strVars[srcID.Name] {
					v = fmt.Sprintf("Str { ptr: %s.ptr, len: %s.len }", srcID.Name, srcID.Name)
				}
				e.strVars[id.Name] = true
				e.bind(id.Name, v, st.Tok == token.DEFINE)
				if lv.flagVar == "" {
					lv.flagVar = e.tmp()
				}
				if !lv.declared {
					e.line("let %s: bool = %v;", lv.flagVar, fold)
					lv.declared = true
				} else {
					e.line("%s = %v;", lv.flagVar, fold)
				}
				return nil
			}
		}
	}
	rhs := st.Rhs[0]
	lhs := st.Lhs[0]
	if id, ok := lhs.(*ast.Ident); ok && id.Name == "_" {
		// Discard the result, not its evaluation. In particular, this
		// must not use the in-place append lowering for a real target.
		v, err := e.assignmentExpr(rhs)
		if err != nil {
			return err
		}
		// Reading a bare name cannot have effects. Do not turn this
		// no-op into an SLA move/discard of a live Go binding.
		if _, isName := ast.Unparen(rhs).(*ast.Ident); !isName && v != "" {
			e.line("let _ = %s;", v)
		}
		return nil
	}
	// x = x[:0] -> Vec clear via pop loop (Muse 53159): parts
	// reset every 64 hits was parts = []string{} (fresh Vec +
	// growth reallocs 1..64 per flush); SLA Vec has no
	// clear/truncate/set_len surface yet, pop retains capacity.
	if st.Tok == token.ASSIGN {
		if id, ok := lhs.(*ast.Ident); ok {
			if se, ok := ast.Unparen(rhs).(*ast.SliceExpr); ok && !se.Slice3 && se.Low == nil && se.High != nil {
				if base, ok := ast.Unparen(se.X).(*ast.Ident); ok && base.Name == id.Name {
					if lit, ok := se.High.(*ast.BasicLit); ok && lit.Value == "0" {
						if _, isSlice := e.info.TypeOf(lhs).Underlying().(*types.Slice); isSlice {
							e.useVec = true
							e.useOption = true
							e.line("while len(%s) > 0 {", id.Name)
							e.ind++
							e.line("%s.pop();", id.Name)
							e.ind--
							e.line("}")
							return nil
						}
					}
				}
			}
		}
	}
	// s = append(s, v) → s.push(v); a string element is converted to
	// Str when the slice holds strings (Vec<Str>).
	if c := asCall(rhs); builtinName(c) == "append" {
		if len(c.Args) != 2 {
			return e.refuse(st.Pos(), "append with %d args not yet supported", len(c.Args))
		}
		sv, err := e.expr(c.Args[0])
		if err != nil {
			return err
		}
		var vv string
		if st2, ok := e.info.TypeOf(c.Args[0]).Underlying().(*types.Slice); ok && e.isString(st2.Elem()) {
			vv, err = e.strExpr(c.Args[1])
		} else {
			vv, err = e.expr(c.Args[1])
		}
		if err != nil {
			return err
		}
		e.useVec = true
		e.line("%s.push(%s);", sv, vv)
		return nil
	}
	switch lt := lhs.(type) {
	case *ast.Ident:
		if st.Tok == token.DEFINE {
			return e.bindValue(lt.Name, rhs, true)
		}
		if st.Tok == token.ASSIGN {
			return e.bindValue(lt.Name, rhs, false)
		}
		// compound assignment on a plain variable
		if st.Tok == token.ADD_ASSIGN && e.isString(e.info.TypeOf(lhs)) {
			// s += x: s already holds Str (the pre-scan marks +=
			// targets, so the binding was emitted as Str); the result
			// is Str and s stays Str.
			lv, err := e.strExpr(lhs)
			if err != nil {
				return err
			}
			rv, err := e.strExpr(rhs)
			if err != nil {
				return err
			}
			e.strVars[lt.Name] = true
			e.line("%s = str_concat(%s, %s);", lt.Name, lv, rv)
			return nil
		}
		v, err := e.expr(rhs)
		if err != nil {
			return err
		}
		op, ok := compoundOp(st.Tok)
		if !ok {
			return e.refuse(st.Pos(), "unsupported assignment operator %s", st.Tok)
		}
		e.line("%s = (%s %s %s);", lt.Name, lt.Name, op, v)
		return nil
	case *ast.IndexExpr:
		v, err := e.expr(rhs)
		if err != nil {
			return err
		}
		if st.Tok != token.ASSIGN {
			return e.refuse(st.Pos(), "compound assignment to an index not yet supported")
		}
		xt := e.info.TypeOf(lt.X)
		if _, isMap := xt.Underlying().(*types.Map); isMap {
			mv, err := e.expr(lt.X)
			if err != nil {
				return err
			}
			kv, err := e.expr(lt.Index)
			if err != nil {
				return err
			}
			e.useMap = true
			e.line("%s.insert(%s, %s);", mv, kv, v)
			return nil
		}
		xv, err := e.expr(lt.X)
		if err != nil {
			return err
		}
		iv, err := e.expr(lt.Index)
		if err != nil {
			return err
		}
		e.line("%s[%s] = %s;", xv, iv, v)
		return nil
	case *ast.SelectorExpr:
		v, err := e.expr(rhs)
		if err != nil {
			return err
		}
		if st.Tok != token.ASSIGN {
			// Compound on a field: render the target through
			// lvalueOnce so a non-trivial base is evaluated exactly
			// once (item 1: the old code emitted the base text
			// twice, so a[marker(1)].B += 1 ran the index twice).
			// The RHS text is computed first, as in the other
			// assignment branches; lvalueOnce emits its binding
			// lines before the assignment line, so at run time the
			// base still evaluates before the RHS, in Go order.
			op, ok := compoundOp(st.Tok)
			if !ok {
				return e.refuse(st.Pos(), "unsupported assignment operator %s", st.Tok)
			}
			p, err := e.lvalueOnce(lt, "compound assignment")
			if err != nil {
				return err
			}
			e.line("%s = (%s %s %s);", p.text, p.read, op, v)
			return nil
		}
		xv, err := e.expr(lt.X)
		if err != nil {
			return err
		}
		e.line("%s.%s = %s;", xv, fieldName(lt.Sel.Name), v)
		return nil
	default:
		return e.refuse(st.Pos(), "unsupported assignment target %T", lhs)
	}
}

func compoundOp(t token.Token) (string, bool) {
	switch t {
	case token.ADD_ASSIGN:
		return "+", true
	case token.SUB_ASSIGN:
		return "-", true
	case token.MUL_ASSIGN:
		return "*", true
	case token.QUO_ASSIGN:
		return "/", true
	case token.REM_ASSIGN:
		return "%", true
	}
	return "", false
}

// isTrivialExpr reports whether x is side-effect-free text that may be
// emitted twice: an identifier, a literal, or a parenthesised trivial
// expression. A call, index, selector, or operator is not trivial: its
// text may carry side effects.
func isTrivialExpr(x ast.Expr) bool {
	switch ast.Unparen(x).(type) {
	case *ast.Ident, *ast.BasicLit:
		return true
	}
	return false
}

// lvaluePath is the SLA text for an IncDec or compound-assignment target
// whose index sub-expressions have each been evaluated exactly once.
type lvaluePath struct {
	// Assignable text (a[i], s.f, *p). Empty for a map index.
	text string
	// Value text: same as text, except a map index reads through .get().
	read string
	// Map target: base text and bound key text for the .insert() form.
	mapBase, mapKey string
}

// lvalueOnce renders the SLA text for an IncDec or compound-assignment
// target, binding every non-trivial index (and every non-trivial
// computed base) to a temp in Go evaluation order (base first, then
// index), so each side effect fires exactly once. Pure text
// (identifiers, bound temps) may repeat freely. A map index is not an
// assignable path: it reports mapBase / mapKey and the caller uses the
// .insert() form. A map index nested inside another target (m[k][j],
// m[k].f) is a positioned refusal: map elements are not addressable in
// Go, so no valid program takes a path through one. The one exception
// is *m[k] (item 3): when the map value is a pointer, the pointee is
// addressable, so the pointer value is bound to a temp and dereferenced
// there. `what` names the operation in refusal messages ("IncDec",
// "compound assignment").
func (e *emitter) lvalueOnce(x ast.Expr, what string) (lvaluePath, error) {
	switch ex := ast.Unparen(x).(type) {
	case *ast.Ident:
		return lvaluePath{text: ex.Name, read: ex.Name}, nil
	case *ast.BasicLit:
		return lvaluePath{text: ex.Value, read: ex.Value}, nil
	case *ast.IndexExpr:
		base, err := e.lvalueOnce(ex.X, what)
		if err != nil {
			return lvaluePath{}, err
		}
		if base.mapBase != "" {
			return lvaluePath{}, e.refuse(x.Pos(), "%s through a map element not yet supported", what)
		}
		iv, err := e.expr(ex.Index)
		if err != nil {
			return lvaluePath{}, err
		}
		if !isTrivialExpr(ex.Index) {
			name := e.tmp()
			e.line("let %s = %s;", name, iv)
			iv = name
		}
		if xt := e.info.TypeOf(ex.X); xt != nil {
			if _, isMap := xt.Underlying().(*types.Map); isMap {
				return lvaluePath{
					read:    fmt.Sprintf("%s.get(%s).copied().unwrap_or_default()", base.text, iv),
					mapBase: base.text, mapKey: iv,
				}, nil
			}
		}
		t := fmt.Sprintf("%s[%s]", base.text, iv)
		return lvaluePath{text: t, read: t}, nil
	case *ast.SelectorExpr:
		base, err := e.lvalueOnce(ex.X, what)
		if err != nil {
			return lvaluePath{}, err
		}
		if base.mapBase != "" {
			return lvaluePath{}, e.refuse(x.Pos(), "%s through a map element not yet supported", what)
		}
		t := base.text + "." + fieldName(ex.Sel.Name)
		return lvaluePath{text: t, read: t}, nil
	case *ast.StarExpr:
		base, err := e.lvalueOnce(ex.X, what)
		if err != nil {
			return lvaluePath{}, err
		}
		if base.mapBase != "" {
			// *m[k]: valid Go only when the map value is a
			// pointer — the pointee is addressable even though
			// the map element itself is not. Bind the pointer
			// value to a temp and dereference the temp; the
			// index was already bound once by the IndexExpr
			// case above. Anything else stays a refusal:
			// go/types rejects *m[k] for non-pointer element
			// types before emit anyway.
			elem := e.info.TypeOf(ex.X)
			if elem == nil {
				return lvaluePath{}, e.refuse(x.Pos(), "%s through a map element not yet supported", what)
			}
			if _, isPtr := elem.Underlying().(*types.Pointer); !isPtr {
				return lvaluePath{}, e.refuse(x.Pos(), "%s through a map element not yet supported", what)
			}
			// The temp needs its type annotated: SLA cannot
			// infer the map's value type through
			// .get().copied().unwrap_or_default(), and an
			// unannotated pointer temp fails codegen. If the
			// element type has no SLA rendering, refuse loudly
			// rather than emit unbuildable code.
			st, ok := e.slaType(elem)
			if !ok {
				return lvaluePath{}, e.refuse(x.Pos(), "%s through a map element not yet supported", what)
			}
			name := e.tmp()
			e.line("let %s: %s = %s;", name, st, base.read)
			// Parenthesise the deref: SLA parses `*p.b` as
			// `*(p.b)` (DereferenceNonPointer), so a field
			// access on the dereferenced base needs `(*p).b`
			// (G4, task 170). Proven at runtime via Box
			// (determination s07/s10).
			t := "(*" + name + ")"
			return lvaluePath{text: t, read: t}, nil
		}
		// Same parenthesization as the map branch above: a
		// bare `*p` extended with `.b` (or `[i]`) would parse
		// as `*(p.b)`. `(*p)` is also a valid assignment
		// target (raw probe r1 builds).
		t := "(*" + base.text + ")"
		return lvaluePath{text: t, read: t}, nil
	default:
		// A computed base (call, ...): bind the value once. In every
		// valid IncDec target this is a reference-like value (slice,
		// map, pointer); an array-valued base is not addressable in
		// Go and is rejected by go/types before emit.
		v, err := e.expr(x)
		if err != nil {
			return lvaluePath{}, err
		}
		name := e.tmp()
		e.line("let %s = %s;", name, v)
		return lvaluePath{text: name, read: name}, nil
	}
}

func (e *emitter) incDec(st *ast.IncDecStmt) error {
	op := "+"
	if st.Tok == token.DEC {
		op = "-"
	}
	// Plain variable: the name is pure text; no sub-expression to
	// duplicate.
	if id, ok := ast.Unparen(st.X).(*ast.Ident); ok {
		e.line("%s = %s %s 1;", id.Name, id.Name, op)
		return nil
	}
	// F1: the old code emitted `v = v + 1` with v the full target
	// text, so an index target evaluated its index twice — and a map
	// target assigned to a .get() temporary, losing the increment
	// entirely. Bind each non-trivial index once, then increment.
	p, err := e.lvalueOnce(st.X, "IncDec")
	if err != nil {
		return err
	}
	if p.mapBase != "" {
		e.useMap = true
		e.line("%s.insert(%s, %s %s 1);", p.mapBase, p.mapKey, p.read, op)
		return nil
	}
	e.line("%s = %s %s 1;", p.text, p.read, op)
	return nil
}

func (e *emitter) ifStmt(st *ast.IfStmt) error {
	if st.Init != nil {
		return e.refuse(st.Pos(), "if with init statement not yet supported")
	}
	cond, err := e.expr(st.Cond)
	if err != nil {
		return err
	}
	e.line("if %s {", cond)
	e.ind++
	if err := e.block(st.Body, false); err != nil {
		return err
	}
	e.ind--
	switch els := st.Else.(type) {
	case nil:
		e.line("};")
	case *ast.BlockStmt:
		e.line("} else {")
		e.ind++
		if err := e.block(els, false); err != nil {
			return err
		}
		e.ind--
		e.line("};")
	case *ast.IfStmt:
		e.line("} else")
		if err := e.ifStmt(els); err != nil {
			return err
		}
	default:
		return e.refuse(st.Pos(), "unsupported else shape")
	}
	return nil
}

// countdownCounter reports whether st is a countdown loop whose counter
// must be emitted as i64, and returns the counter name.
//
// A Go `for i := <init>; i >= 0; i--` (post also `i -= 1` / `i = i - 1`)
// lowers to `let i = <init>; while (i >= 0)`, but SLA infers the
// counter's type from <init>: when <init> derives from len() — directly
// (`len(rev) - 1`, `len(s) - len(t)`) or through a len-derived local
// (`n := len(x); i := n - 1`) — the counter infers usize, and `i >= 0`
// trips UnsignedZeroComparison (checker 202c762b): an unsigned value can
// never be negative, so the comparison is always true and the loop wraps
// to usize::MAX at 0 instead of exiting. In Go the counter is a signed
// int that reaches -1 and exits. Emitting the counter with an explicit
// i64 annotation restores the Go type (DM 26701: countdown counters are
// i64; the annotation form is proven check-clean and runtime-correct,
// including the empty-input edge where usize 0-1 wraps to -1).
//
// The annotation is applied only when the counter's Go type is a signed
// integer. An unsigned Go counter is left alone so the checker flags the
// genuine defect in the Go source instead of silently changing it.
//
// Scope: only a three-part for with a `:=` init is handled. A counter
// declared outside the loop (`i := len(x) - 1; for i >= 0 { ... }`) is
// not rewritten here — the checker still flags it if it is usize, and
// that shape is a separate follow-up.
func (e *emitter) countdownCounter(st *ast.ForStmt) (string, bool) {
	// Init: single `name := <rhs>`.
	as, ok := st.Init.(*ast.AssignStmt)
	if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return "", false
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok || id.Name == "_" {
		return "", false
	}
	// The counter's Go type must be a signed integer (Go int -> SLA i64).
	if !e.isSignedIntCounter(id, as.Rhs[0]) {
		return "", false
	}
	// Cond: `name >= 0`.
	be, ok := st.Cond.(*ast.BinaryExpr)
	if !ok || be.Op != token.GEQ {
		return "", false
	}
	xid, ok := be.X.(*ast.Ident)
	if !ok || xid.Name != id.Name {
		return "", false
	}
	lit, ok := be.Y.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT || lit.Value != "0" {
		return "", false
	}
	// Post: `name--`, `name -= 1`, or `name = name - 1`.
	if !isCountdownPost(st.Post, id.Name) {
		return "", false
	}
	return id.Name, true
}

// isSignedIntCounter reports whether the counter's Go type is a signed
// integer. The declared variable's type is authoritative (an untyped
// constant init such as `k := 7` declares int); the RHS type is the
// fallback when the declaration is not resolved.
func (e *emitter) isSignedIntCounter(id *ast.Ident, rhs ast.Expr) bool {
	if obj := e.info.Defs[id]; obj != nil {
		if v, ok := obj.(*types.Var); ok {
			return isSignedInt(v.Type())
		}
	}
	return isSignedInt(e.info.TypeOf(rhs))
}

// isSignedInt reports whether t is a signed Go integer type.
func isSignedInt(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	switch b.Kind() {
	case types.Int, types.Int8, types.Int16, types.Int32, types.Int64:
		return true
	}
	return false
}

// isCountdownPost reports whether post decrements name by one.
func isCountdownPost(post ast.Stmt, name string) bool {
	switch p := post.(type) {
	case *ast.IncDecStmt:
		xid, ok := p.X.(*ast.Ident)
		return ok && p.Tok == token.DEC && xid.Name == name
	case *ast.AssignStmt:
		if len(p.Lhs) != 1 || len(p.Rhs) != 1 {
			return false
		}
		lid, ok := p.Lhs[0].(*ast.Ident)
		if !ok || lid.Name != name {
			return false
		}
		if p.Tok == token.SUB_ASSIGN {
			lit, ok := p.Rhs[0].(*ast.BasicLit)
			return ok && lit.Kind == token.INT && lit.Value == "1"
		}
		if p.Tok == token.ASSIGN {
			be, ok := p.Rhs[0].(*ast.BinaryExpr)
			if !ok || be.Op != token.SUB {
				return false
			}
			xid, ok := be.X.(*ast.Ident)
			if !ok || xid.Name != name {
				return false
			}
			lit, ok := be.Y.(*ast.BasicLit)
			return ok && lit.Kind == token.INT && lit.Value == "1"
		}
	}
	return false
}

func (e *emitter) forStmt(st *ast.ForStmt) error {
	// The init declaration is scoped to the for statement in Go, but it
	// is emitted outside the while block; without a wrapping block, two
	// loops in one function that reuse a name (for i := ...) collide as
	// SLA redeclarations. A bare block scopes the init let's the same
	// way Go scopes them.
	e.openBareBlock()
	err := e.forStmtBody(st)
	e.closeBareBlock()
	return err
}

func (e *emitter) loopBody(body *ast.BlockStmt, beforeContinue string) error {
	e.loopContinue = append(e.loopContinue, beforeContinue)
	defer func() { e.loopContinue = e.loopContinue[:len(e.loopContinue)-1] }()
	return e.block(body, false)
}

// Nested loops have their own continue target. A continue under an if,
// switch, select or plain block still targets the enclosing loop.
func loopHasContinue(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch st := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.FuncLit:
			return false
		case *ast.BranchStmt:
			found = found || (st.Tok == token.CONTINUE && st.Label == nil)
		}
		return !found
	})
	return found
}

func (e *emitter) forStmtBody(st *ast.ForStmt) error {
	if st.Init != nil {
		if name, ok := e.countdownCounter(st); ok {
			// Countdown loop (UZC, Muse 28493): the counter is a
			// signed Go int, so it is emitted as i64. See
			// countdownCounter for why the annotation is needed.
			as := st.Init.(*ast.AssignStmt)
			rhs, err := e.expr(as.Rhs[0])
			if err != nil {
				return err
			}
			e.line("let %s: i64 = %s;", name, rhs)
		} else if err := e.stmt(st.Init); err != nil {
			return err
		}
	}
	cond := "true"
	if st.Cond != nil {
		c, err := e.expr(st.Cond)
		if err != nil {
			return err
		}
		cond = c
	}
	if st.Post != nil && loopHasContinue(st.Body) {
		return e.forWithContinue(st, cond)
	}
	e.line("while %s {", cond)
	e.ind++
	if err := e.loopBody(st.Body, ""); err != nil {
		return err
	}
	if st.Post != nil {
		if err := e.stmt(st.Post); err != nil {
			return err
		}
	}
	e.ind--
	e.line("}")
	return nil
}

// Start each subsequent pass with the post statement, before testing the
// condition. Falling through or continuing reaches this point, but break
// and return do not. Keeping post outside the body also avoids resolving its
// names in a scope nested under the body.
func (e *emitter) forWithContinue(st *ast.ForStmt, cond string) error {
	first := e.tmp()
	e.line("let %s = true;", first)
	e.line("while true {")
	e.ind++
	e.line("if !%s {", first)
	e.ind++
	if err := e.stmt(st.Post); err != nil {
		return err
	}
	e.ind--
	e.line("};")
	e.line("%s = false;", first)
	if st.Cond != nil {
		e.line("if !(%s) { break; };", cond)
	}
	if err := e.loopBody(st.Body, ""); err != nil {
		return err
	}
	e.ind--
	e.line("}")
	return nil
}

// rangeString emits `for k, v := range s` over a string as a rune-iteration
// loop (G3, I4b). Go yields (byte index, rune) pairs: the index is the
// byte offset of the rune start, the value is the decoded rune. The loop
// decodes each rune with str_rune_step (str.sla, I4a) and advances by its
// byte width, so multi-byte runes and invalid bytes (U+FFFD, width 1)
// match Go's range semantics. The string is bound once (evaluated once,
// like Go's range). The decode binding sits at the top of the body so a
// `continue` in the body jumps to the increment with the step already
// bound. Single-var `for i := range s` binds the byte index
// only; `for range s` binds nothing.
func (e *emitter) rangeString(st *ast.RangeStmt) error {
	sv, err := e.strExpr(st.X)
	if err != nil {
		return err
	}
	e.useStr = true
	sv2 := e.tmp()
	ctr := e.tmp()
	rs := e.tmp()
	e.line("let %s = %s;", sv2, sv)
	e.line("let %s: u64 = 0;", ctr)
	e.line("while %s < str_len(%s) {", ctr, sv2)
	e.ind++
	e.line("let %s = str_rune_step(%s, %s);", rs, sv2, ctr)
	bindOne := func(tok ast.Expr, isValue bool) error {
		id, ok := tok.(*ast.Ident)
		if !ok {
			return e.refuse(st.Pos(), "range variable must be a plain name")
		}
		if id.Name == "_" {
			return nil
		}
		var src string
		if isValue {
			src = rs + ".r"
		} else {
			src = fmt.Sprintf("%s as i64", ctr)
		}
		if st.Tok == token.DEFINE {
			e.line("let %s = %s;", id.Name, src)
		} else {
			e.line("%s = %s;", id.Name, src)
		}
		return nil
	}
	if st.Key != nil {
		if err := bindOne(st.Key, false); err != nil {
			return err
		}
	}
	if st.Value != nil {
		if err := bindOne(st.Value, true); err != nil {
			return err
		}
	}
	incr := fmt.Sprintf("%s = %s + %s.w;", ctr, ctr, rs)
	if err := e.loopBody(st.Body, incr); err != nil {
		return err
	}
	e.line("%s", incr)
	e.ind--
	e.line("}")
	return nil
}

func (e *emitter) switchStmt(st *ast.SwitchStmt) error {
	if st.Init != nil {
		return e.refuse(st.Pos(), "switch with init statement not yet supported")
	}
	if st.Tag == nil {
		return e.refuse(st.Pos(), "tagless switch not yet supported")
	}
	if e.switchNeedsStr(st) {
		return e.switchString(st)
	}
	tag, err := e.expr(st.Tag)
	if err != nil {
		return err
	}
	// bind non-trivial tags once
	if _, ok := st.Tag.(*ast.Ident); !ok {
		if _, ok := st.Tag.(*ast.BasicLit); !ok {
			tv := e.tmp()
			e.line("let %s = %s;", tv, tag)
			tag = tv
		}
	}
	e.line("switch %s {", tag)
	e.ind++
	hasDefault := false
	for _, cs := range st.Body.List {
		cc := cs.(*ast.CaseClause)
		if cc.List == nil {
			hasDefault = true
			e.line("default => {")
			e.ind++
			if err := e.caseBody(cc.Body); err != nil {
				return err
			}
			e.ind--
			e.line("},")
			continue
		}
		for _, cv := range cc.List {
			v, err := e.expr(cv)
			if err != nil {
				return err
			}
			e.line("%s => {", v)
			e.ind++
			if err := e.caseBody(cc.Body); err != nil {
				return err
			}
			e.ind--
			e.line("},")
		}
	}
	if !hasDefault {
		e.line("default => {},")
	}
	e.ind--
	e.line("};")
	return nil
}

// switchNeedsStr reports whether a string switch needs the Str chain
// (I5): the tag yields Str, or any case pattern yields Str. A native
// tag with native patterns keeps the existing SLA switch (p_switch).
func (e *emitter) switchNeedsStr(st *ast.SwitchStmt) bool {
	if e.isString(e.info.TypeOf(st.Tag)) && e.yieldsStr(st.Tag) {
		return true
	}
	for _, cs := range st.Body.List {
		cc := cs.(*ast.CaseClause)
		for _, cv := range cc.List {
			if e.isString(e.info.TypeOf(cv)) && e.yieldsStr(cv) {
				return true
			}
		}
	}
	return false
}

// switchString emits `switch s` over a string as an if/else chain with
// str_equal (G6, I5). SLA switch cannot compare Str structs by value --
// probed first-hand (i5_switch_probe.sla): a Str scrutinee with Str
// struct-literal patterns compiles and runs but NEVER matches (both
// pick("b") and pick("z") fell to default), so the tag and every case
// pattern go through strExpr to Str and compare with str_equal. Multiple
// patterns in one case join with ||. A `break` that would target the
// switch cannot survive the lowering (it would break an enclosing loop
// or fail to compile), so it refuses loudly; direct breaks are already
// truncated by caseBody, nested ones are caught by hasSwitchBreak.
func (e *emitter) switchString(st *ast.SwitchStmt) error {
	type switchCase struct {
		pats []ast.Expr
		body []ast.Stmt
	}
	var cases []switchCase
	var defBody []ast.Stmt
	hasDefault := false
	for _, cs := range st.Body.List {
		cc := cs.(*ast.CaseClause)
		if cc.List == nil {
			hasDefault = true
			defBody = cc.Body
			continue
		}
		if hasSelectionBreak(cc.Body) {
			return e.refuse(st.Pos(), "switch on string with break not yet supported (I5)")
		}
		for _, p := range cc.List {
			if !e.isString(e.info.TypeOf(p)) {
				return e.refuse(st.Pos(), "switch on string with non-string case not yet supported (I5)")
			}
		}
		cases = append(cases, switchCase{pats: cc.List, body: cc.Body})
	}
	if hasDefault && hasSelectionBreak(defBody) {
		return e.refuse(st.Pos(), "switch on string with break not yet supported (I5)")
	}
	if len(cases) == 0 {
		// Only a default: the tag is still evaluated once (Go
		// semantics), then the default body always runs.
		tagv, err := e.strExpr(st.Tag)
		if err != nil {
			return err
		}
		e.useStr = true
		e.line("%s;", tagv)
		return e.caseBody(defBody)
	}
	tagv, err := e.strExpr(st.Tag)
	if err != nil {
		return err
	}
	e.useStr = true
	tv := e.tmp()
	e.line("let %s = %s;", tv, tagv)
	for i, c := range cases {
		var conds []string
		for _, p := range c.pats {
			pv, err := e.strExpr(p)
			if err != nil {
				return err
			}
			conds = append(conds, fmt.Sprintf("str_equal(%s, %s)", tv, pv))
		}
		cond := strings.Join(conds, " || ")
		if i == 0 {
			e.line("if %s {", cond)
		} else {
			e.line("} else if %s {", cond)
		}
		e.ind++
		if err := e.caseBody(c.body); err != nil {
			return err
		}
		e.ind--
	}
	if hasDefault {
		e.line("} else {")
		e.ind++
		if err := e.caseBody(defBody); err != nil {
			return err
		}
		e.ind--
	}
	e.line("};")
	return nil
}

// hasSelectionBreak reports whether an unlabelled break targets the
// enclosing switch or select, not a construct nested inside its arm.
// Such a break cannot be emitted unchanged in conditional dispatch.
func hasSelectionBreak(body []ast.Stmt) bool {
	for _, s := range body {
		if stmtHasSelectionBreak(s) {
			return true
		}
	}
	return false
}

func stmtHasSelectionBreak(s ast.Stmt) bool {
	switch n := s.(type) {
	case *ast.BranchStmt:
		return n.Tok == token.BREAK && n.Label == nil
	case *ast.BlockStmt:
		for _, x := range n.List {
			if stmtHasSelectionBreak(x) {
				return true
			}
		}
	case *ast.IfStmt:
		for _, x := range n.Body.List {
			if stmtHasSelectionBreak(x) {
				return true
			}
		}
		if n.Else != nil {
			switch els := n.Else.(type) {
			case *ast.BlockStmt:
				for _, x := range els.List {
					if stmtHasSelectionBreak(x) {
						return true
					}
				}
			case *ast.IfStmt:
				if stmtHasSelectionBreak(els) {
					return true
				}
			}
		}
	case *ast.ForStmt, *ast.RangeStmt:
		return false // breaks inside target the loop, not the switch
	case *ast.SwitchStmt, *ast.SelectStmt:
		return false // breaks inside target the inner switch/select
	case *ast.LabeledStmt:
		return stmtHasSelectionBreak(n.Stmt)
	}
	return false
}

// caseBody emits a case's statements; a break truncates the rest (Go semantics:
// break exits the switch, and statements after it in the case are unreachable).
func (e *emitter) caseBody(body []ast.Stmt) error {
	for _, s := range body {
		if bs, ok := s.(*ast.BranchStmt); ok && bs.Tok == token.BREAK && bs.Label == nil {
			return nil
		}
		if err := e.stmt(s); err != nil {
			return err
		}
	}
	return nil
}
