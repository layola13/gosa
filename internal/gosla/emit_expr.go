package gosla

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

func (e *emitter) expr(x ast.Expr) (string, error) {
	switch ex := x.(type) {
	case *ast.BasicLit:
		switch ex.Kind {
		case token.INT:
			return ex.Value, nil
		case token.STRING:
			// Low-wall 50710: SLA string literals do not share
			// Go's \xNN/\uNNNN/octal escapes ("\x00" measured
			// len 3, "\xff" InvalidUtf8); emitting them verbatim
			// silently mistranslates. Refuse loudly instead.
			if !slaStringLiteralOK(ex.Value) {
				return "", e.refuse(x.Pos(), "string literal escape not supported in SLA literal (\\x, \\u, \\U and octal escapes mistranslate; build the bytes with string([]byte{...}))")
			}
			return ex.Value, nil
		case token.CHAR:
			// Rune literal: fold to its code point (Go rune literal).
			// ' ' -> 32, 'a' -> 97, '\n' -> 10.
			s, err := strconv.Unquote(ex.Value)
			if err != nil {
				return "", e.refuse(x.Pos(), "rune literal does not unquote")
			}
			r := []rune(s)
			if len(r) != 1 {
				return "", e.refuse(x.Pos(), "rune literal must hold one rune")
			}
			return fmt.Sprintf("%d", r[0]), nil
		default:
			return "", e.refuse(x.Pos(), "unsupported literal %s", ex.Kind)
		}
	case *ast.Ident:
		if obj := e.info.Uses[ex]; obj != nil {
			if _, isConst := obj.(*types.Const); isConst {
				if lit, ok := constLiteral(obj); ok {
					return lit, nil
				}
				return "", e.refuse(x.Pos(), "unsupported constant %q (only int/bool/string constants fold)", ex.Name)
			}
		}
		// IO unlock: a lowered error value is an i32 code; only the
		// == nil / != nil comparison (handled in BinaryExpr before the
		// operands render) may read it.
		if e.isErrIdent(ex) {
			return "", e.refuse(x.Pos(), "error value %q cannot be used here; only == nil / != nil comparisons are supported (the error lowers to an i32 code)", ex.Name)
		}
		switch ex.Name {
		case "true", "false", "nil":
			return ex.Name, nil
		}
		return ex.Name, nil
	case *ast.ParenExpr:
		return e.expr(ex.X)
	case *ast.StarExpr:
		// G3 (task 170, Muse DM 48554): deref read in expression
		// position. SLA-side facts (raw probes s-g3*, pinned sa
		// dd853f20): scalar deref is clean (s11/c2 i64, s-g3a
		// bool); deref of a map get works (s-g3g); nested *(*pp)
		// and *Str decl-only forms build (s-g3h/s-g3i). Aggregate
		// deref is unsound: struct deref returns the value but
		// double-frees at drop (s-g3b/s-g3c vs plain-copy control
		// s-g3c1), Vec deref panics (s-g3d, code 32), array deref
		// segfaults (s-g3j, rc=139), map deref hits
		// BorrowUseAfterInvalidation (s-g3k2). Aggregates stay a
		// loud refusal; field access through a pointer is NOT
		// refused here - the SelectorExpr case below intercepts
		// StarExpr bases and renders (*p).b (r45/r49, s-g3m2).
		et := e.info.TypeOf(x)
		if et == nil {
			return "", e.refuse(x.Pos(), "deref of unknown type")
		}
		switch et.Underlying().(type) {
		case *types.Struct, *types.Array, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
			return "", e.refuse(x.Pos(), "deref of %s value not yet supported", et)
		}
		v, err := e.expr(ex.X)
		if err != nil {
			return "", err
		}
		// Parenthesised: (*p) is the established deref form (G4)
		// and keeps (*p).b correct when this is a SelectorExpr
		// base.
		return fmt.Sprintf("(*%s)", v), nil
	case *ast.UnaryExpr:
		// G1 (task 170, Muse DM 48204): &x lowers to SLA native
		// address-of; see addrOf. It is intercepted before the
		// operand is rendered: a StarExpr operand would refuse in
		// e.expr (G3), and the place needs placeText, not e.expr.
		if ex.Op == token.AND {
			return e.addrOf(ex)
		}
		v, err := e.expr(ex.X)
		if err != nil {
			return "", err
		}
		switch ex.Op {
		case token.SUB, token.NOT:
			return fmt.Sprintf("(%s%s)", ex.Op, v), nil
		default:
			return "", e.refuse(x.Pos(), "unsupported unary operator %s", ex.Op)
		}
	case *ast.BinaryExpr:
		// string concatenation: emit a str_concat call on the Str
		// surface (str.sla, landed sa_plugin_sla 433288cc). Both
		// operands are converted at the call site; the result is Str.
		// Scan-opt 49743: left-nested chains of 3+ operands flatten
		// into one __gosla_str_concatN bulk-extend build (nested
		// str_concat measured ~172us/op vs ~40us/op flattened at
		// 5000 reps); arity capped at 16, longer chains nest.
		if ex.Op == token.ADD && (e.isString(e.info.TypeOf(ex.X)) || e.isString(e.info.TypeOf(ex.Y))) {
			ops := []ast.Expr{}
			cur := ast.Expr(ex)
			for len(ops) < 15 {
				be, ok := cur.(*ast.BinaryExpr)
				if !ok || be.Op != token.ADD || !e.isString(e.info.TypeOf(be)) {
					break
				}
				ops = append([]ast.Expr{be.Y}, ops...)
				cur = be.X
			}
			ops = append([]ast.Expr{cur}, ops...)
			if len(ops) >= 3 {
				parts := make([]string, len(ops))
				for i, op := range ops {
					p, err := e.strExpr(op)
					if err != nil {
						return "", err
					}
					parts[i] = p
				}
				if e.needConcat == nil {
					e.needConcat = map[int]bool{}
				}
				e.needConcat[len(ops)] = true
				return fmt.Sprintf("__gosla_str_concat%d(%s)", len(ops), strings.Join(parts, ", ")), nil
			}
			l, err := e.strExpr(ex.X)
			if err != nil {
				return "", err
			}
			r, err := e.strExpr(ex.Y)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("str_concat(%s, %s)", l, r), nil
		}
		// string equality: str_equal on the Str surface (str.sla p6
		// additions, landed sa_plugin_sla f0cb3859). Named str_equal,
		// not str_eq, to avoid the lowering's builtin str_eq call form.
		if (ex.Op == token.EQL || ex.Op == token.NEQ) && (e.isString(e.info.TypeOf(ex.X)) || e.isString(e.info.TypeOf(ex.Y))) {
			l, err := e.strExpr(ex.X)
			if err != nil {
				return "", err
			}
			r, err := e.strExpr(ex.Y)
			if err != nil {
				return "", err
			}
			if ex.Op == token.EQL {
				return fmt.Sprintf("str_equal(%s, %s)", l, r), nil
			}
			return fmt.Sprintf("(!str_equal(%s, %s))", l, r), nil
		}
		// string ordering: str_compare on the Str surface (str.sla
		// I6b addition, landed sa_plugin_sla d36795bf). SLA `<` on
		// Str structs fails at check (TypeMismatch, I6a canary), so
		// Str-yielding operands compare via str_compare; native
		// String locals keep the native operator (p_order passes).
		if (ex.Op == token.LSS || ex.Op == token.LEQ || ex.Op == token.GTR || ex.Op == token.GEQ) && (e.isString(e.info.TypeOf(ex.X)) || e.isString(e.info.TypeOf(ex.Y))) && (e.yieldsStr(ex.X) || e.yieldsStr(ex.Y)) {
			l, err := e.strExpr(ex.X)
			if err != nil {
				return "", err
			}
			r, err := e.strExpr(ex.Y)
			if err != nil {
				return "", err
			}
			switch ex.Op {
			case token.LSS:
				return fmt.Sprintf("(str_compare(%s, %s) < 0)", l, r), nil
			case token.LEQ:
				return fmt.Sprintf("(str_compare(%s, %s) <= 0)", l, r), nil
			case token.GTR:
				return fmt.Sprintf("(str_compare(%s, %s) > 0)", l, r), nil
			case token.GEQ:
				return fmt.Sprintf("(str_compare(%s, %s) >= 0)", l, r), nil
			}
		}
		// IO unlock: err == nil / err != nil lowers to a comparison
		// of the i32 error code against 0. Intercept before the
		// operands render, so the error ident never reaches the
		// Ident case (which refuses every other use).
		if ex.Op == token.EQL || ex.Op == token.NEQ {
			op := "=="
			if ex.Op == token.NEQ {
				op = "!="
			}
			if id := asErrIdent(e, ex.X); id != "" && isNilIdent(ex.Y) {
				return fmt.Sprintf("(%s %s 0)", id, op), nil
			}
			if id := asErrIdent(e, ex.Y); id != "" && isNilIdent(ex.X) {
				return fmt.Sprintf("(%s %s 0)", id, op), nil
			}
		}
		l, err := e.expr(ex.X)
		if err != nil {
			return "", err
		}
		r, err := e.expr(ex.Y)
		if err != nil {
			return "", err
		}
		switch ex.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO, token.REM,
			token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ,
			token.LAND, token.LOR:
			return fmt.Sprintf("(%s %s %s)", l, ex.Op, r), nil
		default:
			return "", e.refuse(x.Pos(), "unsupported binary operator %s", ex.Op)
		}
	case *ast.IndexExpr:
		return e.indexExpr(ex)
	case *ast.SliceExpr:
		return e.sliceExpr(ex)
	case *ast.SelectorExpr:
		// IO unlock: os.Args lowers to the argv helper call.
		if e.isOsArgs(x) {
			e.needArgs = true
			e.needHexVal = true
			return "__gosla_os_args()", nil
		}
		if e.isPkgSel(x, "os", "Stdin") {
			return "", e.refuse(x.Pos(), "os.Stdin is only supported as the argument of io.ReadAll")
		}
		if e.isPkgSel(x, "os", "Stderr") || e.isPkgSel(x, "os", "Stdout") {
			return "", e.refuse(x.Pos(), "os.Stderr/os.Stdout are only supported as fmt.Fprint/Fprintln/Fprintf writers or WriteString receivers")
		}
		// G3: a StarExpr base is field access through a pointer,
		// not a whole-value deref: (*p).b is proven (r45/r49,
		// s-g3m2), so it renders directly and bypasses the
		// aggregate gate in the StarExpr case above.
		if star, ok := ast.Unparen(ex.X).(*ast.StarExpr); ok {
			bv, err := e.expr(star.X)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("(*%s).%s", bv, fieldName(ex.Sel.Name)), nil
		}
		xv, err := e.expr(ex.X)
		if err != nil {
			return "", err
		}
		return xv + "." + fieldName(ex.Sel.Name), nil
	case *ast.CompositeLit:
		return e.compositeLit(ex, false)
	case *ast.CallExpr:
		return e.call(ex)
	default:
		return "", e.refuse(x.Pos(), "unsupported expression %T", x)
	}
}

