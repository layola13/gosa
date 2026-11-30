package gosla

// Package-level variables and init() functions, multi-package mode
// (gate 0 increment 3; F2 verdict A_prologue).
//
// SLA has no mutable globals: top-level let/var/static are syntax
// errors and top-level const must be a scalar. gosla therefore keeps
// every package-level variable as a field of one synthesized struct,
// __GoslaGlobals, heap-allocated at the start of main and published
// through the sa_std runtime globals cell "gosla.globals" (the
// documented surface sa_std provides in place of top-level mutable
// globals, sa_std/core/runtime/globals.sai). Every function that
// mentions a package-level variable fetches the struct pointer once
// at entry via __gosla_globals(); variable references become field
// accesses on it. Because SLA composite literals may only name types
// declared earlier in the file, the globals struct and accessor are
// emitted after every dependency unit, immediately before the main
// unit, whose own type declarations are hoisted ahead of them.
//
// Initialization follows Go semantics: units run in dependency
// post-order (the importer's order), within a unit variables run in
// dependency order with declaration order as the tiebreak, and init()
// functions run after the unit's variables in file/declaration order.
// Initializers and init bodies are inlined into main's prologue
// (A_prologue); an init() that contains a return statement is emitted
// as a synthesized function instead and called from the prologue, so
// ordering and effects are unchanged. A package-level initialization
// cycle - direct, or routed through a called function - is a
// compile-time refusal (GOSLA-INIT-CYCLE), never a runtime surprise.
//
// Deliberate boundaries, each probed against the toolchain:
//   - string package-level variables are refused (GOSLA-VAR-TYPE): a
//     Str field cannot be literal-initialized, the same Str surface
//     gap as struct fields in increment 2.
//   - taking the address of a package-level variable, and calling a
//     pointer-receiver method on a value-typed package-level
//     variable, are refused at the use site: &pointee.field parses
//     and checks but faults at runtime (probed, rc 139).

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// pkgVarNode is one package-level variable (one name of one spec).
type pkgVarNode struct {
	obj   *types.Var
	unit  *pkgUnit
	spec  *ast.ValueSpec
	idx   int    // index into spec.Names (and pairwise spec.Values)
	field string // __GoslaGlobals field name; "" for blank _
	typ   types.Type
	slaT  string // rendered SLA type (named nodes only)
	zero  string // rendered zero value (named nodes only)
	seq   int    // declaration sequence across all units
	deps  []*pkgVarNode
}

// initFunc is one init() function of a unit.
type initFunc struct {
	unit  *pkgUnit
	decl  *ast.FuncDecl
	obj   *types.Func
	synth string // synthesized function name when the body has a return; "" when inlined
}

// globalPlan is the whole-program plan for package-level state.
type globalPlan struct {
	vars       []*pkgVarNode // declaration order across units
	byObj      map[*types.Var]*pkgVarNode
	fields     map[*types.Var]string
	byUnit     map[*pkgUnit][]*pkgVarNode
	order      map[*pkgUnit][]*pkgVarNode // per-unit initialization order
	inits      map[*pkgUnit][]*initFunc
	synthNames map[*types.Func]string
}

// pkgVarFieldOf reports the __GoslaGlobals field for a types object,
// when the object is a supported package-level variable.
func (e *emitter) pkgVarFieldOf(obj types.Object) (string, bool) {
	if e.globals == nil || obj == nil {
		return "", false
	}
	v, ok := obj.(*types.Var)
	if !ok {
		return "", false
	}
	f, ok := e.globals.fields[v]
	return f, ok
}

// pkgVarPlace renders the storage place of a package-variable rooted
// access chain: x itself, x.f, x.f.g, pkg.X, pkg.X.f, ...
func (e *emitter) pkgVarPlace(x ast.Expr) (string, bool) {
	switch v := unparen(x).(type) {
	case *ast.Ident:
		if f, ok := e.pkgVarFieldOf(e.info.Uses[v]); ok {
			return "__g." + f, true
		}
	case *ast.SelectorExpr:
		if id, ok := unparen(v.X).(*ast.Ident); ok {
			if _, isPkg := e.info.Uses[id].(*types.PkgName); isPkg {
				if f, ok := e.pkgVarFieldOf(e.info.Uses[v.Sel]); ok {
					return "__g." + f, true
				}
				return "", false
			}
		}
		if p, ok := e.pkgVarPlace(v.X); ok {
			return p + "." + fieldName(v.Sel.Name), true
		}
	}
	return "", false
}

