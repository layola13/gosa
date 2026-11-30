// Package gosla transpiles a single-file Go program (package main) to SLA text.
// Scope grows by demo-gated increments; anything outside scope is a positioned
// Refusal — never a silent approximation.
package gosla

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
)

// Refusal is a positioned, loud rejection of an unsupported Go shape.
type Refusal struct {
	Pos token.Position
	Msg string
}

func (r *Refusal) Error() string { return fmt.Sprintf("%s: gosla: %s", r.Pos, r.Msg) }

type emitter struct {
	fset      *token.FileSet
	info      *types.Info
	sb        strings.Builder
	ind       int
	useVec    bool
	useMap    bool
	useChan   bool
	rangeIncr []string // increment lines for enclosing range loops (continue support)
	tmpSeq    int
	scopes    []goScope // goroutine/channel lifetime scopes (emit_chan.go)
	fnBase    int       // scopes index where the current function starts
	loopDepth int

	// Multi-package mode (TranspileDir). When multi is false every gate-0
	// behaviour below is inert and the single-file path is byte-identical.
	multi        bool
	mainPkg      *types.Package          // the module's main package (prefix "")
	localPkgs    map[*types.Package]bool // packages actually emitted into the splice
	curResults   []types.Type            // result types of the function being emitted
	curRetStruct string                  // generated result struct name, "" when <= 1 result
	retDecls     []string                // generated result struct declarations (unit prelude)
	useErrors    bool                    // an errors.New / Error() mapping was emitted (needs the Str->bytes import)

	// Package-level state (gate 0 increment 3, multi mode only):
	// globals is the whole-program plan; initSynth overrides the
	// emitted name of return-bearing init() functions; fnNeedsGlobals
	// is set per function by analyzeFunc when the body mentions a
	// package-level variable; prologueText is main's initialization
	// prologue (set on the main unit's emitter only); tmpShared, when
	// set, is the temp counter shared between main's prologue
	// segments and main's own body so generated names never collide.
	globals        *globalPlan
	initSynth      map[*types.Func]string
	fnNeedsGlobals bool
	prologueText   string
	tmpShared      *int

	// Per-function state (multi mode only), computed by analyzeFunc.
	hoist     []hoistLine             // statement lines to emit before the next e.line call
	addrVars  map[types.Object]bool   // locals stored as *T (address-taken storage model)
	addrStore map[types.Object]string // storage name for addrVars whose Go name holds the value (params/receiver)
	litStr    map[types.Object]bool   // string locals whose every definition is a string literal
	strVec    map[types.Object]bool   // string locals holding a go_errors_error_string Vec<u8>
	curParams map[types.Object]bool   // params + receiver of the function being emitted
}

// hoistLine is one pending statement line, emitted at a relative indent.
type hoistLine struct {
	rel  int
	text string
}

// isLocalPkg reports whether pkg's symbols are present in the splice.
// Symbols from any other package (e.g. the standard library, which is only
// type-checked through compiled archives) must be refused, never emitted
// as dangling references.
func (e *emitter) isLocalPkg(pkg *types.Package) bool {
	return pkg != nil && e.localPkgs[pkg]
}

func (e *emitter) refuse(pos token.Pos, format string, args ...any) *Refusal {
	return &Refusal{Pos: e.fset.Position(pos), Msg: fmt.Sprintf(format, args...)}
}

func (e *emitter) line(format string, args ...any) {
	e.flushHoist()
	e.rawLine(fmt.Sprintf(format, args...))
}

func (e *emitter) rawLine(s string) {
	e.sb.WriteString(strings.Repeat("    ", e.ind))
	e.sb.WriteString(s)
	e.sb.WriteString("\n")
}

// flushHoist emits statement lines that expression emission deferred
// (the errors.New Str->Vec<u8> bridge is a statement block, but it is
// produced while evaluating an expression). Hoisted lines always belong
// to the statement whose line is about to be written, so e.line flushes
// them first. flushHoist itself writes raw lines, never via e.line.
func (e *emitter) flushHoist() {
	if len(e.hoist) == 0 {
		return
	}
	pending := e.hoist
	e.hoist = nil
	for _, h := range pending {
		e.sb.WriteString(strings.Repeat("    ", e.ind+h.rel))
		e.sb.WriteString(h.text)
		e.sb.WriteString("\n")
	}
}