// addrOf lowers Go &place to SLA native address-of (G1, task 170,
// Muse DM 48204: SLA native, NOT Box — Muse DM 48011).
//
// SLA-side facts (raw probes r1-r50, pinned sa dd853f20):
//   - A bare borrow coerces to *T only as a plain-function call
//     argument (r8/r24). Let, assignment, return, map insert and
//     struct-literal fields all reject it (r1/r5/r6/r9/r10/r11/r18/
//     r19/r20), so &x cannot be emitted bare outside call args.
//   - The address-of round-trip materialises a genuine *T: bind the
//     address to a temp, then cast the temp. PTR_ADDR(&place) returns
//     the address as u64; `u64 as *T` is a faithful bitcast (r47/r48).
//     The cast must NOT be applied inline to the macro call —
//     `PTR_ADDR(&x) as *T` fails at codegen (r30-r35, r40) — so the
//     address is bound to a temp first and the cast applies to the
//     temp identifier (r27).
//   - The round-trip is correct only for scalars. SLA aggregates are
//     stored by reference with a home slot: PTR_ADDR(&t) returns the
//     struct STORAGE address, but a *T must hold the HOME address
//     (r41-r49: the round-trip pointer segfaults on field access,
//     while a genuine *T from a call argument works). Aggregate
//     addresses are therefore refused here; call() renders the bare
//     borrow for aggregate call arguments, the one position where the
//     bare form is accepted.
func (e *emitter) addrOf(ex *ast.UnaryExpr) (string, error) {
	operand := ast.Unparen(ex.X)
	// &*p is p (Go identity): the address of the pointee is the
	// pointer itself. Render the pointer expression directly.
	if star, ok := operand.(*ast.StarExpr); ok {
		return e.expr(star.X)
	}
	// Only places can be addressed. &T{...} has no stable storage:
	// the temporary dies and the pointer dangles (raw probe r21
	// segfaults at runtime). Refuse loudly.
	switch operand.(type) {
	case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr:
	case *ast.CompositeLit:
		return "", e.refuse(ex.Pos(), "address of a composite literal value not yet supported")
	default:
		return "", e.refuse(ex.Pos(), "address of %T not yet supported", operand)
	}
	t := e.info.TypeOf(ex)
	if t == nil {
		return "", e.refuse(ex.Pos(), "address of unknown type")
	}
	ptr, ok := t.Underlying().(*types.Pointer)
	if !ok {
		return "", e.refuse(ex.Pos(), "address of non-pointer type %s", t)
	}
	// &p where p is itself a pointer would be **T: out of scope.
	if _, isPtr := ptr.Elem().Underlying().(*types.Pointer); isPtr {
		return "", e.refuse(ex.Pos(), "address of a pointer value (**T) not yet supported")
	}
	if e.isString(ptr.Elem()) {
		return "", e.refuse(ex.Pos(), "address of a string value not yet supported")
	}
	// Aggregate operand: the round-trip gives the wrong address (see
	// above). Only a call argument to a *T parameter accepts the bare
	// borrow; call() intercepts that position. Every other position
	// is a positioned refusal here.
	switch ptr.Elem().Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
		return "", e.refuse(ex.Pos(), "address of %s value only supported as a call argument to a *T parameter", ptr.Elem())
	}
	// Scalar operand: address-of round-trip. The temp is emitted
	// here, before the enclosing statement, which is order-safe only
	// for a side-effect-free place: a place with calls or
	// non-constant indices would evaluate in the wrong order (F1/F2
	// evaluation-order rule), so it is a loud refusal instead.
	// The temp MUST be annotated `: u64`: an unannotated
	// `let __t = PTR_ADDR(&x)` does not infer u64, and the following
	// `as *T` cast then fails at codegen (raw probes r51-r54 vs r27).
	if !e.purePlace(operand) {
		return "", e.refuse(ex.Pos(), "address of a place with side effects not yet supported")
	}
	place, err := e.placeText(operand)
	if err != nil {
		return "", err
	}
	ptrTy, ok := e.slaType(t)
	if !ok {
		return "", e.refuse(ex.Pos(), "address of %s: pointer type not yet supported", t)
	}
	e.usePtr = true
	tmp := e.tmp()
	e.line("let %s: u64 = PTR_ADDR(&%s);", tmp, place)
	return fmt.Sprintf("(%s as %s)", tmp, ptrTy), nil
}