// pkgVarValue renders a read of the package variable stored in field:
// struct values are rebuilt field by field (a raw copy would move the
// stored value), everything else reads the field directly.
func (e *emitter) pkgVarValue(field string, t types.Type, pos token.Pos) (string, error) {
	if t != nil {
		if _, isStruct := t.Underlying().(*types.Struct); isStruct {
			return e.derefCopy("__g."+field, t, pos)
		}
	}
	return "__g." + field, nil
}

// globalZero renders the zero value of a package-level variable type
// for the __GoslaGlobals literal in main's prologue. It is stricter
// than zeroStructLit: composite zeros are spelled out recursively so
// the literal is complete, and types with no complete zero (string,
// chan, func, interface, structs with such fields) report false.
func (e *emitter) globalZero(t types.Type) (string, bool) {
	if isErrorType(t) {
		return "0 as ptr", true
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
			types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64,
			types.Float64, types.Float32:
			// gosla's numeric surface is i64-only; floats never reach
			// here because slaType refuses them first.
			return "0", true
		case types.Bool:
			return "false", true
		}
		return "", false
	case *types.Pointer:
		st, ok := e.slaType(t)
		if !ok {
			return "", false
		}
		return "0 as " + st, true
	case *types.Slice:
		if _, ok := e.slaType(t); !ok {
			return "", false
		}
		return "Vec::new()", true
	case *types.Map:
		if _, ok := e.slaType(t); !ok {
			return "", false
		}
		return "HashMap::new()", true
	case *types.Array:
		ez, ok := e.globalZero(u.Elem())
		if !ok {
			return "", false
		}
		parts := make([]string, u.Len())
		for i := range parts {
			parts[i] = ez
		}
		return "[" + strings.Join(parts, ", ") + "]", true
	case *types.Struct:
		named, ok := t.(*types.Named)
		if !ok || !e.isLocalPkg(named.Obj().Pkg()) {
			return "", false
		}
		parts := make([]string, u.NumFields())
		for i := 0; i < u.NumFields(); i++ {
			f := u.Field(i)
			fz, ok := e.globalZero(f.Type())
			if !ok {
				return "", false
			}
			parts[i] = fieldName(f.Name()) + ": " + fz
		}
		return e.typeName(named) + " { " + strings.Join(parts, ", ") + " }", true
	}
	return "", false
}

// funcHasReturn reports whether a function body contains a return
// statement outside any nested function literal.
func funcHasReturn(b *ast.BlockStmt) bool {
	found := false
	ast.Inspect(b, func(n ast.Node) bool {
		if n == nil || found {
			return !found
		}
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if _, ok := n.(*ast.ReturnStmt); ok {
			found = true
			return false
		}
		return true
	})
	return found
}

