package gosla

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Per-function pre-analysis for multi-package mode (gate 0 increment 2).
//
// SLA locals are values; a Go local whose address is taken (pointer-receiver
// method call, &x) needs pointer storage so mutations through the pointer
// land on the variable itself — the same escape decision a Go compiler
// makes. analyzeFunc marks such locals (addrVars): they are defined as
// Box::into_raw(Box::new(v)) and read back as (*x). Params/receivers keep
// their Go name for the incoming value and get a renamed pointer storage
// (addrStore), re-bound at the top of the body.
//
// litStr marks string locals whose every definition is a string literal:
// only those (and literals/constants themselves) have a raw byte-string
// SLA value the errors.New bridge can consume. strVec marks string locals
// holding a go_errors_error_string result (a Vec<u8>, not an SLA string).

func (e *emitter) analyzeFunc(fn *ast.FuncDecl, sig *types.Signature) {
	e.addrVars = map[types.Object]bool{}
	e.addrStore = map[types.Object]string{}
	e.litStr = map[types.Object]bool{}
	e.strVec = map[types.Object]bool{}
	e.curParams = map[types.Object]bool{}
	e.hoist = nil
	if sig != nil {
		for i := 0; i < sig.Params().Len(); i++ {
			e.curParams[sig.Params().At(i)] = true
		}
		if r := sig.Recv(); r != nil {
			e.curParams[r] = true
		}
	}
	if fn.Body == nil {
		return
	}
	poison := map[types.Object]bool{}
	markAddr := func(x ast.Expr) {
		id, ok := unparen(x).(*ast.Ident)
		if !ok {
			return
		}
		obj := e.info.Uses[id]
		v, isVar := obj.(*types.Var)
		if !isVar || v == nil {
			return
		}
		// Only function-local variables (params, receiver, locals) can be
		// re-stored; package-level variables are refused elsewhere.
		if v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
			return
		}
		if _, isPtr := e.info.TypeOf(id).(*types.Pointer); isPtr {
			return
		}
		e.addrVars[obj] = true
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				if s := e.info.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
					if fnObj, ok := s.Obj().(*types.Func); ok {
						if _, isPtr := fnObj.Type().(*types.Signature).Recv().Type().(*types.Pointer); isPtr {
							markAddr(sel.X)
						}
					}
				}
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				markAddr(x.X)
			}
		case *ast.AssignStmt:
			if len(x.Lhs) == len(x.Rhs) {
				for i, lhs := range x.Lhs {
					id, ok := lhs.(*ast.Ident)
					if !ok {
						continue
					}
					obj := e.defOrUse(id)
					if obj == nil {
						continue
					}
					rt := e.info.TypeOf(x.Rhs[i])
					if rt == nil || !e.isString(rt) {
						continue
					}
					if isStringLitExpr(x.Rhs[i], e.info) && !poison[obj] {
						e.litStr[obj] = true
					} else {
						poison[obj] = true
						delete(e.litStr, obj)
					}
					if e.isErrorStringCall(x.Rhs[i]) {
						e.strVec[obj] = true
					}
				}
			}
		case *ast.ValueSpec:
			for i, nm := range x.Names {
				if i >= len(x.Values) {
					continue
				}
				obj := e.info.Defs[nm]
				if obj == nil {
					continue
				}
				rt := e.info.TypeOf(x.Values[i])
				if rt == nil || !e.isString(rt) {
					continue
				}
				if isStringLitExpr(x.Values[i], e.info) && !poison[obj] {
					e.litStr[obj] = true
				} else {
					poison[obj] = true
					delete(e.litStr, obj)
				}
				if e.isErrorStringCall(x.Values[i]) {
					e.strVec[obj] = true
				}
			}
		}
		return true
	})
	// Params/receivers that are address-taken get a renamed pointer
	// storage; body locals keep their own name (their definition site is
	// rewritten to allocate the Box).
	for obj := range e.addrVars {
		if e.curParams[obj] {
			e.addrStore[obj] = obj.Name() + "__p"
		}
	}
	// Package-level state (gate 0 increment 3): a body that mentions a
	// package-level variable needs the globals pointer at entry.
	e.fnNeedsGlobals = false
	if e.globals != nil {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if _, isVar := e.pkgVarFieldOf(e.defOrUse(id)); isVar {
					e.fnNeedsGlobals = true
				}
			}
			return true
		})
	}
}