// aggregateAddrPlace reports whether x is the operand of an & whose
// value is an aggregate (struct/array/slice/map/chan), and if so
// returns its place text for the bare-borrow call-argument form.
// Anything else returns ("", false) and the caller falls through to
// e.expr. A StarExpr operand (&*p) is not an aggregate address: it
// simplifies to the pointer itself in addrOf.
func (e *emitter) aggregateAddrPlace(x ast.Expr) (string, bool) {
	operand := ast.Unparen(x)
	if _, isStar := operand.(*ast.StarExpr); isStar {
		return "", false
	}
	t := e.info.TypeOf(operand)
	if t == nil {
		return "", false
	}
	switch t.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
	default:
		return "", false
	}
	place, err := e.placeText(operand)
	if err != nil {
		return "", false
	}
	return place, true
}

// placeText renders a Go place (addressable expression) as SLA text.
// Unlike e.expr it does not refuse StarExpr: &(*p).B needs the
// pointee text, and a field/index chain through a pointer needs the
// (*p).b form (G4 parenthesization). A bare field read p.b on a *T is
// valid SLA (raw probe r50), so no parenthesization is added for
// SelectorExpr bases other than StarExpr.
func (e *emitter) placeText(x ast.Expr) (string, error) {
	switch ex := x.(type) {
	case *ast.Ident:
		return ex.Name, nil
	case *ast.ParenExpr:
		return e.placeText(ex.X)
	case *ast.SelectorExpr:
		xv, err := e.placeText(ex.X)
		if err != nil {
			return "", err
		}
		return xv + "." + fieldName(ex.Sel.Name), nil
	case *ast.IndexExpr:
		xv, err := e.placeText(ex.X)
		if err != nil {
			return "", err
		}
		iv, err := e.expr(ex.Index)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s[%s]", xv, iv), nil
	case *ast.StarExpr:
		xv, err := e.placeText(ex.X)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("(*%s)", xv), nil
	default:
		return "", e.refuse(x.Pos(), "not an addressable place: %T", x)
	}
}