// collectGlobals builds the plan: variable registry with type and
// zero validation, per-unit initialization order with cycle refusal,
// and the init() inventory. units are in dependency post-order.
func collectGlobals(units []*pkgUnit, emitters map[*pkgUnit]*emitter) (*globalPlan, error) {
	p := &globalPlan{
		byObj:      map[*types.Var]*pkgVarNode{},
		fields:     map[*types.Var]string{},
		byUnit:     map[*pkgUnit][]*pkgVarNode{},
		order:      map[*pkgUnit][]*pkgVarNode{},
		inits:      map[*pkgUnit][]*initFunc{},
		synthNames: map[*types.Func]string{},
	}
	seq := 0
	for _, u := range units {
		e := emitters[u]
		for _, file := range u.files {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.GenDecl:
					if d.Tok != token.VAR {
						continue
					}
					for _, sp := range d.Specs {
						vs := sp.(*ast.ValueSpec)
						for i, name := range vs.Names {
							obj, _ := u.info.Defs[name].(*types.Var)
							if obj == nil {
								continue
							}
							n := &pkgVarNode{obj: obj, unit: u, spec: vs, idx: i, typ: obj.Type(), seq: seq}
							seq++
							p.vars = append(p.vars, n)
							p.byObj[obj] = n
							p.byUnit[u] = append(p.byUnit[u], n)
							if name.Name == "_" {
								continue
							}
							if err := p.validateVar(e, n); err != nil {
								return nil, err
							}
							n.field = e.mangle(obj)
							p.fields[obj] = n.field
						}
					}
				case *ast.FuncDecl:
					if d.Name.Name == "init" && d.Recv == nil {
						obj, _ := u.info.Defs[d.Name].(*types.Func)
						if obj == nil {
							continue
						}
						ini := &initFunc{unit: u, decl: d, obj: obj}
						if funcHasReturn(d.Body) {
							ini.synth = fmt.Sprintf("__gosla_init_%s_%d", u.pkg.Name(), len(p.synthNames))
							p.synthNames[obj] = ini.synth
						}
						p.inits[u] = append(p.inits[u], ini)
					}
				}
			}
		}
	}
	// Dependency edges, then per-unit topological order.
	funcIndex := indexFuncs(units)
	for _, n := range p.vars {
		if len(n.spec.Values) == 0 {
			continue
		}
		deps := map[*types.Var]bool{}
		w := &depWalker{plan: p, funcs: funcIndex, units: units, seen: map[*types.Func]bool{}, deps: deps}
		if len(n.spec.Values) == len(n.spec.Names) {
			w.walkExpr(n.spec.Values[n.idx], n.unit.info)
		} else {
			for _, v := range n.spec.Values {
				w.walkExpr(v, n.unit.info)
			}
		}
		for obj := range deps {
			if dn := p.byObj[obj]; dn != nil && dn != n {
				n.deps = append(n.deps, dn)
			}
		}
		sort.Slice(n.deps, func(i, j int) bool { return n.deps[i].seq < n.deps[j].seq })
	}
	for _, u := range units {
		ord, err := p.orderUnit(emitters[u], u)
		if err != nil {
			return nil, err
		}
		p.order[u] = ord
	}
	return p, nil
}

// validateVar checks one named package-level variable's type against
// the supported surface and pre-renders its SLA type and zero value.
func (p *globalPlan) validateVar(e *emitter, n *pkgVarNode) error {
	name := n.obj.Pkg().Name() + "." + n.obj.Name()
	if isStringType(n.typ) {
		return e.refuse(n.obj.Pos(), "GOSLA-VAR-TYPE: package-level variable %s has type string, which is not yet supported: a Str field of the globals struct cannot be literal-initialized (Str surface gap)", name)
	}
	st, ok := e.slaType(n.typ)
	if !ok {
		return e.refuse(n.obj.Pos(), "GOSLA-VAR-TYPE: package-level variable %s of type %s is not yet supported (no SLA mapping for its type)", name, n.typ)
	}
	n.slaT = st
	zero, ok := e.globalZero(n.typ)
	if !ok {
		return e.refuse(n.obj.Pos(), "GOSLA-VAR-TYPE: package-level variable %s of type %s is not yet supported (no complete zero value can be rendered for it)", name, n.typ)
	}
	n.zero = zero
	return nil
}

// indexFuncs maps every function and method declared in the program
// to its unit and declaration, for dependency walking through calls.
func indexFuncs(units []*pkgUnit) map[*types.Func]*ast.FuncDecl {
	m := map[*types.Func]*ast.FuncDecl{}
	for _, u := range units {
		for _, file := range u.files {
			for _, decl := range file.Decls {
				if fd, ok := decl.(*ast.FuncDecl); ok {
					if obj, _ := u.info.Defs[fd.Name].(*types.Func); obj != nil {
						m[obj] = fd
					}
				}
			}
		}
	}
	return m
}