func (e *emitter) hoistLine(rel int, format string, args ...any) {
	e.hoist = append(e.hoist, hoistLine{rel: rel, text: fmt.Sprintf(format, args...)})
}

func (e *emitter) tmp() string {
	if e.tmpShared != nil {
		*e.tmpShared++
		return fmt.Sprintf("__t%d", *e.tmpShared)
	}
	e.tmpSeq++
	return fmt.Sprintf("__t%d", e.tmpSeq)
}

// Transpile reads a .go file and returns SLA source text.
func Transpile(path string) (string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return "", err
	}
	if file.Name.Name != "main" {
		return "", &Refusal{Pos: fset.Position(file.Name.Pos()), Msg: "only package main is supported"}
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: importer.Default()}
	if _, err := conf.Check("main", fset, []*ast.File{file}, info); err != nil {
		return "", &Refusal{Pos: fset.Position(file.Pos()), Msg: "go/types: " + err.Error()}
	}
	e := &emitter{fset: fset, info: info}
	if err := e.refuseInterfaces(); err != nil {
		return "", err
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if err := e.funcDecl(d); err != nil {
				return "", err
			}
		case *ast.GenDecl:
			if err := e.genDecl(d); err != nil {
				return "", err
			}
		default:
			return "", e.refuse(decl.Pos(), "unsupported declaration %T", decl)
		}
	}
	hdr := "@import \"sa_std/io/print.sai\"\n@import \"sa_std/fmt.sai\"\n"
	if e.useVec {
		hdr += "@import \"sa_std/vec.sa\"\n"
	}
	if e.useMap {
		hdr += "@import \"sa_std/hashmap.sa\"\n@import \"sa_std/core/option.sa\"\n"
	}
	if e.useChan {
		hdr += "@import \"sa_std/task.sai\"\n@import \"sa_std/thread.sa\"\n@import \"sa_std/core/result.sa\"\n"
	}
	return hdr + "\n" + e.sb.String(), nil
}

// refuseInterfaces rejects any use of a Go interface type (any / interface{...})
// at the earliest occurrence. AGENTS.md rule 2: dynamic values belong to the
// SLA compiler and sla_std; the frontend does not rebuild dynamic-value
// lowering. sla_std currently has no dynamic-value surface, so every
// interface-typed position is a loud refusal naming the missing surface
// (registered as LANG-CANDIDATE-SLA-STD-DYN).
func (e *emitter) refuseInterfaces() error {
	var first ast.Expr
	for expr, tv := range e.info.Types {
		if tv.Type == nil {
			continue
		}
		if _, isIface := tv.Type.Underlying().(*types.Interface); !isIface {
			continue
		}
		// Gate 0 (multi-package mode only): the builtin error type is
		// exempt — it maps to the gostd GosError ptr convention (see
		// DESIGN.md section 3). Named interfaces and any stay refused.
		if e.multi && isErrorType(tv.Type) {
			continue
		}
		if first == nil || expr.Pos() < first.Pos() {
			first = expr
		}
	}
	if first == nil {
		return nil
	}
	return e.refuse(first.Pos(), "interface/any: no dynamic-value surface in sla_std yet (frontend does not rebuild dynamic-value lowering; see LANG-CANDIDATE-SLA-STD-DYN)")
}

// isErrorType reports whether t is exactly the builtin error type.
func isErrorType(t types.Type) bool {
	return t == types.Universe.Lookup("error").Type()
}

// prefixOf returns the SLA name prefix for symbols of pkg in multi-package
// mode: "" for the main package (and whenever multi is off), else "<pkg>_".
func (e *emitter) prefixOf(pkg *types.Package) string {
	if !e.multi || pkg == nil || pkg == e.mainPkg {
		return ""
	}
	return pkg.Name() + "_"
}

// mangle maps a package-level object to its SLA name in the splice.
func (e *emitter) mangle(obj types.Object) string {
	return e.prefixOf(obj.Pkg()) + obj.Name()
}

// typeName maps a named type to its SLA name (package-prefixed when the
// type lives in a non-main local package).
func (e *emitter) typeName(named *types.Named) string {
	return e.mangle(named.Obj())
}