// purePlace reports whether a place evaluates without side effects, so
// emitting its address computation early (the addrOf temp) cannot
// reorder observable effects. Identifiers, field selections and
// constant/identifier indices are pure; calls and computed indices are
// not.
func (e *emitter) purePlace(x ast.Expr) bool {
	switch ex := x.(type) {
	case *ast.Ident:
		return true
	case *ast.ParenExpr:
		return e.purePlace(ex.X)
	case *ast.SelectorExpr:
		return e.purePlace(ex.X)
	case *ast.IndexExpr:
		return e.purePlace(ex.X) && e.pureExpr(ex.Index)
	case *ast.StarExpr:
		return e.purePlace(ex.X)
	default:
		return false
	}
}

// pureExpr reports whether an index expression is side-effect-free:
// literals, identifiers, and field/index chains thereof.
func (e *emitter) pureExpr(x ast.Expr) bool {
	switch ex := x.(type) {
	case *ast.BasicLit, *ast.Ident:
		return true
	case *ast.ParenExpr:
		return e.pureExpr(ex.X)
	case *ast.SelectorExpr:
		return e.purePlace(ex.X)
	case *ast.IndexExpr:
		return e.purePlace(ex.X) && e.pureExpr(ex.Index)
	default:
		return false
	}
}

func (e *emitter) indexExpr(ex *ast.IndexExpr) (string, error) {
	xt := e.info.TypeOf(ex.X)
	if xt != nil && e.isString(xt) {
		// string indexing: str_byte_at returns the Unicode code point
		// (== the byte for ASCII). Index is i64, the surface takes u64.
		s, err := e.strExpr(ex.X)
		if err != nil {
			return "", err
		}
		iv, err := e.expr(ex.Index)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("str_byte_at(%s, %s as u64)", s, iv), nil
	}
	xv, err := e.expr(ex.X)
	if err != nil {
		return "", err
	}
	iv, err := e.expr(ex.Index)
	if err != nil {
		return "", err
	}
	if xt != nil {
		if _, isMap := xt.Underlying().(*types.Map); isMap {
			e.useMap = true
			// Go map read of a missing key yields the zero value.
			return fmt.Sprintf("%s.get(%s).copied().unwrap_or_default()", xv, iv), nil
		}
	}
	return fmt.Sprintf("%s[%s]", xv, iv), nil
}

// simpleStrBase reports whether x is a side-effect-free string base
// (identifier, literal, parenthesised, field, or index over such bases)
// whose strExpr text may be emitted twice — e.g. once as the slice
// operand and once inside str_len for an implicit high bound. Anything
// else (calls, concat, nested slices, ...) must not be evaluated twice,
// so a no-bound slice over it stays a positioned refusal.
func simpleStrBase(x ast.Expr) bool {
	switch ex := x.(type) {
	case *ast.Ident, *ast.BasicLit:
		return true
	case *ast.ParenExpr:
		return simpleStrBase(ex.X)
	case *ast.SelectorExpr:
		return simpleStrBase(ex.X)
	case *ast.IndexExpr:
		return simpleStrBase(ex.X) && simpleStrBase(ex.Index)
	}
	return false
}

func (e *emitter) sliceExpr(ex *ast.SliceExpr) (string, error) {
	xt := e.info.TypeOf(ex.X)
	if xt == nil || !e.isString(xt) {
		return "", e.refuse(ex.Pos(), "slice expression on %s not yet supported (only string slicing)", xt)
	}
	if ex.Max != nil {
		return "", e.refuse(ex.Pos(), "3-index string slice not yet supported")
	}
	if ex.High == nil {
		// An implicit high bound re-emits the base inside str_len, so
		// the base text is evaluated twice: only side-effect-free
		// bases may take the implicit bound. Anything else stays a
		// positioned refusal rather than a double evaluation.
		if !simpleStrBase(ex.X) {
			return "", e.refuse(ex.Pos(), "string slice without explicit high bound on non-trivial base not yet supported")
		}
	}
	s, err := e.strExpr(ex.X)
	if err != nil {
		return "", err
	}
	lv := "0 as u64"
	if ex.Low != nil {
		l, err := e.expr(ex.Low)
		if err != nil {
			return "", err
		}
		lv = fmt.Sprintf("%s as u64", l)
	}
	// Implicit high bound is str_len of the base (str_slice takes
	// byte offsets; str_len returns u64 already, no cast needed).
	// str_len is a passthrough (s.len); the base text is emitted a
	// second time here, which simpleStrBase above guarantees is pure.
	hv := ""
	if ex.High != nil {
		h, err := e.expr(ex.High)
		if err != nil {
			return "", err
		}
		hv = fmt.Sprintf("%s as u64", h)
	} else {
		hs, err := e.strExpr(ex.X)
		if err != nil {
			return "", err
		}
		hv = fmt.Sprintf("str_len(%s)", hs)
	}
	return fmt.Sprintf("str_slice(%s, %s, %s)", s, lv, hv), nil
}

