package gosla

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
)

func (e *emitter) rangeStmt(st *ast.RangeStmt) error {
	typ := e.info.TypeOf(st.X)
	if typ == nil {
		return e.refuse(st.X.Pos(), "unknown range operand type")
	}
	if e.isString(typ) {
		return e.rangeString(st)
	}
	if ch, ok := typ.Underlying().(*types.Chan); ok {
		return e.rangeChan(st, ch)
	}
	val, plainValue := st.Value.(*ast.Ident)
	wantValue := st.Value != nil && (!plainValue || val.Name != "_")
	e.openBareBlock()
	var carrier, limit string
	var err error
	switch ty := typ.Underlying().(type) {
	case *types.Slice:
		carrier, limit, err = e.rangeSlice(st, ty, wantValue)
	case *types.Array:
		carrier, limit, err = e.rangeArray(st, ty, wantValue)
	default:
		return e.refuse(st.X.Pos(), "range currently requires a slice, array or string")
	}
	if err != nil {
		return err
	}

	ctr := e.tmp()
	incr := fmt.Sprintf("%s = %s + 1;", ctr, ctr)
	e.line("let %s = 0;", ctr)
	e.line("while %s < %s {", ctr, limit)
	e.ind++
	// Load the item before the key binding can shadow its carrier.
	item := fmt.Sprintf("%s[%s]", carrier, ctr)
	if key, ok := st.Key.(*ast.Ident); wantValue && ok && key.Name == carrier && st.Tok == token.DEFINE {
		temp := e.tmp()
		e.line("let %s = %s;", temp, item)
		item = temp
	}
	for i, dest := range []ast.Expr{st.Key, st.Value} {
		if dest == nil {
			continue
		}
		id, ok := dest.(*ast.Ident)
		if !ok {
			return e.refuse(dest.Pos(), "range variable must be a plain name")
		}
		if id.Name == "_" {
			continue
		}
		src := ctr
		if i == 1 {
			src = item
			// DirEntry range value: a plain let-copy of the
			// struct double-frees the name Str at scope exit
			// (raw probe r10); bind a header-copy literal.
			if sl, ok := typ.Underlying().(*types.Slice); ok && isDirEntryType(sl.Elem()) {
				src = fmt.Sprintf("__gosla_dir_entry { name: Str { ptr: %s.name.ptr, len: %s.name.len }, is_dir: %s.is_dir, kind: %s.kind }", item, item, item, item)
			}
		}
		e.bind(id.Name, src, st.Tok == token.DEFINE)
	}
	if err := e.loopBody(st.Body, incr); err != nil {
		return err
	}
	e.line("%s", incr)
	e.ind--
	e.line("}")
	e.closeBareBlock()
	return nil
}

// Go snapshots a slice header, not its values. A stable Vec can supply
// live reads of its original elements. If the source is replaced, retain
// the original element values only where writes through the old backing
// cannot be observed. Do not silently approximate a shared header.
func (e *emitter) rangeSlice(st *ast.RangeStmt, ty *types.Slice, wantValue bool) (string, string, error) {
	x := ast.Unparen(st.X)
	var carrier string
	if id, ok := x.(*ast.Ident); ok {
		carrier = id.Name
		if wantValue {
			rebound, grown, unsafeWrites := e.rangeSliceEffects(st.Body, e.info.Uses[id])
			if (rebound || grown) && unsafeWrites {
				return "", "", e.refuse(st.X.Pos(), "slice range cannot preserve shared backing after growth or reassignment with possible element writes")
			}
			if rebound {
				if rangeScalar(ty.Elem()) == "" {
					return "", "", e.refuse(st.X.Pos(), "reassigned slice range currently requires int or bool elements")
				}
				carrier = e.tmp()
				e.line("let %s = %s.clone();", carrier, id.Name)
			}
		}
	} else {
		// IO unlock: ranging over os.Args binds the argv helper call
		// first (the helper returns a fresh Vec<Str> each call, so
		// the range snapshots it exactly once, as Go does).
		if e.isOsArgs(x) {
			carrier = e.tmp()
			e.needArgs = true
			e.needHexVal = true
			e.line("let %s = __gosla_os_args();", carrier)
		} else if !e.freshRangeSlice(x) {
			return "", "", e.refuse(st.X.Pos(), "bind this computed slice before ranging; its backing cannot be captured here")
		} else {
			carrier = e.tmp()
			if err := e.bindValue(carrier, x, true); err != nil {
				return "", "", err
			}
		}
	}
	limit := e.tmp()
	e.line("let %s = len(%s);", limit, carrier)
	return carrier, limit, nil
}

