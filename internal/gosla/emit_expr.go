package gosla

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

func (e *emitter) expr(x ast.Expr) (string, error) {
	switch ex := x.(type) {
	case *ast.BasicLit:
		switch ex.Kind {
		case token.INT, token.STRING:
			return ex.Value, nil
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
		switch ex.Name {
		case "true", "false", "nil":
			return ex.Name, nil
		}
		if e.multi {
			// Package-level variable read (gate 0 increment 3): the
			// value lives in the globals struct fetched at entry.
			if field, isVar := e.pkgVarFieldOf(e.info.Uses[ex]); isVar {
				return e.pkgVarValue(field, e.info.TypeOf(ex), x.Pos())
			}
			// Address-taken locals are stored as *T; a value read must
			// materialize the pointee WITHOUT claiming it: a bare (*x)
			// deref copy makes the SLA settle free the pointee (probed:
			// the box is freed and later writes land in freed memory).
			// Struct pointees are rebuilt field by field from place
			// reads; scalar pointees deref safely.
			if obj := e.info.Uses[ex]; obj != nil && e.addrVars[obj] {
				store := e.addrStoreName(obj, ex.Name)
				t := e.info.TypeOf(ex)
				if _, isStruct := t.Underlying().(*types.Struct); isStruct {
					return e.derefCopy(store, t, x.Pos())
				}
				return "(*" + store + ")", nil
			}
		}
		return ex.Name, nil
	case *ast.ParenExpr:
		return e.expr(ex.X)
	case *ast.StarExpr:
		if !e.multi {
			return "", e.refuse(x.Pos(), "unsupported expression %T", x)
		}
		t := e.info.TypeOf(ex)
		if _, isStruct := t.Underlying().(*types.Struct); isStruct {
			place, err := e.ptrPlace(ex.X)
			if err != nil {
				return "", err
			}
			return e.derefCopy(place, t, x.Pos())
		}
		v, err := e.expr(ex.X)
		if err != nil {
			return "", err
		}
		return "(*" + v + ")", nil
	case *ast.UnaryExpr:
		if e.multi && ex.Op == token.AND {
			return e.addressOf(ex)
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
		if ex.Op == token.ADD && (e.isString(e.info.TypeOf(ex.X)) || e.isString(e.info.TypeOf(ex.Y))) {
			return "", e.refuse(x.Pos(), "string concatenation not yet supported (needs an SLA-level Str concat surface)")
		}
		if e.multi && (ex.Op == token.EQL || ex.Op == token.NEQ) {
			// err == nil / err != nil, against the gostd nil error (0 as ptr).
			isNilIdent := func(x ast.Expr) bool {
				id, ok := x.(*ast.Ident)
				return ok && id.Name == "nil"
			}
			var other ast.Expr
			switch {
			case isNilIdent(ex.X) && isErrorType(e.info.TypeOf(ex.Y)):
				other = ex.Y
			case isNilIdent(ex.Y) && isErrorType(e.info.TypeOf(ex.X)):
				other = ex.X
			}
			if other != nil {
				ov, err := e.expr(other)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("(%s %s 0 as ptr)", ov, ex.Op), nil
			}
			// An error string is a Vec<u8> on the SLA side; comparing it
			// with an SLA Str would not even type-check, and there is no
			// byte-string equality surface yet.
			if (e.isString(e.info.TypeOf(ex.X)) || e.isString(e.info.TypeOf(ex.Y))) &&
				(e.isErrStringExpr(ex.X) || e.isErrStringExpr(ex.Y)) {
				return "", e.refuse(x.Pos(), "comparing an error string (err.Error()) is not yet supported: it is a Vec<u8> on the SLA side and sla_std has no byte-string equality surface")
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
	case *ast.SelectorExpr:
		if e.multi {
			if id, ok := ex.X.(*ast.Ident); ok {
				if _, isPkg := e.info.Uses[id].(*types.PkgName); isPkg {
					obj := e.info.Uses[ex.Sel]
					if _, isConst := obj.(*types.Const); isConst {
						if lit, okk := constLiteral(obj); okk {
							return lit, nil
						}
						return "", e.refuse(x.Pos(), "unsupported constant %q (only int/bool/string constants fold)", ex.Sel.Name)
					}
					if field, isVar := e.pkgVarFieldOf(obj); isVar {
						return e.pkgVarValue(field, e.info.TypeOf(ex), x.Pos())
					}
					return "", e.refuse(x.Pos(), "unsupported package-level selector %q (not a constant or a supported package-level variable)", ex.Sel.Name)
				}
			}
			if sel := e.info.Selections[ex]; sel != nil && sel.Kind() == types.MethodVal {
				return "", e.refuse(x.Pos(), "method values not yet supported (gate 1)")
			}
			// Field access rooted at a package-level variable reads
			// through the globals struct (gate 0 increment 3); a
			// struct-typed field is rebuilt like any struct copy.
			if place, ok := e.pkgVarPlace(ex.X); ok {
				place += "." + fieldName(ex.Sel.Name)
				if t := e.info.TypeOf(ex); t != nil {
					if _, isStruct := t.Underlying().(*types.Struct); isStruct {
						return e.derefCopy(place, t, x.Pos())
					}
				}
				return place, nil
			}
			// Field access on an address-taken local reads through its
			// pointer storage (auto-deref place read), never through a
			// materialized copy of the pointee.
			if id, ok := unparen(ex.X).(*ast.Ident); ok {
				if obj := e.info.Uses[id]; obj != nil && e.addrVars[obj] {
					return e.addrStoreName(obj, id.Name) + "." + fieldName(ex.Sel.Name), nil
				}
			}
		}
		xv, err := e.expr(ex.X)
		if err != nil {
			return "", err
		}
		return xv + "." + fieldName(ex.Sel.Name), nil
	case *ast.CompositeLit:
		return e.compositeLit(ex)
	case *ast.CallExpr:
		return e.call(ex)
	default:
		return "", e.refuse(x.Pos(), "unsupported expression %T", x)
	}
}

func (e *emitter) indexExpr(ex *ast.IndexExpr) (string, error) {
	xt := e.info.TypeOf(ex.X)
	if xt != nil && e.isString(xt) {
		return "", e.refuse(ex.Pos(), "string indexing not yet supported (needs an SLA-level Str byte surface)")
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

func (e *emitter) compositeLit(ex *ast.CompositeLit) (string, error) {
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
		if e.multi && !e.isLocalPkg(named.Obj().Pkg()) {
			return "", e.refuse(ex.Pos(), "composite literal of type %s not yet supported (package is not in the transpile set)", named.Obj().Name())
		}
		fields := make([]string, u.NumFields())
		vals := make([]string, u.NumFields())
		for i := 0; i < u.NumFields(); i++ {
			fields[i] = fieldName(u.Field(i).Name())
			zv, _ := e.zeroValue(u.Field(i).Type())
			vals[i] = zv
		}
		for i, elt := range ex.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				key := kv.Key.(*ast.Ident).Name
				for j := 0; j < u.NumFields(); j++ {
					if u.Field(j).Name() == key {
						v, err := e.expr(kv.Value)
						if err != nil {
							return "", err
						}
						vals[j] = v
					}
				}
			} else {
				v, err := e.expr(elt)
				if err != nil {
					return "", err
				}
				vals[i] = v
			}
		}
		var parts []string
		for i := range fields {
			parts = append(parts, fields[i]+": "+vals[i])
		}
		return fmt.Sprintf("%s { %s }", e.typeName(named), strings.Join(parts, ", ")), nil
	case *types.Array:
		ez, _ := e.zeroValue(u.Elem())
		vals := make([]string, u.Len())
		for i := range vals {
			vals[i] = ez
		}
		for _, elt := range ex.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				idx, err := e.expr(kv.Key)
				if err != nil {
					return "", err
				}
				var n int
				if _, err := fmt.Sscanf(idx, "%d", &n); err != nil {
					return "", e.refuse(ex.Pos(), "array literal key must be a constant index")
				}
				v, err := e.expr(kv.Value)
				if err != nil {
					return "", err
				}
				vals[n] = v
			}
		}
		pos := 0
		for _, elt := range ex.Elts {
			if _, ok := elt.(*ast.KeyValueExpr); ok {
				continue
			}
			v, err := e.expr(elt)
			if err != nil {
				return "", err
			}
			vals[pos] = v
			pos++
		}
		return "[" + strings.Join(vals, ", ") + "]", nil
	default:
		return "", e.refuse(ex.Pos(), "composite literal of %T not yet supported", t.Underlying())
	}
}

func (e *emitter) call(c *ast.CallExpr) (string, error) {
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" && sel.Sel.Name == "Println" {
			if len(c.Args) != 1 {
				return "", e.refuse(c.Pos(), "fmt.Println with %d args not yet supported", len(c.Args))
			}
			arg := c.Args[0]
			at := e.info.TypeOf(arg)
			if e.multi && isErrorType(at) {
				return "", e.refuse(c.Pos(), "fmt.Println of an error value is not yet supported: printing it needs the err.Error() string, which has no SLA print surface yet (see errors.New mapping notes)")
			}
			if e.multi && e.isErrStringExpr(arg) {
				return "", e.refuse(c.Pos(), "fmt.Println of an error string (err.Error()) is not yet supported: go_errors_error_string yields a Vec<u8>, and a Vec<u8> has no SLA print surface (println of a Vec<u8> prints empty; str::from_utf8 has no text-road emission)")
			}
			v, err := e.expr(arg)
			if err != nil {
				return "", err
			}
			if e.isString(at) {
				e.line("println(%s);", v)
			} else {
				e.line("println(\"{}\", %s);", v)
			}
			return "", nil
		}
		if e.multi {
			if id, ok := sel.X.(*ast.Ident); ok {
				if pn, isPkg := e.info.Uses[id].(*types.PkgName); isPkg {
					// errors.New: emitter bridge (voted design A) — the
					// argument's bytes are copied into a Vec<u8> at the
					// call site, then the gostd constructor runs.
					if pn.Imported().Path() == "errors" && sel.Sel.Name == "New" {
						return e.errorsNew(c)
					}
					fnObj, ok := e.info.Uses[sel.Sel].(*types.Func)
					if !ok {
						return "", e.refuse(c.Pos(), "unsupported package-level call target %q", sel.Sel.Name)
					}
					if !e.isLocalPkg(fnObj.Pkg()) {
						return "", e.refuse(c.Pos(), "calls into package %q are not supported (package is not in the transpile set; gostd selector mapping is a separate increment)", fnObj.Pkg().Path())
					}
					args, err := e.callArgs(c)
					if err != nil {
						return "", err
					}
					return e.mangle(fnObj) + "(" + strings.Join(args, ", ") + ")", nil
				}
			}
			if s := e.info.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
				fnObj, ok := s.Obj().(*types.Func)
				if !ok {
					return "", e.refuse(c.Pos(), "unsupported method call")
				}
				msig := fnObj.Type().(*types.Signature)
				recvT := e.info.TypeOf(sel.X)
				// The builtin error's Error() maps to the gostd accessor.
				if isErrorType(recvT) && fnObj.Name() == "Error" {
					if len(c.Args) != 0 {
						return "", e.refuse(c.Pos(), "error.Error takes no arguments")
					}
					recv, err := e.expr(sel.X)
					if err != nil {
						return "", err
					}
					e.useErrors = true
					e.useVec = true
					return "go_errors_error_string(" + recv + ")", nil
				}
				_, methPtr := msig.Recv().Type().(*types.Pointer)
				_, recvPtr := recvT.(*types.Pointer)
				var recv string
				switch {
				case methPtr && recvPtr:
					// *T receiver, *T value: pass the pointer itself.
					v, err := e.expr(sel.X)
					if err != nil {
						return "", err
					}
					recv = v
				case methPtr && !recvPtr:
					// *T receiver, T value: Go takes the address — the
					// receiver must be an address-taken local, whose
					// storage IS the *T (see analyzeFunc). Anything
					// else (call results, composite literals, map
					// elements, field/index chains) is refused: Go
					// itself rejects the non-addressable ones, and
					// field/element addresses have no SLA surface.
					id, isID := unparen(sel.X).(*ast.Ident)
					if !isID {
						return "", e.refuse(c.Pos(), "pointer receiver method %q on a non-addressable or unsupported receiver: only plain addressable variables are supported (field/element addresses have no SLA surface)", fnObj.Name())
					}
					obj := e.info.Uses[id]
					if _, isVar := e.pkgVarFieldOf(obj); isVar {
						return "", e.refuse(c.Pos(), "pointer receiver method %q on package-level variable %q: the address of a package-level variable has no safe SLA surface (field addresses through the globals struct fault at runtime; probed)", fnObj.Name(), id.Name)
					}
					if obj == nil || !e.addrVars[obj] {
						return "", e.refuse(c.Pos(), "pointer receiver method %q on %q: receiver is not an addressable local variable", fnObj.Name(), id.Name)
					}
					recv = e.addrStoreName(obj, id.Name)
				case !methPtr && recvPtr:
					// T receiver, *T value: Go dereferences; the method
					// receives a copy of the pointee — rebuilt field by
					// field, because a bare (*p) deref copy frees the
					// pointee in the SLA settle (probed).
					place, err := e.ptrPlace(sel.X)
					if err != nil {
						return "", err
					}
					elem := recvT.(*types.Pointer).Elem()
					cv, err := e.derefCopy(place, elem, c.Pos())
					if err != nil {
						return "", err
					}
					recv = cv
				default:
					// T receiver, T value. For an address-taken local
					// expr() already yields (*x), the pointee copy.
					v, err := e.expr(sel.X)
					if err != nil {
						return "", err
					}
					recv = v
				}
				args, err := e.callArgs(c)
				if err != nil {
					return "", err
				}
				all := append([]string{recv}, args...)
				return e.methodName(fnObj) + "(" + strings.Join(all, ", ") + ")", nil
			}
		}
		return "", e.refuse(c.Pos(), "unsupported selector call")
	}
	id, ok := c.Fun.(*ast.Ident)
	if !ok {
		return "", e.refuse(c.Pos(), "unsupported call target %T", c.Fun)
	}
	switch id.Name {
	case "len":
		if len(c.Args) != 1 {
			return "", e.refuse(c.Pos(), "len needs 1 arg")
		}
		v, err := e.expr(c.Args[0])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("len(%s)", v), nil
	case "new":
		if e.multi {
			return e.newPtr(c)
		}
	case "append", "make", "delete":
		return "", e.refuse(c.Pos(), "%s is only supported in statement position", id.Name)
	}
	args, err := e.callArgs(c)
	if err != nil {
		return "", err
	}
	callee := id.Name
	if e.multi {
		if fnObj, ok := e.info.Uses[id].(*types.Func); ok {
			callee = e.mangle(fnObj)
		}
	}
	return fmt.Sprintf("%s(%s)", callee, strings.Join(args, ", ")), nil
}

