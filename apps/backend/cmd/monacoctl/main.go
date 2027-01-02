package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 4 || os.Args[1] != "lint" || os.Args[2] != "comments" {
		fmt.Fprintln(os.Stderr, "usage: monacoctl lint comments <file.go>...")
		os.Exit(2)
	}
	isClean := true
	for _, path := range os.Args[3:] {
		lines, err := commentLines(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		for _, line := range lines {
			fmt.Fprintf(os.Stderr, "%s:%d: comment not allowed\n", path, line)
			isClean = false
		}
	}
	if !isClean {
		os.Exit(1)
	}
}

func commentLines(path string) ([]int, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("lint comments: %w", err)
	}
	if ast.IsGenerated(file) {
		return nil, nil
	}
	var lines []int
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "//go:") || strings.HasPrefix(comment.Text, "//nolint:") {
				continue
			}
			lines = append(lines, fset.Position(comment.Pos()).Line)
		}
	}
	return lines, nil
}