// defOrUse returns the types.Object an identifier defines or uses.
func (e *emitter) defOrUse(id *ast.Ident) types.Object {
	if obj := e.info.Defs[id]; obj != nil {
		return obj
	}
	return e.info.Uses[id]
}

// addrStoreName returns the SLA variable holding the *T storage of an
// address-taken local: the renamed storage for params/receivers, else the
// variable's own name.
func (e *emitter) addrStoreName(obj types.Object, fallback string) string {
	if s, ok := e.addrStore[obj]; ok {
		return s
	}
	return fallback
}

// bindVar binds value text to the variable an identifier denotes,
// honouring the address-taken storage model in multi mode: definitions of
// an addrVar allocate its Box; assignments write through the pointer.
func (e *emitter) bindVar(id *ast.Ident, value string, define bool) {
	if e.multi && id != nil {
		if obj := e.defOrUse(id); obj != nil {
			if field, isVar := e.pkgVarFieldOf(obj); isVar {
				// Assignment to a package-level variable writes its
				// globals-struct field (gate 0 increment 3).
				e.line("__g.%s = %s;", field, value)
				return
			}
			if e.addrVars[obj] {
				store := e.addrStoreName(obj, id.Name)
				if define {
					e.line("let %s = Box::into_raw(Box::new(%s));", store, value)
				} else {
					e.line("(*%s) = %s;", store, value)
				}
				return
			}
		}
	}
	e.bind(id.Name, value, define)
}

// exprPlace renders x as an assignment place: an address-taken local is
// its pointer storage (auto-deref writes through it); anything else is
// the ordinary expression form.
func (e *emitter) exprPlace(x ast.Expr) (string, error) {
	if e.multi {
		if p, ok := e.pkgVarPlace(x); ok {
			return p, nil
		}
		if id, ok := unparen(x).(*ast.Ident); ok {
			if obj := e.info.Uses[id]; obj != nil && e.addrVars[obj] {
				return e.addrStoreName(obj, id.Name), nil
			}
		}
	}
	return e.expr(x)
}

func unparen(x ast.Expr) ast.Expr {
	for {
		if p, ok := x.(*ast.ParenExpr); ok {
			x = p.X
			continue
		}
		return x
	}
}

// isStringLitExpr reports whether x is a string literal or a string
// constant (both fold to a raw byte-string SLA value).
func isStringLitExpr(x ast.Expr, info *types.Info) bool {
	switch v := unparen(x).(type) {
	case *ast.BasicLit:
		return v.Kind == token.STRING
	case *ast.Ident:
		if _, isConst := info.Uses[v].(*types.Const); isConst {
			_, ok := constLiteral(info.Uses[v])
			return ok && info.TypeOf(v) != nil && isStringType(info.TypeOf(v))
		}
	}
	return false
}

func isStringType(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.String
}

// isErrorStringCall reports whether x is a call of the builtin error's
// Error() method (which the emitter maps to go_errors_error_string).
func (e *emitter) isErrorStringCall(x ast.Expr) bool {
	c, ok := x.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Error" || len(c.Args) != 0 {
		return false
	}
	s := e.info.Selections[sel]
	return s != nil && s.Kind() == types.MethodVal && isErrorType(e.info.TypeOf(sel.X))
}

// zeroStructLit renders a zero composite literal for a local named struct
// type, recursing into nested struct fields; ok=false when any field has
// no zero rendering.
func (e *emitter) zeroStructLit(t types.Type) (string, bool) {
	named, ok := t.(*types.Named)
	if !ok {
		return "", false
	}
	u, ok := named.Underlying().(*types.Struct)
	if !ok {
		return "", false
	}
	if e.multi && !e.isLocalPkg(named.Obj().Pkg()) {
		return "", false
	}
	parts := make([]string, u.NumFields())
	for i := 0; i < u.NumFields(); i++ {
		zv, ok := e.zeroLit(u.Field(i).Type())
		if !ok {
			return "", false
		}
		parts[i] = fieldName(u.Field(i).Name()) + ": " + zv
	}
	return e.typeName(named) + " { " + strings.Join(parts, ", ") + " }", true
}

// zeroLit is zeroValue extended with struct literals (multi mode).
func (e *emitter) zeroLit(t types.Type) (string, bool) {
	if zv, ok := e.zeroValue(t); ok {
		return zv, true
	}
	if _, isStruct := t.Underlying().(*types.Struct); isStruct {
		return e.zeroStructLit(t)
	}
	return "", false
}