// methodName maps a method (a *types.Func with a receiver) to its SLA free
// function name: <pfx><RecvType>_<Method>.
func (e *emitter) methodName(fn *types.Func) string {
	sig := fn.Type().(*types.Signature)
	recv := sig.Recv().Type()
	if ptr, ok := recv.(*types.Pointer); ok {
		recv = ptr.Elem()
	}
	named := recv.(*types.Named)
	return e.prefixOf(fn.Pkg()) + named.Obj().Name() + "_" + fn.Name()
}

// resultFieldName names field i of a generated result struct: error-typed
// results are "err" (then err1, ...), all others are r<position>.
func resultFieldName(res []types.Type, i int) string {
	if isErrorType(res[i]) {
		n := 0
		for j := 0; j < i; j++ {
			if isErrorType(res[j]) {
				n++
			}
		}
		if n == 0 {
			return "err"
		}
		return fmt.Sprintf("err%d", n)
	}
	return fmt.Sprintf("r%d", i)
}

// slaType maps a Go type to its SLA annotation; ok=false when unmapped.
func (e *emitter) slaType(t types.Type) (string, bool) {
	if t == nil {
		return "", false
	}
	if isErrorType(t) {
		// gostd convention: an error value is a GosError ptr; nil == 0 as ptr.
		return "ptr", true
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Int:
			return "i64", true
		case types.Bool:
			return "bool", true
		case types.String:
			return "Str", true
		}
	case *types.Slice:
		if et, ok := e.slaType(u.Elem()); ok {
			e.useVec = true
			return "Vec<" + et + ">", true
		}
	case *types.Map:
		kt, kok := e.slaType(u.Key())
		vt, vok := e.slaType(u.Elem())
		if kok && vok {
			e.useMap = true
			return "HashMap<" + kt + ", " + vt + ">", true
		}
	case *types.Chan:
		if et, ok := e.slaType(u.Elem()); ok {
			e.useChan = true
			return "Chan<" + et + ">", true
		}
	case *types.Pointer:
		// Gate 0 increment 2 (multi mode only): pointers to local named
		// struct types map to SLA raw pointers (*T, Box-backed). Pointers
		// to anything else have no surface yet.
		if e.multi {
			if named, ok := u.Elem().(*types.Named); ok {
				if _, isStruct := named.Underlying().(*types.Struct); isStruct && e.isLocalPkg(named.Obj().Pkg()) {
					return "*" + e.typeName(named), true
				}
			}
		}
	case *types.Array:
		if et, ok := e.slaType(u.Elem()); ok {
			return fmt.Sprintf("[%s; %d]", et, u.Len()), true
		}
	case *types.Struct:
		if named, ok := t.(*types.Named); ok {
			if e.multi && !e.isLocalPkg(named.Obj().Pkg()) {
				return "", false
			}
			return e.typeName(named), true
		}
	}
	if named, ok := t.(*types.Named); ok {
		if _, isStruct := t.Underlying().(*types.Struct); isStruct {
			if e.multi && !e.isLocalPkg(named.Obj().Pkg()) {
				return "", false
			}
			return e.typeName(named), true
		}
	}
	return "", false
}

func (e *emitter) isInt(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.Int
}

func (e *emitter) isString(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.String
}

// constLiteral folds a *types.Const reference to its SLA literal text.
func constLiteral(obj types.Object) (string, bool) {
	c, ok := obj.(*types.Const)
	if !ok {
		return "", false
	}
	v := c.Val()
	switch v.Kind() {
	case constant.Int:
		return v.ExactString(), true
	case constant.Bool:
		return fmt.Sprintf("%v", constant.BoolVal(v)), true
	case constant.String:
		return fmt.Sprintf("%q", constant.StringVal(v)), true
	}
	return "", false
}

// fieldName maps a Go struct field name to SLA form (first rune lower-cased).
func fieldName(goName string) string {
	if goName == "" {
		return goName
	}
	r := []rune(goName)
	if r[0] >= 'A' && r[0] <= 'Z' {
		r[0] += 'a' - 'A'
	}
	return string(r)
}