// depWalker collects the package-level variables an expression
// depends on, following calls into program functions transitively.
type depWalker struct {
	plan  *globalPlan
	funcs map[*types.Func]*ast.FuncDecl
	units []*pkgUnit
	seen  map[*types.Func]bool
	deps  map[*types.Var]bool
}

func (w *depWalker) walkExpr(x ast.Expr, info *types.Info) {
	ast.Inspect(x, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		obj := info.Uses[id]
		if obj == nil {
			obj = info.Defs[id]
		}
		switch o := obj.(type) {
		case *types.Var:
			if _, reg := w.plan.byObj[o]; reg {
				w.deps[o] = true
			}
		case *types.Func:
			w.walkFunc(o, info)
		}
		return true
	})
}

func (w *depWalker) walkFunc(fn *types.Func, callerInfo *types.Info) {
	if w.seen[fn] {
		return
	}
	w.seen[fn] = true
	decl := w.funcs[fn]
	if decl == nil || decl.Body == nil {
		return
	}
	// The callee's identifiers resolve in its own unit's info; find
	// the owning unit by the function's package.
	info := callerInfo
	for _, u := range w.units {
		if u.pkg == fn.Pkg() {
			if _, ok := u.info.Defs[decl.Name]; ok {
				info = u.info
				break
			}
		}
	}
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		obj := info.Uses[id]
		if obj == nil {
			obj = info.Defs[id]
		}
		switch o := obj.(type) {
		case *types.Var:
			if _, reg := w.plan.byObj[o]; reg {
				w.deps[o] = true
			}
		case *types.Func:
			w.walkFunc(o, info)
		}
		return true
	})
}