func (e *emitter) compositeLit(ex *ast.CompositeLit, canBind bool) (string, error) {
	t := e.info.TypeOf(ex)
	if t == nil {
		return "", e.refuse(ex.Pos(), "composite literal of unknown type")
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		named, ok := t.(*types.Named)
		if !ok {
			return "", e.refuse(ex.Pos(), "anonymous struct literals not yet supported")
		}
		fields := make([]string, u.NumFields())
		vals := make([]string, u.NumFields())
		// Fields given an explicit value in the literal never
		// need their zero value: their slot is overwritten by
		// the elts loop below (keyed: by field name; unkeyed:
		// in order, elt i -> field i). Only missing fields are
		// pre-filled — so a keyed literal that supplies its
		// chan/*T field (e.g. Holder{C: ch}) is unaffected,
		// while S{} still refuses on the missing field (G8).
		given := make([]bool, u.NumFields())
		for i, elt := range ex.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				id, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				for j := 0; j < u.NumFields(); j++ {
					if u.Field(j).Name() == id.Name {
						given[j] = true
						break
					}
				}
			} else {
				given[i] = true
			}
		}
		for i := 0; i < u.NumFields(); i++ {
			fields[i] = fieldName(u.Field(i).Name())
			if given[i] {
				continue
			}
			// G8 (task 170): zeroValue returns ("", false) for
			// types with no SLA zero rendering (e.g. chan). The
			// old code discarded ok and emitted an empty field
			// value (`S { p:  }`), a syntax error at build
			// time. Refuse loudly instead. G6 landed the pointer
			// zero value, so a missing *T field now pre-fills
			// `p: ptr::null::<T>()` via zeroValue above.
			zv, ok := e.zeroValue(u.Field(i).Type())
			if !ok {
				return "", e.refuse(ex.Pos(), "struct literal field %s of unrenderable type %s", u.Field(i).Name(), u.Field(i).Type())
			}
			vals[i] = zv
		}
		// Field indices in source order: a decrease means the
		// emitted literal (field order) would evaluate values in a
		// different order than Go (source order). (F2: T{B:
		// marker(2), A: marker(1)} emitted `T { a: marker(1), b:
		// marker(2) }`, so marker(1) ran first.)
		fieldIdx := make([]int, len(ex.Elts))
		reordered, nonconstant := false, false
		for i, elt := range ex.Elts {
			var val ast.Expr
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				val = kv.Value
				key := kv.Key.(*ast.Ident).Name
				for j := 0; j < u.NumFields(); j++ {
					if u.Field(j).Name() == key {
						fieldIdx[i] = j
						break
					}
				}
			} else {
				val = elt
				fieldIdx[i] = i
			}
			if e.info.Types[val].Value == nil {
				nonconstant = true
			}
			if i > 0 && fieldIdx[i] < fieldIdx[i-1] {
				reordered = true
			}
		}
		bind := reordered && nonconstant
		if bind {
			if !canBind {
				return "", e.refuse(ex.Pos(), "bind a reordered struct literal with nonconstant values before using it in an expression")
			}
			// Do not introduce intermediate moves of aggregate owners
			// or guess how to represent other types in synthetic
			// bindings (same boundary as the reordered array bind).
			for _, elt := range ex.Elts {
				var val ast.Expr
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					val = kv.Value
				} else {
					val = elt
				}
				if e.info.Types[val].Value == nil {
					tv := e.info.TypeOf(val)
					if tv == nil {
						return "", e.refuse(ex.Pos(), "reordered struct literal field of unknown type")
					}
					b, ok := tv.Underlying().(*types.Basic)
					if !ok || (b.Kind() != types.Int && b.Kind() != types.Bool) {
						return "", e.refuse(ex.Pos(), "reordered struct literals with nonconstant values currently require int or bool fields")
					}
				}
			}
		}
		for i, elt := range ex.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				key := kv.Key.(*ast.Ident).Name
				for j := 0; j < u.NumFields(); j++ {
					if u.Field(j).Name() == key {
						var v string
						var err error
						if e.isString(u.Field(j).Type()) {
							// String fields are declared Str.
							v, err = e.strExpr(kv.Value)
						} else {
							v, err = e.expr(kv.Value)
						}
						if err != nil {
							return "", err
						}
						if bind && e.info.Types[kv.Value].Value == nil {
							// Evaluate in source order; assemble
							// in field order from the bound temps.
							name := e.tmp()
							e.line("let %s = %s;", name, v)
							v = name
						}
						vals[j] = v
					}
				}
			} else {
				var v string
				var err error
				if e.isString(u.Field(i).Type()) {
					// String fields are declared Str.
					v, err = e.strExpr(elt)
				} else {
					v, err = e.expr(elt)
				}
				if err != nil {
					return "", err
				}
				if bind && e.info.Types[elt].Value == nil {
					name := e.tmp()
					e.line("let %s = %s;", name, v)
					v = name
				}
				vals[i] = v
			}
		}
		var parts []string
		for i := range fields {
			parts = append(parts, fields[i]+": "+vals[i])
		}
		return fmt.Sprintf("%s { %s }", named.Obj().Name(), strings.Join(parts, ", ")), nil
	case *types.Array:
		return e.arrayLiteral(ex, u, false)
	case *types.Slice:
		// IO unlock: a slice literal in expression position (e.g.
		// bytes.Contains([]byte{0, 65}, ...)) binds to a temp via
		// the same Vec::new()+push lowering bindValue uses, then the
		// temp is the value. Only side-effect-free elements may take
		// this path: the binding lines run before the enclosing
		// statement, so an element with side effects would evaluate
		// out of Go order. Anything else stays a positioned refusal
		// (bind the literal first).
		for _, elt := range ex.Elts {
			if !e.pureExpr(elt) {
				return "", e.refuse(ex.Pos(), "bind this slice literal before using it in an expression (its elements are not side-effect-free)")
			}
		}
		tmp := e.tmp()
		if err := e.emitSliceLit(tmp, ex, true); err != nil {
			return "", err
		}
		return tmp, nil
	default:
		return "", e.refuse(ex.Pos(), "composite literal of %T not yet supported", t.Underlying())
	}
}