// isErrStringExpr reports whether x yields an error string: an
// err.Error() call, or a local variable holding one's result.
func (e *emitter) isErrStringExpr(x ast.Expr) bool {
	if e.isErrorStringCall(x) {
		return true
	}
	if id, ok := unparen(x).(*ast.Ident); ok {
		if obj := e.info.Uses[id]; obj != nil && e.strVec[obj] {
			return true
		}
	}
	return false
}

// errorsNew emits the voted emitter bridge for errors.New (design A):
// the message's bytes are copied into a fresh Vec<u8> by a statement
// block hoisted in front of the enclosing statement, and the gostd
// constructor go_errors_new runs on it. The gostd corpus convention
// (go_errors_new(msg: Vec<u8>)) is untouched.
//
// Only arguments whose SLA value is a raw byte string are supported:
// string literals, string constants, and locals whose every definition
// is a string literal. A Str-typed value (parameter, call result, ...)
// has no byte-slice surface in SLA — .as_bytes() resolves only on
// String/raw_ptr receivers — so those are refused, positioned.
func (e *emitter) errorsNew(c *ast.CallExpr) (string, error) {
	if len(c.Args) != 1 {
		return "", e.refuse(c.Pos(), "errors.New needs exactly 1 argument")
	}
	arg := c.Args[0]
	var argText string
	switch a := unparen(arg).(type) {
	case *ast.BasicLit:
		if a.Kind != token.STRING {
			return "", e.refuse(c.Pos(), "errors.New argument must be a string")
		}
		argText = a.Value
	case *ast.Ident:
		obj := e.info.Uses[a]
		switch {
		case obj == nil:
			return "", e.refuse(c.Pos(), "errors.New argument %q has no type information", a.Name)
		case isStringLitExpr(arg, e.info):
			argText = a.Name // constant: folded below by expr
			if _, isConst := obj.(*types.Const); isConst {
				v, err := e.expr(arg)
				if err != nil {
					return "", err
				}
				argText = v
			}
		case e.addrVars[obj]:
			return "", e.refuse(c.Pos(), "errors.New argument %q is address-taken; that combination is not yet supported", a.Name)
		case e.litStr[obj]:
			argText = a.Name
		case e.curParams[obj]:
			return "", e.refuse(c.Pos(), "errors.New with a string parameter is not yet supported: an SLA Str parameter has no byte-slice surface (Str->bytes gap; only literals and literal-backed locals bridge)")
		default:
			return "", e.refuse(c.Pos(), "errors.New argument %q is not a string literal or literal-backed local: its SLA value is not a raw byte string (Str->bytes gap)", a.Name)
		}
	default:
		return "", e.refuse(c.Pos(), "errors.New argument of this form is not yet supported: only string literals, constants and literal-backed locals bridge to Vec<u8> (Str->bytes gap)")
	}
	e.useErrors = true
	e.useVec = true
	bs := e.tmp()
	vec := e.tmp()
	i := e.tmp()
	e.hoistLine(0, "let %s = (%s).as_bytes();", bs, argText)
	e.hoistLine(0, "let %s: Vec<u8> = Vec::new();", vec)
	e.hoistLine(0, "let %s = 0;", i)
	e.hoistLine(0, "while %s < len(%s) {", i, bs)
	e.hoistLine(1, "%s.push(%s[%s]);", vec, bs, i)
	e.hoistLine(1, "%s = %s + 1;", i, i)
	e.hoistLine(0, "}")
	return "go_errors_new(" + vec + ")", nil
}

