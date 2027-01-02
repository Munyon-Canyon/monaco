package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/monaco/monaco/apps/backend/internal/platform/ciselect"
)

var (
	errEmptyBase = errors.New("needs a git ref")
	errBadPath   = errors.New("want unquoted paths relative to the repo root")
)

func main() {
	var base string
	flag.Func("base", "git `ref` to compare the working tree with; without it, repo-relative paths are read from stdin",
		func(ref string) error {
			if ref == "" {
				return errEmptyBase
			}
			base = ref
			return nil
		})
	explain := flag.Bool("explain", false, "print why each line was picked, on stderr")
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(context.Background(), base, *explain); err != nil {
		fmt.Fprintln(os.Stderr, "ciselect:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, base string, explain bool) error {
	root, err := ciselect.RepoRoot(ctx)
	if err != nil {
		return err
	}
	var changed []string
	if base == "" {
		changed, err = readLines(os.Stdin)
	} else {
		changed, err = ciselect.ChangedSince(ctx, root, base)
	}
	if err != nil {
		return err
	}
	picks, err := ciselect.Select(os.DirFS(filepath.Join(root, "apps", "backend")), changed)
	if err != nil {
		return err
	}
	for _, pick := range picks {
		fmt.Println(pick)
		if explain {
			fmt.Fprintf(os.Stderr, "%s: %s\n", pick, pick.Why)
		}
	}
	if explain && len(picks) == 0 {
		fmt.Fprintf(os.Stderr, "nothing to test: %d changed files, none map to a Go package\n", len(changed))
	}
	return nil
}

func readLines(r io.Reader) ([]string, error) {
	var lines []string
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "/") || strings.HasPrefix(line, `"`) {
			return nil, fmt.Errorf("stdin line %s: %w", line, errBadPath)
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read stdin: %w", err)
	}
	return lines, nil
}