func (e *emitter) call(c *ast.CallExpr) (string, error) {
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
		// IO unlock: package-qualified selectors. A local variable
		// shadowing a package name resolves to *types.Var, not
		// *types.PkgName, so the dispatch below never fires for it.
		if pkg, ok := sel.X.(*ast.Ident); ok {
			if _, isPkg := e.info.Uses[pkg].(*types.PkgName); isPkg {
				if v, handled, err := e.callIOSelector(c, pkg.Name, sel.Sel.Name); handled {
					return v, err
				}
				// (T, error) calls in non-assignment position: only
				// the `v, err := ...` lowering supports them.
				if kind, ok := e.classifyIOCall(c); ok {
					switch kind {
					case ioReadFile, ioReadAllStdin, ioAtoi, ioReadDir, ioStat:
						return "", e.refuse(c.Pos(), "%s.%s is only supported in assignment position (v, err := ...)", pkg.Name, sel.Sel.Name)
					case ioWalk:
						return "", e.refuse(c.Pos(), "filepath.%s is not yet supported (Walk callbacks cannot be lowered: the SLA language does not pass closures as function arguments; recurse with os.ReadDir instead)", sel.Sel.Name)
					case ioReadAll:
						return "", e.refuse(c.Pos(), "io.ReadAll is only supported for os.Stdin in this segment")
					}
				}
			}
		}
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" && sel.Sel.Name == "Println" {
			if len(c.Args) != 1 {
				return "", e.refuse(c.Pos(), "fmt.Println with %d args not yet supported", len(c.Args))
			}
			arg := c.Args[0]
			at := e.info.TypeOf(arg)
			if e.isString(at) && e.yieldsStr(arg) {
				// Str value: print via the Str surface (println of a
				// struct would print its fields). Goes through strExpr
				// so a Vec element is copied before the call —
				// str_println frees its by-value argument.
				v, err := e.strExpr(arg)
				if err != nil {
					return "", err
				}
				e.useStr = true
				e.line("str_println(%s);", v)
			} else {
				v, err := e.expr(arg)
				if err != nil {
					return "", err
				}
				if e.isString(at) {
					e.line("println(%s);", v)
				} else {
					e.line("println(\"{}\", %s);", v)
				}
			}
			return "", nil
		}
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" && sel.Sel.Name == "Printf" {
			return e.fmtPrintf(c)
		}
		// ReadDir/Stat/stderr unlock: method calls on lowered
		// DirEntry/FileInfo values and os.Stderr/os.Stdout.
		if v, handled, err := e.callValueMethod(c, sel); handled {
			return v, err
		}
		return "", e.refuse(c.Pos(), "unsupported selector call")
	}
	id, ok := c.Fun.(*ast.Ident)
	if !ok {
		return "", e.refuse(c.Pos(), "unsupported call target %T", c.Fun)
	}
	// Fused index/NUL idiom (57358): recognised helper decls
	// lower to the packed runtime extern directly.
	if fn, ok := e.info.Uses[id].(*types.Func); ok && e.fusedIndexNul[fn] && len(c.Args) == 4 {
		a, err := e.strExpr(c.Args[0])
		if err != nil {
			return "", err
		}
		b, err := e.strExpr(c.Args[1])
		if err != nil {
			return "", err
		}
		pos, err := e.expr(c.Args[2])
		if err != nil {
			return "", err
		}
		fold, err := e.expr(c.Args[3])
		if err != nil {
			return "", err
		}
		e.useStringSai = true
		if e.pureExpr(c.Args[0]) && e.pureExpr(c.Args[1]) {
			return fmt.Sprintf("sa_string_index_rel_nul(STR_PTR(%s), STR_LEN(%s), STR_PTR(%s), STR_LEN(%s), %s as u64, %s)", a, a, b, b, pos, fold), nil
		}
		e.needIndexNul = true
		return fmt.Sprintf("__gosla_index_nul(%s, %s, %s, %s)", a, b, pos, fold), nil
	}
	switch id.Name {
	case "len":
		if len(c.Args) != 1 {
			return "", e.refuse(c.Pos(), "len needs 1 arg")
		}
		return e.lenText(c.Args[0])
	case "int":
		// int(x): i64 stays as-is; other integer kinds (byte from
		// str_byte_at, int32, ...) cast `as i64`. Non-integer input
		// (float, string) is a positioned refusal.
		if len(c.Args) != 1 {
			return "", e.refuse(c.Pos(), "int needs 1 arg")
		}
		at := e.info.TypeOf(c.Args[0])
		if at == nil {
			return "", e.refuse(c.Pos(), "int conversion of unknown type")
		}
		b, ok := at.Underlying().(*types.Basic)
		if !ok || b.Info()&types.IsInteger == 0 {
			return "", e.refuse(c.Pos(), "int conversion from %s not yet supported", at)
		}
		v, err := e.expr(c.Args[0])
		if err != nil {
			return "", err
		}
		if b.Kind() == types.Int || b.Kind() == types.Int64 {
			return v, nil
		}
		return fmt.Sprintf("(%s as i64)", v), nil
	case "append", "make", "delete":
		return "", e.refuse(c.Pos(), "%s is only supported in statement position", id.Name)
	case "new":
		// G2 (task 170, Muse 48081): new(T) has no SLA lowering — SLA
		// has no `new` builtin, so emitting it verbatim as
		// `new(<type>)` fails at build time with UndefinedVariable.
		// Refuse loudly instead (Muse DM 48011: new() is a loud
		// refusal, never a verbatim mistranslation). Only the
		// predeclared builtin resolves to *types.Builtin: a
		// user-defined function named `new` resolves to *types.Func
		// and falls through to the generic call path below, so
		// shadowing keeps working.
		if _, isBuiltin := e.info.Uses[id].(*types.Builtin); isBuiltin {
			if len(c.Args) != 1 {
				return "", e.refuse(c.Pos(), "new needs 1 arg")
			}
			at := e.info.TypeOf(c.Args[0])
			if at == nil {
				return "", e.refuse(c.Pos(), "new() is not yet supported")
			}
			return "", e.refuse(c.Pos(), "new(%s) is not yet supported", at)
		}
	case "string":
		// I3d (Muse 28027): string(x) conversions convert via the SLA
		// layer (I3c str.sla): []byte -> str_from_bytes_v, rune / <=32-bit
		// integer -> str_from_rune, string-typed -> strExpr identity.
		// Only the predeclared type conversion converts here: string(x)
		// resolves to a *types.TypeName, not a *types.Builtin (census
		// bug note) — a user-defined function named `string` falls
		// through to the generic call path below. Unconvertible forms
		// ([]rune, 64-bit integers, misc named types) refuse loudly at
		// emit with a positioned message, never a verbatim `string(...)`
		// call (AGENTS.md rule 4).
		if _, isConv := e.info.Uses[id].(*types.TypeName); isConv {
			if len(c.Args) != 1 {
				return "", e.refuse(c.Pos(), "string needs 1 arg")
			}
			return e.stringConv(c.Args[0], c.Pos())
		}
	}
	// Call arguments: when the callee is a named function whose i-th
	// parameter is string-typed (declared Str), convert the argument
	// via strExpr so the Str parameter receives a Str value (G4).
	// Builtins (len/int/string/...) resolve to *types.Builtin, not
	// *types.Func, and are left alone — string(x) is I3's target.
	// Variadic callees are not converted (no variadic Str support).
	var strParams []bool
	var ptrParams []bool
	if fn, ok := e.info.Uses[id].(*types.Func); ok {
		if sig, ok := fn.Type().(*types.Signature); ok && !sig.Variadic() {
			for i := 0; i < sig.Params().Len(); i++ {
				strParams = append(strParams, e.isString(sig.Params().At(i).Type()))
				_, isPtr := sig.Params().At(i).Type().Underlying().(*types.Pointer)
				ptrParams = append(ptrParams, isPtr)
			}
		}
	}
	var args []string
	for i, a := range c.Args {
		var v string
		var err error
		if i < len(strParams) && strParams[i] {
			v, err = e.strExpr(a)
		} else if i < len(ptrParams) && ptrParams[i] {
			// G1 aggregate call argument: a bare borrow is accepted
			// as a call argument to a *T parameter (raw probes
			// r8/r24), while addrOf refuses aggregate operands
			// (the round-trip gives the wrong address for
			// aggregates, r41-r49). Render &<place> bare here; the
			// place evaluates inline in the call, in source order.
			// Scalar operands fall through to e.expr (round-trip).
			if u, ok := a.(*ast.UnaryExpr); ok && u.Op == token.AND {
				if place, isAgg := e.aggregateAddrPlace(u.X); isAgg {
					v = "&" + place
					args = append(args, v)
					continue
				}
			}
			v, err = e.expr(a)
		} else {
			v, err = e.expr(a)
		}
		if err != nil {
			return "", err
		}
		args = append(args, v)
	}
	return fmt.Sprintf("%s(%s)", id.Name, strings.Join(args, ", ")), nil
}

