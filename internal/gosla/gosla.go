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
	fset                  *token.FileSet
	info                  *types.Info
	sb                    strings.Builder
	ind                   int
	useVec                bool
	useMap                bool
	useChan               bool
	useStr                bool            // Str surface used: emit sla_std/str.sla imports
	usePtr                bool            // pointer surface used: emit sa_std/core/ptr/ptr.sa import (G1/G6)
	useEnv                bool            // os/env surface used: emit sa_std/os/env.sai import (IO unlock)
	useFs                 bool            // io/file surface used: emit sa_std/io/file/fs.sai import (IO unlock)
	useIo                 bool            // io surface used: emit sa_std/io/io.sai import (IO unlock)
	useStringSai          bool            // string surface used: emit sa_std/string/string/string.sai import (Contains unlock)
	useVecPacked          bool            // bulk Vec<u8> append used: emit sa_std/vec_packed.sla import (scan-opt 49743)
	needDirEntry          bool            // synthesised __gosla_dir_entry struct used (ReadDir unlock)
	needDirEntryType      bool            // emit __gosla_dir_entry_type (DirEntry.Type, 52243)
	needDirEntryFill      bool            // emit __gosla_dir_entries_fill (ReadDir bulk fill, 56246)
	needFileInfo          bool            // synthesised __gosla_file_info struct used (Stat unlock)
	errVars               map[string]bool // locals holding a lowered (T, error) code (0 == nil)
	inMain                bool            // current function is main (os.Exit lowers to return)
	needArgs              bool            // emit __gosla_os_args (os.Args used)
	needHexVal            bool            // emit __gosla_hexval (JSON \u escapes)
	needStrContains       bool            // emit __gosla_str_contains
	needStrIndex          bool            // emit __gosla_str_index
	needStrIndexFrom      bool            // emit __gosla_str_index_from (Index(hay[pos:], n), low-wall 50710)
	needStrFromBytes      bool            // emit __gosla_str_from_bytes (string([]byte) bulk, low-wall 50710)
	needStrToLower        bool            // emit __gosla_str_to_lower
	needStrIndexMaybeFold bool            // emit __gosla_str_index_maybe_fold (52059)
	needStrLastByte       bool            // emit __gosla_str_last_byte (53159)
	needStrIndexByteRange bool            // emit __gosla_str_index_byte_range (57358)
	needIndexNul          bool            // emit __gosla_index_nul (57358)
	fusedIndexNul         map[*types.Func]bool // index/NUL helper idiom decls (57358)
	useOption             bool            // import sa_std/core/option.sa (Vec pop Option macro, 53159)
	needBytesContains     bool            // emit __gosla_bytes_contains
	needBytesIndexByte    bool            // emit __gosla_bytes_index_byte
	needPathBase          bool            // emit __gosla_path_base
	needI64Str            bool            // emit __gosla_i64_str
	needConcat            map[int]bool    // emit __gosla_str_concatN for flattened + chains (scan-opt 49743)
	needWriteConcat       map[int]bool    // emit __gosla_write_concatN for WriteString + chains (52726)
	needWriteSliceConcat  map[int]bool    // emit __gosla_write_slice_concatN for WriteString slice chains (53794)
	needWriteSlicePairs   bool            // emit __gosla_write_slice_pairs loop helper (54889)
	needWritePairsPrefix  bool            // emit __gosla_write_slice_pairs_prefix helper (56985)
	needWriteSlicePairsAt bool            // emit __gosla_write_slice_pairs_at helper (57358)
	needWriteNumPairs     bool            // emit __gosla_write_num_pairs helper (57880)
	strVars               map[string]bool // locals currently holding Str values (vs native String)
	strTargets            map[string]bool // locals that must hold Str from their first binding (pre-scan)
	loopContinue          []string        // one entry per loop; range loops carry an increment
	tmpSeq                int
	sourceNames           map[string]bool // reserve source identifiers when naming temporaries
	funcDecls             map[*types.Func]*ast.FuncDecl
	scopes                []goScope                   // goroutine/channel lifetime scopes (emit_chan.go)
	fnBase                int                         // scopes index where the current function starts
	fnRetStr              bool                        // current function's single result is string-typed (declared Str)
	readViews             map[types.Object]*readView  // ReadFile vars fused into borrowed Str views (51999)
	lowerViews            map[types.Object]*lowerView // ToLower vars fused into fold-index (52059)

	needScopedChanMem bool // explicit slot-cleanup dependency under a bare block
	bareBlockDepth    int  // SLA's macro-import inference does not walk bare blocks
}