func (e *emitter) genDecl(d *ast.GenDecl) error {
	switch d.Tok {
	case token.IMPORT:
		return nil
	case token.CONST:
		return nil // constants fold at use sites via go/types
	case token.VAR:
		if e.multi {
			// Package-level variables are collected into the
			// globals plan and initialized in main's prologue
			// (gate 0 increment 3); nothing is emitted here.
			return nil
		}
		return e.refuse(d.Pos(), "top-level %s declarations not yet supported", d.Tok)
	case token.TYPE:
		for _, spec := range d.Specs {
			ts := spec.(*ast.TypeSpec)
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				return e.refuse(ts.Pos(), "only struct type declarations are supported (%q)", ts.Name.Name)
			}
			declName := ts.Name.Name
			if e.multi {
				if obj, ok := e.info.Defs[ts.Name].(*types.TypeName); ok {
					declName = e.typeName(obj.Type().(*types.Named))
				}
			}
			e.line("struct %s {", declName)
			e.ind++
			for _, f := range st.Fields.List {
				ft, okk := e.slaType(e.info.TypeOf(f.Type))
				if !okk {
					return e.refuse(f.Pos(), "unsupported struct field type (%q)", ts.Name.Name)
				}
				for _, n := range f.Names {
					e.line("%s: %s,", fieldName(n.Name), ft)
				}
			}
			e.ind--
			e.line("}")
			e.sb.WriteString("\n")
		}
		return nil
	default:
		return e.refuse(d.Pos(), "top-level %s declarations not yet supported", d.Tok)
	}
}

func (e *emitter) funcDecl(fn *ast.FuncDecl) error {
	if e.multi {
		return e.funcDeclMulti(fn)
	}
	if fn.Recv != nil {
		return e.refuse(fn.Pos(), "methods not yet supported")
	}
	name := fn.Name.Name
	var params []string
	if fn.Type.Params != nil {
		for _, field := range fn.Type.Params.List {
			pt, ok := e.slaType(e.info.TypeOf(field.Type))
			if !ok {
				return e.refuse(field.Pos(), "unsupported param type (func %q)", name)
			}
			for _, n := range field.Names {
				params = append(params, n.Name+": "+pt)
			}
		}
	}
	results := 0
	ret := "void"
	if fn.Type.Results != nil {
		results = fn.Type.Results.NumFields()
		if results > 1 {
			return e.refuse(fn.Type.Results.Pos(), "multiple results not yet supported (func %q)", name)
		}
		if results == 1 {
			rt, ok := e.slaType(e.info.TypeOf(fn.Type.Results.List[0].Type))
			if !ok {
				return e.refuse(fn.Type.Results.Pos(), "unsupported result type (func %q)", name)
			}
			ret = rt
		}
	}
	isMain := name == "main"
	if isMain {
		if len(params) > 0 || results > 0 {
			return e.refuse(fn.Pos(), "main must have no params or results")
		}
		ret = "i32"
	}
	e.line("fn %s(%s) -> %s {", name, strings.Join(params, ", "), ret)
	e.ind++
	e.fnBase = len(e.scopes)
	e.pushScope()
	if fn.Body != nil {
		if err := e.block(fn.Body, false); err != nil {
			return err
		}
	}
	e.popScopeEmitCleanup()
	if isMain {
		e.line("return 0;")
	}
	e.ind--
	e.line("}")
	e.sb.WriteString("\n")
	return nil
}

