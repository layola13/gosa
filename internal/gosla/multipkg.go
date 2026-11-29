package gosla

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
)

// pkgUnit is one type-checked package of the module being transpiled.
type pkgUnit struct {
	path  string
	dir   string
	files []*ast.File
	info  *types.Info
	pkg   *types.Package
}

// srcImporter is a source-level types.Importer for the packages of one
// module; anything outside the module falls back to the default importer
// (standard library archives, used for type checking only — the emitter
// still refuses standard library calls it has no mapping for).
type srcImporter struct {
	fset     *token.FileSet
	modRoot  string
	modPath  string
	units    map[string]*pkgUnit
	order    []*pkgUnit // completion order: dependencies before dependents
	inflight map[string]bool
}

func (imp *srcImporter) Import(path string) (*types.Package, error) {
	if u, ok := imp.units[path]; ok {
		return u.pkg, nil
	}
	if path != imp.modPath && !strings.HasPrefix(path, imp.modPath+"/") {
		return importer.Default().Import(path)
	}
	if imp.inflight[path] {
		return nil, fmt.Errorf("import cycle through %q", path)
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(path, imp.modPath), "/")
	dir := imp.modRoot
	if rel != "" {
		dir = filepath.Join(imp.modRoot, filepath.FromSlash(rel))
	}
	imp.inflight[path] = true
	defer delete(imp.inflight, path)
	files, err := parsePackageDir(imp.fset, dir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no Go files in %s", dir)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: imp}
	pkg, err := conf.Check(path, imp.fset, files, info)
	if err != nil {
		return nil, err
	}
	u := &pkgUnit{path: path, dir: dir, files: files, info: info, pkg: pkg}
	imp.units[path] = u
	imp.order = append(imp.order, u)
	return pkg, nil
}

func parsePackageDir(fset *token.FileSet, dir string) ([]*ast.File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// TranspileDir transpiles a whole Go module (gate 0): the main package at
// the module root plus every local package it transitively imports,
// spliced into one SLA source in dependency order. Symbols of non-main
// packages are prefixed "<pkg>_" in the flat splice namespace.
func TranspileDir(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	modPath, err := readModulePath(filepath.Join(abs, "go.mod"))
	if err != nil {
		return "", err
	}
	fset := token.NewFileSet()
	imp := &srcImporter{
		fset:     fset,
		modRoot:  abs,
		modPath:  modPath,
		units:    map[string]*pkgUnit{},
		inflight: map[string]bool{},
	}
	mainPkg, err := imp.Import(modPath)
	if err != nil {
		return "", &Refusal{Pos: token.Position{Filename: abs}, Msg: "go/types: " + err.Error()}
	}
	if mainPkg.Name() != "main" {
		return "", &Refusal{Pos: token.Position{Filename: abs}, Msg: "module root package must be package main"}
	}
	// Duplicate package names would collide in the flat splice namespace.
	seen := map[string]string{}
	for _, u := range imp.order {
		if prev, dup := seen[u.pkg.Name()]; dup {
			return "", &Refusal{Pos: token.Position{Filename: u.dir}, Msg: fmt.Sprintf("duplicate package name %q (%s and %s): aliased imports not yet supported", u.pkg.Name(), prev, u.path)}
		}
		seen[u.pkg.Name()] = u.path
	}

	localSet := map[*types.Package]bool{}
	for _, u := range imp.order {
		localSet[u.pkg] = true
	}
	var out strings.Builder
	useVec, useMap, useChan, useErrors := false, false, false, false
	for _, u := range imp.order {
		e := &emitter{fset: fset, info: u.info, multi: true, mainPkg: mainPkg, localPkgs: localSet}
		if err := e.refuseInterfaces(); err != nil {
			return "", err
		}
		for _, file := range u.files {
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
		}
		for _, rd := range e.retDecls {
			out.WriteString(rd)
			out.WriteString("\n")
		}
		out.WriteString(e.sb.String())
		useVec = useVec || e.useVec
		useMap = useMap || e.useMap
		useChan = useChan || e.useChan
		useErrors = useErrors || e.useErrors
	}
	hdr := "@import \"sa_std/io/print.sai\"\n@import \"sa_std/fmt.sai\"\n"
	if useVec {
		hdr += "@import \"sa_std/vec.sa\"\n"
	}
	if useErrors {
		// The errors.New bridge calls .as_bytes() on string literals,
		// whose STR_AS_BYTES macro lives in the string macro file (the
		// string.sai shim carries only the extern surface).
		hdr += "@import \"sa_std/string/string/string.sa\"\n"
	}
	if useMap {
		hdr += "@import \"sa_std/hashmap.sa\"\n@import \"sa_std/core/option.sa\"\n"
	}
	if useChan {
		hdr += "@import \"sa_std/task.sai\"\n@import \"sa_std/thread.sa\"\n@import \"sa_std/core/result.sa\"\n"
	}
	return hdr + "\n" + out.String(), nil
}

func readModulePath(goMod string) (string, error) {
	data, err := os.ReadFile(goMod)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")), nil
		}
		if strings.HasPrefix(line, "module\t") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module\t")), nil
		}
	}
	return "", fmt.Errorf("no module directive in %s", goMod)
}