// addressOf emits Go's &x in multi mode. Composite literals allocate
// (Box::into_raw(Box::new(lit)) — the Go escape-to-heap case); a plain
// local must be address-taken (its storage IS the pointer). Field and
// element addresses have no SLA surface and are refused, as are
// addresses of pointers (**T has no slaType mapping).
func (e *emitter) addressOf(ex *ast.UnaryExpr) (string, error) {
	switch x := unparen(ex.X).(type) {
	case *ast.CompositeLit:
		lit, err := e.compositeLit(x)
		if err != nil {
			return "", err
		}
		return "Box::into_raw(Box::new(" + lit + "))", nil
	case *ast.Ident:
		obj := e.info.Uses[x]
		if _, isVar := e.pkgVarFieldOf(obj); isVar {
			return "", e.refuse(ex.Pos(), "address of package-level variable %q is not supported: the variable lives in the heap-allocated globals struct and field addresses through it fault at runtime (probed)", x.Name)
		}
		if obj != nil && e.addrVars[obj] {
			return e.addrStoreName(obj, x.Name), nil
		}
		return "", e.refuse(ex.Pos(), "address of %q is not supported here: only address-taken local variables and composite literals have an SLA address surface", x.Name)
	default:
		return "", e.refuse(ex.Pos(), "address of %T is not yet supported: field/element addresses have no SLA surface", ex.X)
	}
}