// stringConv emits a string(x) conversion via the I3c SLA layer
// (sla_std/str.sla). Classification is by the argument's UNDERLYING type,
// so named types work: fmt.buffer ([]byte), json.Number / jsontext.Pointer
// (string). Sets useStr for the converting forms.
func (e *emitter) stringConv(x ast.Expr, pos token.Pos) (string, error) {
	at := e.info.TypeOf(x)
	if at == nil {
		return "", e.refuse(pos, "string conversion of unknown type")
	}
	switch u := at.Underlying().(type) {
	case *types.Slice:
		if b, ok := u.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Uint8 {
			// ReadFile view fusion (51999): string(data) where data
			// is a scanReadViews variable emits a borrowed Str view
			// over the runtime read buffer; both bulk copies (into
			// the Vec, then into the string) are elided. The scan
			// proved data has no other use, so the copy Go would
			// make is unobservable in safe code.
			if id, ok := ast.Unparen(x).(*ast.Ident); ok {
				if rv := e.readViews[e.info.Uses[id]]; rv != nil && rv.ptrVar != "" {
					e.useStr = true
					return fmt.Sprintf("Str { ptr: %s, len: %s }", rv.ptrVar, rv.lenVar), nil
				}
			}
			v, err := e.expr(x)
			if err != nil {
				return "", err
			}
			e.useStr = true
			e.needStrFromBytes = true
			return fmt.Sprintf("__gosla_str_from_bytes(%s)", v), nil
		}
		return "", e.refuse(pos, "string(%s) conversion not yet supported (I3: only []byte)", at)
	case *types.Basic:
		if u.Kind() == types.String || u.Kind() == types.UntypedString {
			// Identity: string(s) where s is already a string
			// (incl. named string types: json.Number, jsontext.Pointer).
			return e.strExpr(x)
		}
		if u.Info()&types.IsInteger != 0 {
			switch u.Kind() {
			case types.Int32, types.Int8, types.Int16, types.Uint8, types.Uint16, types.Uint32, types.UntypedRune, types.UntypedInt:
				// Untyped constants: verify the value fits i32 before
				// emitting `as i32` — a wider value would wrap silently
				// (Go yields U+FFFD for out-of-range code points).
				if u.Kind() == types.UntypedInt || u.Kind() == types.UntypedRune {
					if err := e.checkRuneConst(x, pos); err != nil {
						return "", err
					}
				}
				v, err := e.expr(x)
				if err != nil {
					return "", err
				}
				e.useStr = true
				return fmt.Sprintf("str_from_rune(%s as i32)", v), nil
			default:
				return "", e.refuse(pos, "string(%s) conversion not yet supported (I3: 64-bit integer)", at)
			}
		}
		return "", e.refuse(pos, "string(%s) conversion not yet supported (I3)", at)
	default:
		return "", e.refuse(pos, "string(%s) conversion not yet supported (I3)", at)
	}
}