// Within the admitted Go subset (no package state / closures), a direct
// call with scalar arguments can produce a slice without handing the
// callee an existing backing to return. The literal also creates its own.
func (e *emitter) freshRangeSlice(x ast.Expr) bool {
	switch val := ast.Unparen(x).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		if e.rangeBuiltin(val, "make") {
			// The existing make lowering repeats its bound in the
			// fill loop; here that is safe for an already checked
			// constant length, not for a computed length.
			return len(val.Args) == 2 && e.info.Types[val.Args[1]].Value != nil
		}
		id, ok := val.Fun.(*ast.Ident)
		if !ok {
			return false
		}
		if fn, ok := e.info.Uses[id].(*types.Func); !ok || fn.Type().(*types.Signature).Variadic() {
			return false
		}
		for _, arg := range val.Args {
			if rangeScalar(e.info.TypeOf(arg)) == "" {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func rangeScalar(t types.Type) string {
	if t != nil {
		if b, ok := t.Underlying().(*types.Basic); ok {
			switch b.Kind() {
			case types.Int, types.UntypedInt:
				return "i64"
			case types.Bool, types.UntypedBool:
				return "bool"
			}
		}
	}
	return ""
}

// A deliberately conservative effect check for a slice whose header may
// change while we still consume its original elements. Refuse a possible
// aliased write instead of binding to current storage or copying too early.
func (e *emitter) rangeSliceEffects(body *ast.BlockStmt, src types.Object) (rebound, grown, unsafeWrites bool) {
	selfAppends := make(map[*ast.CallExpr]bool)
	matches := func(x ast.Expr) bool {
		id, ok := ast.Unparen(x).(*ast.Ident)
		return ok && src != nil && e.info.Uses[id] == src
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch st := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range st.Lhs {
				if _, name := ast.Unparen(lhs).(*ast.Ident); !name {
					unsafeWrites = true
				}
				if !matches(lhs) {
					continue
				}
				if len(st.Lhs) != 1 || len(st.Rhs) != 1 {
					rebound, unsafeWrites = true, true
					continue
				}
				rhs := st.Rhs[0]
				call := asCall(rhs)
				if e.rangeBuiltin(call, "append") && len(call.Args) == 2 && matches(call.Args[0]) {
					grown = true
					selfAppends[call] = true
				} else {
					rebound = true
					if !e.freshRangeSlice(rhs) {
						unsafeWrites = true
					}
					ast.Inspect(rhs, func(expr ast.Node) bool {
						if id, ok := expr.(*ast.Ident); ok && matches(id) {
							// The existing rebind lowering fills a Vec
							// only after writing the destination.
							unsafeWrites = true
						}
						return !unsafeWrites
					})
				}
			}
		case *ast.RangeStmt:
			if st.Tok == token.ASSIGN && (matches(st.Key) || matches(st.Value)) {
				rebound, unsafeWrites = true, true
			}
		case *ast.IncDecStmt:
			if _, name := ast.Unparen(st.X).(*ast.Ident); !name {
				unsafeWrites = true
			}
		case *ast.CallExpr:
			if selfAppends[st] || e.rangeBuiltin(st, "len") || e.rangeBuiltin(st, "cap") {
				break
			}
			for _, arg := range st.Args {
				t := e.info.TypeOf(arg)
				if t == nil {
					unsafeWrites = true
				} else if _, scalar := t.Underlying().(*types.Basic); !scalar {
					unsafeWrites = true
				}
			}
		case *ast.GoStmt, *ast.DeferStmt, *ast.SelectStmt, *ast.SendStmt:
			unsafeWrites = true
		case *ast.UnaryExpr:
			if st.Op == token.AND || st.Op == token.ARROW {
				unsafeWrites = true
			}
		}
		return true
	})
	return
}

func (e *emitter) rangeBuiltin(call *ast.CallExpr, name string) bool {
	if call != nil {
		if id, ok := call.Fun.(*ast.Ident); ok && id.Name == name {
			_, ok := e.info.Uses[id].(*types.Builtin)
			return ok
		}
	}
	return false
}

func (e *emitter) rangeArray(st *ast.RangeStmt, ty *types.Array, wantValue bool) (string, string, error) {
	limit := strconv.FormatInt(ty.Len(), 10)
	if !wantValue && !e.arrayLenRequiresOperand(st.X) {
		// Go doesn't evaluate a constant-length array operand when
		// only indices are requested.
		return "", limit, nil
	}
	x := ast.Unparen(st.X)
	id, named := x.(*ast.Ident)
	if !named {
		v, err := e.assignmentExpr(x)
		if err != nil {
			return "", "", err
		}
		carrier := e.tmp()
		e.line("let %s = %s;", carrier, v)
		return carrier, limit, nil
	}
	if ty.Len() == 0 || !e.writesRangePlace(st.Body, e.info.Uses[id]) {
		// A named array with no writes to its storage has the same
		// observations as a copy. Go array value aliases are copies;
		// address-taking and non-string slice views are not admitted.
		return id.Name, limit, nil
	}
	// An array is a value, unlike a slice. Copy its scalar elements
	// by index so that assignment to the Go array cannot alter the
	// snapshot and an SLA array binding doesn't move the source.
	if elem := rangeScalar(ty.Elem()); elem != "" {
		snapshot, ctr := e.tmp(), e.tmp()
		zero := "0"
		if elem == "bool" {
			zero = "false"
		}
		e.line("let %s: [%s; %s] = [%s; %s];", snapshot, elem, limit, zero, limit)
		e.line("let %s = 0;", ctr)
		e.line("while %s < %s {", ctr, limit)
		e.ind++
		e.line("%s[%s] = %s[%s];", snapshot, ctr, id.Name, ctr)
		e.line("%s = %s + 1;", ctr, ctr)
		e.ind--
		e.line("}")
		return snapshot, limit, nil
	}
	return "", "", e.refuse(st.X.Pos(), "mutated array range value snapshots currently require int or bool elements")
}

func (e *emitter) writesRangePlace(body *ast.BlockStmt, src types.Object) bool {
	return writesRangeBinding(body, func(id *ast.Ident) bool {
		return src != nil && e.info.Uses[id] == src
	})
}

func writesRangeBinding(body *ast.BlockStmt, matches func(*ast.Ident) bool) bool {
	var root func(ast.Expr) bool
	root = func(x ast.Expr) bool {
		switch x := ast.Unparen(x).(type) {
		case *ast.Ident:
			return matches(x)
		case *ast.IndexExpr:
			return root(x.X)
		case *ast.SelectorExpr:
			return root(x.X)
		default:
			return false
		}
	}
	var writes bool
	ast.Inspect(body, func(n ast.Node) bool {
		if writes {
			return false
		}
		switch st := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range st.Lhs {
				writes = writes || root(lhs)
			}
		case *ast.RangeStmt:
			writes = st.Tok == token.ASSIGN && (root(st.Key) || root(st.Value))
		case *ast.IncDecStmt:
			writes = root(st.X)
		case *ast.UnaryExpr:
			writes = st.Op == token.AND && root(st.X)
		}
		return !writes
	})
	return writes
}

func (e *emitter) arrayLenRequiresOperand(x ast.Expr) bool {
	var evaluate bool
	ast.Inspect(x, func(n ast.Node) bool {
		if evaluate {
			return false
		}
		switch what := n.(type) {
		case *ast.CallExpr:
			// Type conversions are not calls. Keep walking their
			// operands, which may contain an actual function call.
			evaluate = !e.info.Types[what.Fun].IsType() && e.info.Types[what].Value == nil
		case *ast.UnaryExpr:
			evaluate = what.Op == token.ARROW
		case *ast.FuncLit:
			return false // the function body is not evaluated here
		}
		return !evaluate
	})
	return evaluate
}
