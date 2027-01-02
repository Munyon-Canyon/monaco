package ciselect

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
)

const (
	mainFlowRun = "^TestFlowMain$"

	backendDir = "apps/backend/"
	modulesDir = "internal/modules"
)

type Pick struct {
	Pattern string
	Run     string
	Why     string
}

func (p Pick) String() string {
	if p.Run == "" {
		return p.Pattern
	}
	return p.Pattern + " " + p.Run
}

func Select(backend fs.FS, changed []string) ([]Pick, error) {
	picks := map[string]Pick{}
	sharedFile := ""
	for _, file := range changed {
		rel, inBackend := strings.CutPrefix(path.Clean(file), backendDir)
		if !inBackend || isReadme(rel) {
			continue
		}
		if selectsEverything(rel) {
			return []Pick{{Pattern: "./...", Why: file}}, nil
		}
		if pattern, ok := ownPattern(backend, rel); ok {
			picks[pattern] = Pick{Pattern: pattern, Why: file}
		}
		if isShared(rel) {
			sharedFile = file
		}
	}
	if sharedFile != "" {
		if err := addMainFlows(backend, picks, sharedFile); err != nil {
			return nil, err
		}
	}
	return slices.SortedFunc(maps.Values(picks), func(a, b Pick) int {
		return strings.Compare(a.Pattern, b.Pattern)
	}), nil
}

func addMainFlows(backend fs.FS, picks map[string]Pick, sharedFile string) error {
	modules, err := fs.ReadDir(backend, modulesDir)
	if err != nil {
		return fmt.Errorf("list modules: %w", err)
	}
	for _, module := range modules {
		root := path.Join(modulesDir, module.Name())
		pattern := "./" + root + "/..."
		if _, isPicked := picks[pattern]; isPicked || !hasPackages(backend, root) {
			continue
		}
		picks[pattern] = Pick{
			Pattern: pattern,
			Run:     mainFlowRun,
			Why:     "main flow, shared code changed: " + sharedFile,
		}
	}
	return nil
}

func selectsEverything(rel string) bool {
	switch {
	case rel == "go.mod", rel == "go.sum", rel == ".golangci.yml", strings.HasPrefix(rel, "migrations/"):
		return true
	case path.Ext(rel) != ".go":
		return false
	}
	_, inModule := moduleRoot(rel)
	return !inModule && !isShared(rel) && !strings.HasPrefix(rel, "cmd/")
}

func ownPattern(backend fs.FS, rel string) (string, bool) {
	if root, inModule := moduleRoot(rel); inModule {
		return "./" + root + "/...", hasPackages(backend, root)
	}
	if isShared(rel) || strings.HasPrefix(rel, "cmd/") {
		pkg, ok := nearestPackage(backend, rel)
		return "./" + pkg, ok
	}
	return "", false
}

func isReadme(rel string) bool {
	return path.Base(rel) == "README.md" && !strings.Contains(rel, "/testdata/")
}

func isShared(rel string) bool {
	return strings.HasPrefix(rel, "internal/platform/") || strings.HasPrefix(rel, "internal/testkit/")
}

func moduleRoot(rel string) (string, bool) {
	rest, ok := strings.CutPrefix(rel, modulesDir+"/")
	if !ok {
		return "", false
	}
	module, _, ok := strings.Cut(rest, "/")
	return path.Join(modulesDir, module), ok
}

func hasPackages(backend fs.FS, root string) bool {
	hasGo := false
	err := fs.WalkDir(backend, root, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && entry.Name() == "testdata":
			return fs.SkipDir
		case path.Ext(name) == ".go":
			hasGo = true
			return fs.SkipAll
		}
		return nil
	})
	return err == nil && hasGo
}

func nearestPackage(backend fs.FS, rel string) (string, bool) {
	dir := path.Dir(rel)
	if owner, _, ok := strings.Cut(rel, "/testdata/"); ok {
		dir = owner
	}
	for ; dir != "."; dir = path.Dir(dir) {
		if hasGoFiles(backend, dir) {
			return dir, true
		}
	}
	return "", false
}

func hasGoFiles(backend fs.FS, dir string) bool {
	files, err := fs.Glob(backend, dir+"/*.go")
	return err == nil && len(files) > 0
}