// newPtr emits new(T) for a local named struct type as a Box allocation
// of the zero value.
func (e *emitter) newPtr(c *ast.CallExpr) (string, error) {
	if len(c.Args) != 1 {
		return "", e.refuse(c.Pos(), "new needs exactly 1 argument")
	}
	t := e.info.TypeOf(c) // *T
	ptr, ok := t.(*types.Pointer)
	if !ok {
		return "", e.refuse(c.Pos(), "new of this type is not yet supported")
	}
	zl, ok := e.zeroStructLit(ptr.Elem())
	if !ok {
		return "", e.refuse(c.Pos(), "new(%s) is not yet supported: only local struct types with a renderable zero value", ptr.Elem().String())
	}
	return "Box::into_raw(Box::new(" + zl + "))", nil
}

// derefCopy renders a value copy of the struct at a pointer place:
// the struct literal rebuilt from place reads (place.field), recursing
// into nested struct fields. A bare (*place) deref is never emitted for
// a struct: the SLA settle treats a deref copy as owning the pointee
// and frees it (probed — a second use reads freed memory). Fields with
// no safe copy surface (strings, slices, maps, channels, arrays) are
// refused, positioned: Go would copy them by header, but an SLA read of
// such a field out of a place is a move/claim, not a header copy.
func (e *emitter) derefCopy(place string, t types.Type, pos token.Pos) (string, error) {
	named, ok := t.(*types.Named)
	if !ok {
		return "", e.refuse(pos, "value copy of a pointed-to %s is not yet supported (only named struct types)", t.String())
	}
	u, ok := named.Underlying().(*types.Struct)
	if !ok {
		return "", e.refuse(pos, "value copy of a pointed-to %s is not yet supported (only struct types)", t.String())
	}
	parts := make([]string, u.NumFields())
	for i := 0; i < u.NumFields(); i++ {
		f := u.Field(i)
		fv, err := e.fieldCopy(place+"."+fieldName(f.Name()), f.Type(), pos)
		if err != nil {
			return "", err
		}
		parts[i] = fieldName(f.Name()) + ": " + fv
	}
	return e.typeName(named) + " { " + strings.Join(parts, ", ") + " }", nil
}

