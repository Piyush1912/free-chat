// Command codemap writes a function-level map of the repo for LLMs and
// tools: one Markdown file per package or browser module, an INDEX.md, and
// callgraph.jsonl. The Go side comes from a VTA call graph; the browser
// side comes from js.mjs, which this command runs with node.
//
// Usage, from the repo root:
//
//	go -C tools/codemap run . [-root ../..] [-out ../../docs/codemap]
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// funcInfo is one function in the map. Field names are the JSONL schema.
type funcInfo struct {
	ID       string   `json:"id"`
	Pkg      string   `json:"pkg"`
	Name     string   `json:"name"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Doc      string   `json:"doc"`
	Calls    []string `json:"calls"`
	CalledBy []string `json:"calledBy"`
}

// pkgInfo is one Go package or one browser module.
type pkgInfo struct {
	Path string `json:"path"`
	Lang string `json:"lang"`
	Doc  string `json:"doc"`
}

type graph struct {
	pkgs  []pkgInfo
	funcs []funcInfo
}

func main() {
	here, err := os.Getwd()
	if err != nil {
		slog.Error("working directory", "err", err)
		os.Exit(1)
	}
	root := flag.String("root", filepath.Join(here, "..", ".."), "repo root")
	out := flag.String("out", "", "output directory (default <root>/docs/codemap)")
	flag.Parse()
	if *out == "" {
		*out = filepath.Join(*root, "docs", "codemap")
	}
	if err := run(*root, *out, here); err != nil {
		slog.Error("codemap failed", "err", err)
		os.Exit(1)
	}
}

func run(root, out, toolDir string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve root: %w", err)
	}
	goSide, err := goGraph(root)
	if err != nil {
		return err
	}
	webSide, err := webGraph(root, toolDir)
	if err != nil {
		return err
	}
	g := graph{
		pkgs:  slices.Concat(goSide.pkgs, webSide.pkgs),
		funcs: slices.Concat(goSide.funcs, webSide.funcs),
	}
	sortGraph(g)
	rev, err := revision(root)
	if err != nil {
		return err
	}
	if err := writeAll(out, g, rev); err != nil {
		return err
	}
	slog.Info("codemap written", "dir", out, "packages", len(g.pkgs), "functions", len(g.funcs))
	return nil
}

// webGraph runs js.mjs, which owns the JavaScript parsing.
func webGraph(root, toolDir string) (graph, error) {
	cmd := exec.Command("node", filepath.Join(toolDir, "js.mjs"), root)
	cmd.Stderr = os.Stderr
	raw, err := cmd.Output()
	if err != nil {
		return graph{}, fmt.Errorf("run js.mjs: %w", err)
	}
	var parsed struct {
		Pkgs  []pkgInfo  `json:"pkgs"`
		Funcs []funcInfo `json:"funcs"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return graph{}, fmt.Errorf("decode js.mjs output: %w", err)
	}
	return graph{pkgs: parsed.Pkgs, funcs: parsed.Funcs}, nil
}

// sortGraph makes the output byte-for-byte stable between runs; map
// iteration in the Go side would otherwise shuffle it.
func sortGraph(g graph) {
	slices.SortFunc(g.pkgs, func(a, b pkgInfo) int { return strings.Compare(a.Path, b.Path) })
	slices.SortFunc(g.funcs, func(a, b funcInfo) int {
		if c := strings.Compare(a.Pkg, b.Pkg); c != 0 {
			return c
		}
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	for i := range g.funcs {
		g.funcs[i].Calls = sortedUnique(g.funcs[i].Calls)
		g.funcs[i].CalledBy = sortedUnique(g.funcs[i].CalledBy)
	}
}

func sortedUnique(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// revision names the commit the map describes, so a reader can tell when
// it is stale. A dirty tree is flagged because the map then includes
// uncommitted code.
func revision(root string) (string, error) {
	head, err := exec.Command("git", "-C", root, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	status, err := exec.Command("git", "-C", root, "status", "--porcelain", "--", "*.go", "web").Output()
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	rev := string(bytes.TrimSpace(head))
	if len(bytes.TrimSpace(status)) > 0 {
		rev += " (plus uncommitted changes)"
	}
	return rev, nil
}