// checkRuneConst verifies an untyped rune/int constant fits in i32, so
// `as i32` in the emitted code cannot wrap it silently. CHAR literals fold
// to a code point in e.expr (always in range); INT literals are checked
// from their text; named constants resolve via *types.Const. Anything else
// (a computed constant expression) refuses loudly.
func (e *emitter) checkRuneConst(x ast.Expr, pos token.Pos) error {
	switch ex := x.(type) {
	case *ast.BasicLit:
		if ex.Kind == token.CHAR {
			return nil
		}
		if ex.Kind != token.INT {
			return e.refuse(pos, "string() of non-integer constant not yet supported (I3)")
		}
		n, err := strconv.ParseInt(ex.Value, 0, 64)
		if err != nil || n > 2147483647 || n < -2147483648 {
			return e.refuse(pos, "string() integer constant out of i32 range (I3)")
		}
		return nil
	case *ast.Ident:
		if c, ok := e.info.Uses[ex].(*types.Const); ok {
			n, err := strconv.ParseInt(c.Val().String(), 10, 64)
			if err != nil || n > 2147483647 || n < -2147483648 {
				return e.refuse(pos, "string() integer constant out of i32 range (I3)")
			}
			return nil
		}
		return e.refuse(pos, "string() of non-literal constant not yet supported (I3)")
	default:
		return e.refuse(pos, "string() of computed constant expression not yet supported (I3)")
	}
}

// fmtPrintf lowers fmt.Printf with a string-literal format to a single
// SLA println: %d/%v/%s verbs become {}, %% becomes %, and one trailing
// newline is dropped (println supplies the line terminator). Anything
// outside that subset — non-literal format, other verbs, flags/width,
// interior newlines, verb/arg count mismatch — is a positioned refusal,
// never an approximation (AGENTS.md rule 4).
func (e *emitter) fmtPrintf(c *ast.CallExpr) (string, error) {
	if len(c.Args) == 0 {
		return "", e.refuse(c.Pos(), "fmt.Printf needs at least a format argument")
	}
	lit, ok := c.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", e.refuse(c.Pos(), "fmt.Printf format must be a string literal")
	}
	format, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", e.refuse(c.Pos(), "fmt.Printf format literal does not unquote")
	}
	var text strings.Builder
	verbs := 0
	for i := 0; i < len(format); i++ {
		ch := format[i]
		if ch == '\n' {
			if i != len(format)-1 {
				return "", e.refuse(c.Pos(), "fmt.Printf format with interior newline not yet supported")
			}
			continue // trailing newline: println terminates the line
		}
		if ch != '%' {
			text.WriteByte(ch)
			continue
		}
		i++
		if i >= len(format) {
			return "", e.refuse(c.Pos(), "fmt.Printf format ends with a bare %%")
		}
		switch format[i] {
		case '%':
			text.WriteByte('%')
		case 'd', 'v', 's':
			text.WriteString("{}")
			verbs++
		default:
			return "", e.refuse(c.Pos(), "fmt.Printf verb %%%c not yet supported", format[i])
		}
	}
	if verbs != len(c.Args)-1 {
		return "", e.refuse(c.Pos(), "fmt.Printf format has %d verbs for %d args", verbs, len(c.Args)-1)
	}
	var args []string
	for _, a := range c.Args[1:] {
		v, err := e.expr(a)
		if err != nil {
			return "", err
		}
		args = append(args, v)
	}
	if len(args) == 0 {
		e.line("println(%s);", strconv.Quote(text.String()))
	} else {
		e.line("println(%s, %s);", strconv.Quote(text.String()), strings.Join(args, ", "))
	}
	return "", nil
}