func (e *emitter) refuse(pos token.Pos, format string, args ...any) *Refusal {
	return &Refusal{Pos: e.fset.Position(pos), Msg: fmt.Sprintf(format, args...)}
}

func (e *emitter) line(format string, args ...any) {
	e.sb.WriteString(strings.Repeat("    ", e.ind))
	e.sb.WriteString(fmt.Sprintf(format, args...))
	e.sb.WriteString("\n")
}

func (e *emitter) tmp() string {
	for {
		e.tmpSeq++
		name := fmt.Sprintf("__t%d", e.tmpSeq)
		if !e.sourceNames[name] {
			return name
		}
	}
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
	e := &emitter{
		fset: fset, info: info,
		sourceNames: make(map[string]bool),
		funcDecls:   make(map[*types.Func]*ast.FuncDecl),
	}
	for _, d := range file.Decls {
		if decl, ok := d.(*ast.FuncDecl); ok {
			if fn, ok := info.Defs[decl.Name].(*types.Func); ok {
				e.funcDecls[fn] = decl
			}
		}
	}
	e.fusedIndexNul = map[*types.Func]bool{}
	for fn, decl := range e.funcDecls {
		if e.isFusedIndexNulDecl(decl) {
			e.fusedIndexNul[fn] = true
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && strings.HasPrefix(id.Name, "__t") {
			e.sourceNames[id.Name] = true
		}
		return true
	})
	if err := e.refuseInterfaces(file); err != nil {
		return "", err
	}
	if err := e.checkHelperNameCollisions(); err != nil {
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
	// Synthesised IO helpers go after the user's functions (forward
	// references are proven: raw probe r7 calls a helper defined after
	// main). Their flags are set during emit, so they are known here.
	e.emitHelpers()
	hdr := "@import \"sa_std/io/print.sai\"\n@import \"sa_std/fmt.sai\"\n"
	if e.useEnv {
		hdr += "@import \"sa_std/os/env.sai\"\n"
	}
	if e.useFs {
		hdr += "@import \"sa_std/io/file/fs.sai\"\n"
		// Matching the Result<u64, i32> from sa_fs_read_file inside a
		// loop makes the .sla compiler emit RESULT_NEW_OK/ERR macro
		// expansions; without this import the build fails with
		// UndefinedMacro (r11 loop probe). Harmless when unused.
		hdr += "@import \"sa_std/core/result/result.sa\"\n"
	}
	if e.useIo {
		hdr += "@import \"sa_std/io/io.sai\"\n"
	}
	if e.useStringSai {
		hdr += "@import \"sa_std/string/string/string.sai\"\n"
	}
	if e.needDirEntry {
		// ReadDir unlock: fs.DirEntry lowers to this synthesised
		// struct (name + is_dir + raw kind); Name()/IsDir() are
		// intercepted at the call site. Declared in the header so
		// it precedes every user function.
		hdr += "\nstruct __gosla_dir_entry {\n    name: Str,\n    is_dir: bool,\n    kind: i64,\n}\n"
	}
	if e.needFileInfo {
		// Stat unlock: os.FileInfo lowers to this synthesised
		// struct; Name()/Size()/IsDir() are intercepted.
		hdr += "\nstruct __gosla_file_info {\n    name: Str,\n    size: i64,\n    is_dir: bool,\n}\n"
	}
	if e.useStr {
		// str.sla itself imports sa_std/string.sa, but the STR_PTR/STR_LEN
		// macros must also be in scope here (the canary imports both).
		hdr += "@import \"sa_std/string.sa\"\n@import \"sla_std/str.sla\"\n"
	}
	if e.useVec {
		hdr += "@import \"sa_std/vec.sa\"\n"
	}
	if e.useOption {
		hdr += "@import \"sa_std/core/option.sa\"\n"
	}
	if e.useVecPacked {
		hdr += "@import \"sa_std/vec_packed.sla\"\n"
	}
	if e.useMap {
		hdr += "@import \"sa_std/hashmap.sa\"\n@import \"sa_std/core/option.sa\"\n"
	}
	if e.usePtr {
		// G1/G6 (task 170, Muse DM 48204): ptr::null::<T>() for the
		// pointer zero value and PTR_ADDR for the address-of round-trip.
		hdr += "@import \"sa_std/core/ptr/ptr.sa\"\n"
	}
	if e.useChan {
		hdr += "@import \"sa_std/task.sai\"\n@import \"sa_std/thread.sa\"\n@import \"sa_std/core/result.sa\"\n"
	}
	if e.needScopedChanMem {
		hdr += "@import \"sa_std/mem.sa\"\n"
	}
	return hdr + "\n" + e.sb.String(), nil
}

// refuseInterfaces rejects any use of a Go interface type (any / interface{...})
// at the earliest occurrence. AGENTS.md rule 2: dynamic values belong to the
// SLA compiler and sla_std; the frontend does not rebuild dynamic-value
// lowering. sla_std currently has no dynamic-value surface, so every
// interface-typed position is a loud refusal naming the missing surface
// (registered as LANG-CANDIDATE-SLA-STD-DYN).
func (e *emitter) refuseInterfaces(file *ast.File) error {
	// Error results of recognised (T, error) calls lower to an i32 code
	// (IO unlock), never a dynamic value: exempt those idents.
	exempt := e.ioErrObjects(file)
	// ReadDir/Stat unlock: fs.DirEntry and os.FileInfo lower to
	// synthesised structs, never dynamic values: exempt expressions
	// of those types. filepath.Walk/WalkDir subtrees are exempt too:
	// the call itself refuses loudly in call() (closures cannot be
	// function arguments), and that specific message must surface
	// instead of the generic interface one for its callback params.
	walkNodes := map[ast.Node]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if e.isPkgSel(c.Fun, "filepath", "Walk") || e.isPkgSel(c.Fun, "filepath", "WalkDir") {
			ast.Inspect(c, func(m ast.Node) bool {
				if m != nil {
					walkNodes[m] = true
				}
				return true
			})
			return false
		}
		return true
	})
	var first ast.Expr
	for expr, tv := range e.info.Types {
		if tv.Type == nil {
			continue
		}
		if _, isIface := tv.Type.Underlying().(*types.Interface); !isIface {
			continue
		}
		if walkNodes[expr] || isDirEntryType(tv.Type) || isFileInfoType(tv.Type) {
			continue
		}
		if id, ok := expr.(*ast.Ident); ok {
			if obj := e.info.Uses[id]; obj != nil && exempt[obj] {
				continue
			}
			if obj := e.info.Defs[id]; obj != nil && exempt[obj] {
				continue
			}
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

// isDirEntryType reports whether t is io/fs.DirEntry (the interface
// os.ReadDir returns; lowered to __gosla_dir_entry). os.DirEntry is
// an alias, so unwrap aliases first.
func isDirEntryType(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Name() == "DirEntry" && obj.Pkg() != nil && obj.Pkg().Path() == "io/fs"
}

// isFileInfoType reports whether t is os.FileInfo (alias of
// io/fs.FileInfo; lowered to __gosla_file_info).
func isFileInfoType(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Name() == "FileInfo" && obj.Pkg() != nil &&
		(obj.Pkg().Path() == "io/fs" || obj.Pkg().Path() == "os")
}

// isFileModeType reports whether t is io/fs.FileMode (os.FileMode is
// an alias; DirEntry.Type lowers to its type bits in an i64, 52243).
func isFileModeType(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Name() == "FileMode" && obj.Pkg() != nil &&
		(obj.Pkg().Path() == "io/fs" || obj.Pkg().Path() == "os")
}

// slaType maps a Go type to its SLA annotation; ok=false when unmapped.
func (e *emitter) slaType(t types.Type) (string, bool) {
	if t == nil {
		return "", false
	}
	if isDirEntryType(t) {
		e.needDirEntry = true
		e.useStr = true
		return "__gosla_dir_entry", true
	}
	if isFileInfoType(t) {
		e.needFileInfo = true
		e.useStr = true
		return "__gosla_file_info", true
	}
	if isFileModeType(t) {
		return "i64", true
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
	case *types.Pointer:
		// Item 3: *T renders as *<T>. Needed to annotate the
		// temp a *m[k] target binds: SLA cannot infer a map's
		// value type through .get().copied().unwrap_or_default(),
		// so an unannotated pointer temp fails codegen.
		if et, ok := e.slaType(u.Elem()); ok {
			return "*" + et, true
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
	case *types.Array:
		if et, ok := e.slaType(u.Elem()); ok {
			return fmt.Sprintf("[%s; %d]", et, u.Len()), true
		}
	case *types.Struct:
		if named, ok := t.(*types.Named); ok {
			return named.Obj().Name(), true
		}
	}
	if named, ok := t.(*types.Named); ok {
		if _, isStruct := t.Underlying().(*types.Struct); isStruct {
			return named.Obj().Name(), true
		}
	}
	return "", false
}

func (e *emitter) isInt(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.Int
}

func (e *emitter) isString(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	// Untyped string constants count as strings: go/types reports a
	// string literal's type as UntypedString, not String, and a
	// literal-only concat ("foo" + "bar") would otherwise slip past
	// the Str conversion and emit a raw SLA string `+`.
	return ok && (b.Kind() == types.String || b.Kind() == types.UntypedString)
}

// yieldsStr reports whether a string-typed Go expression evaluates to a
// Str value (as opposed to a native SLA String). Concat and slicing yield
// Str; string-returning functions declare Str results; string struct
// fields are declared Str; []string elements are Str. Literals and
// unmarked locals are native String.
func (e *emitter) yieldsStr(x ast.Expr) bool {
	return e.yieldsStrScan(x, e.strVars)
}

func (e *emitter) yieldsStrScan(x ast.Expr, strNames map[string]bool) bool {
	t := e.info.TypeOf(x)
	if t == nil || !e.isString(t) {
		return false
	}
	switch ex := x.(type) {
	case *ast.BasicLit:
		return false
	case *ast.Ident:
		return strNames[ex.Name]
	case *ast.ParenExpr:
		return e.yieldsStrScan(ex.X, strNames)
	case *ast.BinaryExpr:
		return ex.Op == token.ADD
	case *ast.SliceExpr:
		return true
	case *ast.CallExpr:
		// Builtin conversions do not yield Str; user functions return Str.
		// string(x) DOES yield Str now (I3d converts it via str_from_*).
		if id, ok := ex.Fun.(*ast.Ident); ok {
			switch id.Name {
			case "len", "byte", "rune", "int", "int8", "int16", "int32",
				"int64", "uint", "uint8", "uint16", "uint32", "uint64", "append",
				"make", "delete", "cap", "copy", "panic", "print", "println":
				return false
			}
		}
		return true
	case *ast.SelectorExpr:
		return true
	case *ast.IndexExpr:
		// A string-typed index result can only come from a []string (or a
		// string-valued map); a string base yields i32 and never reaches
		// here as a string-typed expression.
		return true
	}
	return false
}

// strExpr emits a string-typed Go expression as a Str value. Values that
// already yield Str are passed through; literals use the struct literal at
// the literal site (F1: never build a Str via a helper param); other
// native-String values are wrapped via STR_PTR/STR_LEN (locals are fine,
// c1). Sets useStr.
//
// EXCEPTION — Vec elements: a Vec<Str> stores pointers to heap Str
// structs, and the lowering used to pass a variable-index element's
// pointer straight to a by-value callee, which freed it and dangled
// the element (constant indices happen to be copied first; variable
// ones were not — probe I/G/P + gp6.sa evidence: tmp_252 passed raw
// to str_equal, freed there, double-free on the next use). That
// lowering bug is FIXED at the plugin layer by D22
// (DEF-VECSTR-INDEX-COPY, sa_plugin_sla 4c4f58be): codegen now copies
// a direct index-expression argument at the by-value call boundary —
// verified by the D22 re-run (probes G/I/P green, cross-p6 8/20 =
// Go oracle; WAVE2-STR-D22-RERUN-170.md). The field-by-field copy
// here is nevertheless RETAINED: strExpr is position-blind, and the
// same copy also protects return expressions (a move out of the Vec
// element, which no call-boundary fix covers) and aliased flows, so
// dropping it wholesale would remove protection from those positions.
// As-is the copy is redundant-but-harmless for direct call args
// (D22 copies the copy). Known shape outside D22 coverage: the
// let-bound alias form (probe W8) still double-frees; the emitter
// never emits it.
func (e *emitter) strExpr(x ast.Expr) (string, error) {
	e.useStr = true
	if e.yieldsStr(x) {
		if ix, ok := x.(*ast.IndexExpr); ok {
			if bt := e.info.TypeOf(ix.X); bt != nil {
				if _, isSlice := bt.Underlying().(*types.Slice); isSlice {
					xv, err := e.expr(x)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("Str { ptr: %s.ptr, len: %s.len }", xv, xv), nil
				}
			}
		}
		return e.expr(x)
	}
	if lit, ok := x.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		return fmt.Sprintf("Str { ptr: STR_PTR(%s) as u64, len: STR_LEN(%s) }", lit.Value, lit.Value), nil
	}
	v, err := e.expr(x)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Str { ptr: STR_PTR(%s) as u64, len: STR_LEN(%s) }", v, v), nil
}

// lenText emits len(x) for any type. String values that hold Str use
// str_len (u64 -> i64); native Strings and all other types use native len.
// The Str path goes through strExpr (not e.expr) so a Vec element is
// copied before the call — str_len frees its by-value argument.
func (e *emitter) lenText(x ast.Expr) (string, error) {
	if e.isString(e.info.TypeOf(x)) && e.yieldsStr(x) {
		e.useStr = true
		v, err := e.strExpr(x)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("str_len(%s) as i64", v), nil
	}
	v, err := e.expr(x)
	if err != nil {
		return "", err
	}
	return "len(" + v + ")", nil
}

// slaStringLiteralOK reports whether a rendered string literal
// uses only escapes SLA shares with Go (\n \r \t \\ \" \').
// \xNN, \uNNNN, \UNNNNNNNN and octal escapes mistranslate in SLA
// literals (50710 probes: "\x00" len 3, "\xff" InvalidUtf8).
func slaStringLiteralOK(lit string) bool {
	for i := 0; i+1 < len(lit); i++ {
		if lit[i] != '\\' {
			continue
		}
		switch lit[i+1] {
		case 'n', 'r', 't', '\\', '"', '\'':
			i++
		default:
			return false
		}
	}
	return true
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
		lit := fmt.Sprintf("%q", constant.StringVal(v))
		if !slaStringLiteralOK(lit) {
			return "", false
		}
		return lit, true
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
	case token.TYPE:
		for _, spec := range d.Specs {
			ts := spec.(*ast.TypeSpec)
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				return e.refuse(ts.Pos(), "only struct type declarations are supported (%q)", ts.Name.Name)
			}
			e.line("struct %s {", ts.Name.Name)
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
	if fn.Recv != nil {
		return e.refuse(fn.Pos(), "methods not yet supported")
	}
	name := fn.Name.Name
	if obj, ok := e.info.Defs[fn.Name].(*types.Func); ok && e.fusedIndexNul[obj] {
		var params []string
		var args []string
		for _, field := range fn.Type.Params.List {
			pt, _ := e.slaType(e.info.TypeOf(field.Type))
			for _, n := range field.Names {
				params = append(params, n.Name+": "+pt)
				args = append(args, n.Name)
			}
		}
		e.useStringSai = true
		e.needIndexNul = true
		e.line("fn %s(%s) -> i64 {", name, strings.Join(params, ", "))
		e.ind++
		e.line("return __gosla_index_nul(%s);", strings.Join(args, ", "))
		e.ind--
		e.line("}")
		e.sb.WriteString("\n")
		return nil
	}
	// Str bookkeeping is per-function: fresh maps each time, so a Str local
	// in one function never leaks into the next.
	e.strVars = map[string]bool{}
	e.strTargets = map[string]bool{}
	// Error-code bookkeeping is per-function too, as is the main flag.
	e.errVars = map[string]bool{}
	e.inMain = name == "main"
	var params []string
	if fn.Type.Params != nil {
		for _, field := range fn.Type.Params.List {
			pt, ok := e.slaType(e.info.TypeOf(field.Type))
			if !ok {
				return e.refuse(field.Pos(), "unsupported param type (func %q)", name)
			}
			for _, n := range field.Names {
				params = append(params, n.Name+": "+pt)
				// String params are declared Str (slaType), so they
				// already hold Str values.
				if e.isString(e.info.TypeOf(field.Type)) {
					e.strVars[n.Name] = true
				}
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
	// Pre-scan: names that must hold Str from their first binding. Without
	// this, `s := ""` would bind a native String and a later `s += "ab"`
	// would change the variable's type mid-function.
	if fn.Body != nil {
		e.strTargets = e.scanStrTargets(fn.Body)
		e.readViews = e.scanReadViews(fn.Body)
		e.lowerViews = e.scanLowerViews(fn.Body)
	}
	// I2 (G4): a string result is declared Str, so return expressions
	// are converted via strExpr in the ReturnStmt case below.
	prevRetStr := e.fnRetStr
	e.fnRetStr = results == 1 && e.isString(e.info.TypeOf(fn.Type.Results.List[0].Type))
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
	e.fnRetStr = prevRetStr
	if isMain && (fn.Body == nil || !e.stmtEndsWithReturn(fn.Body)) {
		e.line("return 0;")
	}
	e.ind--
	e.line("}")
	e.sb.WriteString("\n")
	return nil
}

func (e *emitter) openBareBlock() {
	e.line("{")
	e.ind++
	e.bareBlockDepth++
}

func (e *emitter) closeBareBlock() {
	e.bareBlockDepth--
	e.ind--
	e.line("}")
}

func (e *emitter) block(b *ast.BlockStmt, scoped bool) error {
	if scoped {
		e.openBareBlock()
		e.pushScope()
	}
	for _, s := range b.List {
		if err := e.stmt(s); err != nil {
			return err
		}
		// IO unlock: statements after an unconditional return (or an
		// os.Exit, which lowers to one) in the same block are dead.
		// Emitting them starts a basic block with no terminator and
		// the .sa codegen rejects it (FallthroughForbidden, r9
		// dead-code probe), so they are not emitted. Dropping dead
		// code preserves Go semantics in the admitted subset (no
		// defer/goto can reach it).
		if e.stmtEndsWithReturn(s) {
			break
		}
	}
	if scoped {
		e.popScopeEmitCleanup()
		e.closeBareBlock()
	}
	return nil
}

// scanStrTargets walks a function body collecting names that must hold Str
// values from their first binding: string += targets, and names assigned an
// expression that already yields Str (concat, slice, string-returning call,
// string field, []string element, or an alias of such a name). Fixed point:
// `t := a` where a is a target makes t a target too. Names outside the
// set stay native String, so demos that never touch the Str surface
// (01_hello, 16_string, 30_printf) emit byte-identical output.
func (e *emitter) scanStrTargets(body *ast.BlockStmt) map[string]bool {
	targets := map[string]bool{}
	changed := true
	for changed {
		changed = false
		mark := func(name string) {
			if name != "" && name != "_" && !targets[name] {
				targets[name] = true
				changed = true
			}
		}
		ast.Inspect(body, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			if len(as.Lhs) != 1 || len(as.Rhs) != 1 {
				return true
			}
			id, ok := as.Lhs[0].(*ast.Ident)
			if !ok {
				return true
			}
			if as.Tok == token.ADD_ASSIGN && e.isString(e.info.TypeOf(as.Lhs[0])) {
				mark(id.Name)
				return true
			}
			if as.Tok == token.DEFINE || as.Tok == token.ASSIGN {
				if e.yieldsStrScan(as.Rhs[0], targets) {
					mark(id.Name)
				}
			}
			return true
		})
		ast.Inspect(body, func(n ast.Node) bool {
			ds, ok := n.(*ast.DeclStmt)
			if !ok {
				return true
			}
			gd, ok := ds.Decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				return true
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if i < len(vs.Values) && e.yieldsStrScan(vs.Values[i], targets) {
						mark(name.Name)
					}
				}
			}
			return true
		})
	}
	return targets
}