// orderUnit topologically sorts one unit's variables: dependencies
// first, declaration order as tiebreak. A cycle is a named refusal
// carrying the dependency chain.
func (p *globalPlan) orderUnit(e *emitter, u *pkgUnit) ([]*pkgVarNode, error) {
	state := map[*pkgVarNode]int{} // 1 = on stack, 2 = done
	var stack []*pkgVarNode
	var out []*pkgVarNode
	var visit func(n *pkgVarNode) error
	visit = func(n *pkgVarNode) error {
		if state[n] == 2 {
			return nil
		}
		if state[n] == 1 {
			start := 0
			for i, s := range stack {
				if s == n {
					start = i
					break
				}
			}
			names := []string{}
			for _, s := range stack[start:] {
				names = append(names, s.obj.Pkg().Name()+"."+s.obj.Name())
			}
			names = append(names, n.obj.Pkg().Name()+"."+n.obj.Name())
			return e.refuse(n.obj.Pos(), "GOSLA-INIT-CYCLE: package-level initialization cycle: %s", strings.Join(names, " -> "))
		}
		state[n] = 1
		stack = append(stack, n)
		for _, d := range n.deps {
			if d.unit == u {
				if err := visit(d); err != nil {
					return err
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[n] = 2
		out = append(out, n)
		return nil
	}
	for _, n := range p.byUnit[u] {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// hasWork reports whether the plan needs a prologue at all.
func (p *globalPlan) hasWork() bool {
	if len(p.vars) > 0 {
		return true
	}
	for _, l := range p.inits {
		if len(l) > 0 {
			return true
		}
	}
	return false
}

// prelude renders the __GoslaGlobals struct and its accessor. It is
// emitted after all dependency units and the main unit's hoisted type
// declarations, so every field type is already declared.
func (p *globalPlan) prelude() string {
	var b strings.Builder
	b.WriteString("struct __GoslaGlobals {\n")
	for _, n := range p.vars {
		if n.field == "" {
			continue
		}
		fmt.Fprintf(&b, "    %s: %s,\n", n.field, n.slaT)
	}
	b.WriteString("}\n\n")
	b.WriteString("fn __gosla_globals() -> *__GoslaGlobals {\n")
	b.WriteString("    let v: u64 = 0;\n")
	b.WriteString("    let rc: i32 = sa_global_u64_get(STR_PTR(\"gosla.globals\"), STR_LEN(\"gosla.globals\"), &v);\n")
	b.WriteString("    return v as *__GoslaGlobals;\n")
	b.WriteString("}\n")
	return b.String()
}

// prologueHeader renders the allocation half of main's prologue: the
// zero-valued globals struct, published into the runtime cell.
func (p *globalPlan) prologueHeader() string {
	parts := []string{}
	for _, n := range p.vars {
		if n.field == "" {
			continue
		}
		parts = append(parts, n.field+": "+n.zero)
	}
	return "let __g = Box::into_raw(Box::new(__GoslaGlobals { " + strings.Join(parts, ", ") + " }));\n" +
		"let __grc: i32 = sa_global_u64_set(STR_PTR(\"gosla.globals\"), STR_LEN(\"gosla.globals\"), __g as u64);"
}

// emitVarInit emits one variable's initialization into the segment
// under construction on e (indent 0; the prologue injector re-indents
// when it splices the text into main).
func (e *emitter) emitVarInit(n *pkgVarNode, specTemps map[*ast.ValueSpec]string) error {
	spec := n.spec
	if len(spec.Values) == 0 {
		return nil
	}
	if len(spec.Values) == len(spec.Names) {
		rhs := spec.Values[n.idx]
		if n.field == "" {
			// Blank variable: evaluate for side effects, discard.
			v, err := e.expr(rhs)
			if err != nil {
				return err
			}
			e.line("let %s = %s;", e.tmp(), v)
			return nil
		}
		return e.bindPlace("__g."+n.field, rhs)
	}
	// One value shared by several names: a multi-result call. The
	// call is evaluated once, at the earliest name's slot.
	tmp, done := specTemps[spec]
	if !done {
		cv, err := e.expr(spec.Values[0])
		if err != nil {
			return err
		}
		tmp = e.tmp()
		e.line("let %s = %s;", tmp, cv)
		specTemps[spec] = tmp
	}
	if n.field == "" {
		return nil
	}
	ct := e.info.TypeOf(spec.Values[0])
	tup, _ := ct.Underlying().(*types.Tuple)
	if tup == nil || n.idx >= tup.Len() {
		return e.refuse(spec.Pos(), "GOSLA-VAR-INIT: shared initializer for %s does not produce a tuple", n.obj.Name())
	}
	resTypes := make([]types.Type, tup.Len())
	for i := range resTypes {
		resTypes[i] = tup.At(i).Type()
	}
	e.line("__g.%s = %s.%s;", n.field, tmp, resultFieldName(resTypes, n.idx))
	return nil
}

// emitSegment renders one unit's initialization segment: its
// variables in dependency order, then its init() functions in
// declaration order (bodies inlined, or a call for return-bearing
// inits). The emitter's output state is saved and restored.
func (e *emitter) emitSegment(u *pkgUnit, p *globalPlan, shared *int) (string, error) {
	if len(p.order[u]) == 0 && len(p.inits[u]) == 0 {
		return "", nil
	}
	savedSB, savedInd := e.sb, e.ind
	savedTmp, savedRes, savedRet := e.tmpShared, e.curResults, e.curRetStruct
	e.sb = strings.Builder{}
	e.ind = 0
	e.tmpShared = shared
	e.curResults = nil
	e.curRetStruct = ""
	specTemps := map[*ast.ValueSpec]string{}
	e.pushScope() // inlined init bodies may declare locals / channels
	var err error
	for _, n := range p.order[u] {
		if err = e.emitVarInit(n, specTemps); err != nil {
			break
		}
	}
	if err == nil {
		for _, ini := range p.inits[u] {
			if ini.synth != "" {
				e.line("%s();", ini.synth)
			} else if err = e.block(ini.decl.Body, false); err != nil {
				break
			}
		}
	}
	if err == nil {
		e.popScopeEmitCleanup()
	} else {
		e.scopes = e.scopes[:len(e.scopes)-1]
	}
	out := e.sb.String()
	e.sb, e.ind = savedSB, savedInd
	e.tmpShared, e.curResults, e.curRetStruct = savedTmp, savedRes, savedRet
	return out, err
}
