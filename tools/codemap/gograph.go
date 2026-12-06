package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/cha"
	"golang.org/x/tools/go/callgraph/vta"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

// goGraph loads every non-test package in the module and builds a VTA call
// graph seeded by CHA. VTA follows interface calls and function values to
// the concrete functions that can actually flow there, which plain CHA
// over-reports and the static algorithm misses entirely.
func goGraph(root string) (graph, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir: root,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return graph{}, fmt.Errorf("load packages: %w", err)
	}
	if n := packages.PrintErrors(pkgs); n > 0 {
		return graph{}, fmt.Errorf("load packages: %d errors", n)
	}
	modPath := pkgs[0].Module.Path

	prog, ssaPkgs := ssautil.AllPackages(pkgs, ssa.InstantiateGenerics)
	prog.Build()
	all := ssautil.AllFunctions(prog)
	cg := vta.CallGraph(all, cha.CallGraph(prog))

	ownPkg := func(fn *ssa.Function) bool {
		return fn.Pkg != nil && strings.HasPrefix(fn.Pkg.Pkg.Path(), modPath)
	}
	var g graph
	for i, p := range pkgs {
		if ssaPkgs[i] == nil {
			continue
		}
		g.pkgs = append(g.pkgs, pkgInfo{
			Path: strings.TrimPrefix(strings.TrimPrefix(p.PkgPath, modPath), "/"),
			Lang: "go",
			Doc:  packageDoc(p.Syntax),
		})
	}

	funcs := make(map[*ssa.Function]*funcInfo)
	for fn := range all {
		if fn.Parent() != nil || fn.Synthetic != "" || fn.Origin() != nil || !ownPkg(fn) {
			continue
		}
		funcs[fn] = newGoFunc(fn, prog.Fset, root, modPath)
	}

	edges := make(map[*funcInfo]map[*funcInfo]bool)
	for caller, node := range cg.Nodes {
		from := funcs[namedOwner(caller)]
		if from == nil {
			continue
		}
		for _, to := range calleeOwners(node, funcs) {
			if to == from {
				continue
			}
			if edges[from] == nil {
				edges[from] = make(map[*funcInfo]bool)
			}
			edges[from][to] = true
		}
	}
	for from, tos := range edges {
		for to := range tos {
			from.Calls = append(from.Calls, to.ID)
			to.CalledBy = append(to.CalledBy, from.ID)
		}
	}
	for _, f := range funcs {
		g.funcs = append(g.funcs, *f)
	}
	return g, nil
}

// namedOwner folds closures and generic instances into the declared
// function a reader would look for in the source.
func namedOwner(fn *ssa.Function) *ssa.Function {
	if fn == nil {
		return nil
	}
	for fn.Parent() != nil {
		fn = fn.Parent()
	}
	if o := fn.Origin(); o != nil {
		fn = o
	}
	return fn
}

// calleeOwners lists the declared functions a node calls. Synthetic
// wrappers (bound methods, interface thunks) are looked through, since
// they only forward to the real method.
func calleeOwners(node *callgraph.Node, funcs map[*ssa.Function]*funcInfo) []*funcInfo {
	var out []*funcInfo
	seen := make(map[*callgraph.Node]bool)
	var visit func(n *callgraph.Node)
	visit = func(n *callgraph.Node) {
		for _, e := range n.Out {
			callee := e.Callee
			if seen[callee] {
				continue
			}
			seen[callee] = true
			if callee.Func.Synthetic != "" && callee.Func.Parent() == nil && callee.Func.Origin() == nil {
				visit(callee)
				continue
			}
			if f := funcs[namedOwner(callee.Func)]; f != nil {
				out = append(out, f)
			}
		}
	}
	visit(node)
	return out
}

// newGoFunc records where a function lives and what its doc comment says.
func newGoFunc(fn *ssa.Function, fset *token.FileSet, root, modPath string) *funcInfo {
	pos := fset.Position(fn.Pos())
	file, err := filepath.Rel(root, pos.Filename)
	if err != nil {
		file = pos.Filename
	}
	pkg := strings.TrimPrefix(strings.TrimPrefix(fn.Pkg.Pkg.Path(), modPath), "/")
	name := strings.TrimPrefix(fn.RelString(fn.Pkg.Pkg), fn.Pkg.Pkg.Path()+".")
	if fn.Name() == "init" {
		// A package may have many init functions; the file keeps ids unique.
		name += "@" + filepath.Base(file)
	}
	var doc string
	if decl, ok := fn.Syntax().(*ast.FuncDecl); ok && decl.Doc != nil {
		doc = strings.TrimSpace(decl.Doc.Text())
	}
	return &funcInfo{
		ID:   pkg + "." + name,
		Pkg:  pkg,
		Name: name,
		File: filepath.ToSlash(file),
		Line: pos.Line,
		Doc:  doc,
	}
}

// packageDoc returns the package comment from whichever file carries it.
func packageDoc(files []*ast.File) string {
	for _, f := range files {
		if f.Doc != nil {
			return strings.TrimSpace(f.Doc.Text())
		}
	}
	return ""
}