func (e *emitter) fieldCopy(text string, t types.Type, pos token.Pos) (string, error) {
	if isErrorType(t) {
		return text, nil // an error is a ptr scalar
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Int, types.Bool:
			return text, nil
		}
		return "", e.refuse(pos, "value copy of a pointed-to struct with a %s field is not yet supported (no safe copy surface for that field type)", t.String())
	case *types.Pointer:
		if _, ok := e.slaType(t); ok {
			return text, nil
		}
		return "", e.refuse(pos, "value copy of a pointed-to struct with a %s field is not yet supported (pointer field has no slaType mapping)", t.String())
	case *types.Struct:
		return e.derefCopy(text, t, pos)
	}
	return "", e.refuse(pos, "value copy of a pointed-to struct with a %s field is not yet supported (no safe copy surface for that field type)", t.String())
}

// ptrPlace renders a text naming the pointer value of x such that
// repeated field reads through it (place.field) are safe: plain
// variables and place chains are used as-is; anything else (a call, a
// composite-literal address) is bound once into a hoisted temp.
func (e *emitter) ptrPlace(x ast.Expr) (string, error) {
	switch v := unparen(x).(type) {
	case *ast.Ident:
		if field, isVar := e.pkgVarFieldOf(e.info.Uses[v]); isVar {
			return "__g." + field, nil
		}
		if obj := e.info.Uses[v]; obj != nil && e.addrVars[obj] {
			return e.addrStoreName(obj, v.Name), nil
		}
		return v.Name, nil
	case *ast.SelectorExpr, *ast.IndexExpr:
		if placeRooted(v) {
			return e.expr(x)
		}
	}
	v, err := e.expr(x)
	if err != nil {
		return "", err
	}
	tmp := e.tmp()
	e.hoistLine(0, "let %s = %s;", tmp, v)
	return tmp, nil
}

// placeRooted reports whether an expression chain is rooted at a plain
// variable, so its text can be repeated for several field reads without
// repeating a computation.
func placeRooted(x ast.Expr) bool {
	switch v := unparen(x).(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return placeRooted(v.X)
	case *ast.IndexExpr:
		return placeRooted(v.X)
	case *ast.StarExpr:
		return placeRooted(v.X)
	}
	return false
}

// callArgs emits the argument expressions of a call.
func (e *emitter) callArgs(c *ast.CallExpr) ([]string, error) {
	var args []string
	for _, a := range c.Args {
		v, err := e.expr(a)
		if err != nil {
			return nil, err
		}
		args = append(args, v)
	}
	return args, nil
}