// funcDeclMulti emits a function or method in multi-package mode (gate 0):
// value-receiver methods become prefixed free functions, and functions with
// more than one result return a generated result struct (gostd convention).
func (e *emitter) funcDeclMulti(fn *ast.FuncDecl) error {
	obj, ok := e.info.Defs[fn.Name].(*types.Func)
	if !ok {
		return e.refuse(fn.Pos(), "function %q has no type information", fn.Name.Name)
	}
	sig := obj.Type().(*types.Signature)
	name := e.mangle(obj)
	if s, ok := e.initSynth[obj]; ok {
		// Return-bearing init(): emitted under a synthesized name
		// and called from main's prologue (gate 0 increment 3).
		name = s
	}
	var params []string

	if recv := sig.Recv(); recv != nil {
		recvName := recv.Name()
		if recvName == "" {
			recvName = "recv"
		}
		if ptr, isPtr := recv.Type().(*types.Pointer); isPtr {
			// Gate 0 increment 2: pointer receivers map to *T params.
			named, ok := ptr.Elem().(*types.Named)
			if !ok {
				return e.refuse(fn.Pos(), "pointer receiver on a non-named type not yet supported")
			}
			params = append(params, recvName+": *"+e.typeName(named))
		} else if named, ok := recv.Type().(*types.Named); ok {
			params = append(params, recvName+": "+e.typeName(named))
		} else {
			return e.refuse(fn.Pos(), "methods on non-named receiver types not yet supported")
		}
		name = e.methodName(obj)
	}

	for i := 0; i < sig.Params().Len(); i++ {
		p := sig.Params().At(i)
		pt, ok := e.slaType(p.Type())
		if !ok {
			return e.refuse(fn.Pos(), "unsupported param type (func %q)", fn.Name.Name)
		}
		pname := p.Name()
		if pname == "" {
			pname = fmt.Sprintf("arg%d", i)
		}
		params = append(params, pname+": "+pt)
	}

	res := sig.Results()
	e.curResults = nil
	e.curRetStruct = ""
	for i := 0; i < res.Len(); i++ {
		e.curResults = append(e.curResults, res.At(i).Type())
	}
	ret := "void"
	switch {
	case res.Len() == 1:
		rt, ok := e.slaType(res.At(0).Type())
		if !ok {
			return e.refuse(fn.Type.Results.Pos(), "unsupported result type (func %q)", fn.Name.Name)
		}
		ret = rt
	case res.Len() > 1:
		fields := make([]string, res.Len())
		for i := 0; i < res.Len(); i++ {
			rt, ok := e.slaType(res.At(i).Type())
			if !ok {
				return e.refuse(fn.Type.Results.Pos(), "unsupported result type (func %q)", fn.Name.Name)
			}
			fields[i] = resultFieldName(e.curResults, i) + ": " + rt
		}
		e.curRetStruct = "__ret_" + name
		decl := "struct " + e.curRetStruct + " {\n"
		for _, f := range fields {
			decl += "    " + f + ",\n"
		}
		decl += "}\n"
		e.retDecls = append(e.retDecls, decl)
		ret = e.curRetStruct
	}

	isMain := fn.Name.Name == "main" && obj.Pkg() == e.mainPkg
	if isMain {
		if len(params) > 0 || res.Len() > 0 {
			return e.refuse(fn.Pos(), "main must have no params or results")
		}
		ret = "i32"
		e.curResults = nil
		e.curRetStruct = ""
	}
	e.line("fn %s(%s) -> %s {", name, strings.Join(params, ", "), ret)
	e.ind++
	e.fnBase = len(e.scopes)
	e.pushScope()
	e.analyzeFunc(fn, sig)
	// Address-taken params/receiver are re-stored as Box pointers under a
	// fresh name at the top of the body (see DESIGN gate 0 increment 2).
	if r := sig.Recv(); r != nil {
		if store, ok := e.addrStore[r]; ok {
			e.line("let %s = Box::into_raw(Box::new(%s));", store, r.Name())
		}
	}
	for i := 0; i < sig.Params().Len(); i++ {
		p := sig.Params().At(i)
		if store, ok := e.addrStore[p]; ok {
			e.line("let %s = Box::into_raw(Box::new(%s));", store, p.Name())
		}
	}
	if isMain && e.prologueText != "" {
		// Package-level initialization (F2 verdict A_prologue):
		// allocate the globals struct, then run every unit's
		// variable initializers and init() functions in dependency
		// order, before main's own body.
		for _, ln := range strings.Split(strings.TrimRight(e.prologueText, "\n"), "\n") {
			e.rawLine(ln)
		}
	} else if e.fnNeedsGlobals {
		e.line("let __g = __gosla_globals();")
	}
	if fn.Body != nil {
		if err := e.block(fn.Body, false); err != nil {
			return err
		}
	}
	e.popScopeEmitCleanup()
	if isMain {
		e.line("return 0;")
	}
	e.ind--
	e.line("}")
	e.sb.WriteString("\n")
	e.curResults = nil
	e.curRetStruct = ""
	return nil
}

func (e *emitter) block(b *ast.BlockStmt, scoped bool) error {
	if scoped {
		e.line("{")
		e.ind++
		e.pushScope()
	}
	for _, s := range b.List {
		if err := e.stmt(s); err != nil {
			return err
		}
	}
	if scoped {
		e.popScopeEmitCleanup()
		e.ind--
		e.line("}")
	}
	return nil
}
