package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"asc/internal/adapter"
	"asc/internal/model"
	"asc/internal/resource"
)

// runRegistryCheck re-runs the registry-mode enablement gates for an already
// compiled skill (deployment-time verification, final plan 2.4): reads the
// sealed IR, rebuilds the resource graph and prints the gate verdict.
func runRegistryCheck(args []string) {
	fs := flag.NewFlagSet("registry-check", flag.ContinueOnError)
	regression := fs.String("regression", "", "comma-separated case regression results (pass/fail)")
	runtime := fs.String("runtime", "", "target runtime identifier for the seal")
	if err := fs.Parse(reorderFlagsFirst(args)); err != nil || fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: asc registry-check <skill-path> [--regression pass,pass] [--runtime id]")
		os.Exit(2)
	}
	root := fs.Arg(0)
	pkg, err := adapter.Detect(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "asc:", err)
		os.Exit(1)
	}
	irData, err := os.ReadFile(filepath.Join(root, ".skill-compiler", "skill.ir.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "asc: no compiled IR found (compile first):", err)
		os.Exit(1)
	}
	ir := model.NewIR()
	if err := json.Unmarshal(irData, ir); err != nil {
		fmt.Fprintln(os.Stderr, "asc: decode IR:", err)
		os.Exit(1)
	}
	var cases []string
	if *regression != "" {
		for _, c := range splitComma(*regression) {
			cases = append(cases, c)
		}
	}
	g := resource.Build(ir, pkg)
	res := resource.Gate(g, ir, pkg.Root, cases, *runtime)
	_ = resource.Seal(pkg.Root, res)
	out, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(out))
	if !res.Passed {
		os.Exit(1)
	}
}

func splitComma(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ',' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
