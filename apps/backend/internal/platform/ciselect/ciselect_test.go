package ciselect_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/monaco/monaco/apps/backend/internal/platform/ciselect"
)

const modules = "apps/backend/internal/modules/"

func TestSelectRules(t *testing.T) {
	t.Parallel()
	tree := fstest.MapFS{}
	for _, file := range []string{
		"cmd/api/main.go",
		"internal/modules/cabal/module.go",
		"internal/modules/cabal/app/app.go",
		"internal/modules/ledger/module.go",
		"internal/modules/emptied/testdata/a.go",
		"internal/platform/errs/errs.go",
		"internal/platform/lint/lint.go",
		"internal/platform/lint/testdata/src/a/a.go",
		"internal/testkit/testkit.go",
	} {
		tree[file] = &fstest.MapFile{}
	}
	flows := []string{"./internal/modules/cabal/... ^TestFlowMain$", "./internal/modules/ledger/... ^TestFlowMain$"}
	everything := []string{"./..."}

	tests := map[string]struct {
		changed []string
		want    []string
	}{
		"no files":    {nil, nil},
		"module code": {[]string{modules + "cabal/app/app.go"}, []string{"./internal/modules/cabal/..."}},
		"module contract": {
			[]string{modules + "cabal/contract/new.go"},
			[]string{"./internal/modules/cabal/..."},
		},
		"module golden file": {
			[]string{modules + "cabal/contract/testdata/a.json"},
			[]string{"./internal/modules/cabal/..."},
		},
		"markdown golden file": {
			[]string{modules + "cabal/app/testdata/a.md"},
			[]string{"./internal/modules/cabal/..."},
		},
		"module without Go left": {[]string{modules + "emptied/module.go"}, nil},
		"embedded markdown":      {[]string{modules + "cabal/app/prompt.md"}, []string{"./internal/modules/cabal/..."}},
		"deleted module":         {[]string{modules + "gone/module.go"}, nil},
		"two modules, no repeats": {
			[]string{modules + "ledger/module.go", modules + "cabal/module.go", modules + "cabal/app/app.go"},
			[]string{"./internal/modules/cabal/...", "./internal/modules/ledger/..."},
		},
		"platform": {
			[]string{"apps/backend/internal/platform/errs/errs.go"},
			append(slices.Clone(flows), "./internal/platform/errs"),
		},
		"testkit": {
			[]string{"apps/backend/internal/testkit/testkit.go"},
			append(slices.Clone(flows), "./internal/testkit"),
		},
		"platform testdata": {
			[]string{"apps/backend/internal/platform/lint/testdata/src/a/a.go"},
			append(slices.Clone(flows), "./internal/platform/lint"),
		},
		"deleted platform package": {[]string{"apps/backend/internal/platform/gone/gone.go"}, flows},
		"platform and a module": {
			[]string{"apps/backend/internal/platform/errs/errs.go", modules + "cabal/module.go"},
			[]string{
				"./internal/modules/cabal/...",
				"./internal/modules/ledger/... ^TestFlowMain$",
				"./internal/platform/errs",
			},
		},
		"command":               {[]string{"apps/backend/cmd/api/main.go"}, []string{"./cmd/api"}},
		"go.mod":                {[]string{modules + "cabal/module.go", "apps/backend/go.mod"}, everything},
		"go.sum":                {[]string{"apps/backend/go.sum"}, everything},
		"lint config":           {[]string{"apps/backend/.golangci.yml"}, everything},
		"migration":             {[]string{"apps/backend/migrations/1_init.sql"}, everything},
		"Go file with no rule":  {[]string{"apps/backend/internal/other/a.go"}, everything},
		"Go file above modules": {[]string{modules + "a.go"}, everything},
		"docs and non-Go": {[]string{
			"README.md", "docs/plans/ci-fast.md", "Justfile", "apps/mobile/App.swift", "other/go.mod",
			"apps/backend/sqlc.yaml", "apps/backend/queries/cabal/a.sql", modules + "cabal/README.md",
			"apps/backend/internal/platform/README.md",
		}, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assertSelects(t, tree, tt.changed, tt.want)
		})
	}
}

func TestPlantedBreaksInTheRealTree(t *testing.T) {
	t.Parallel()
	tree := os.DirFS("../../..")
	roots, err := fs.Glob(tree, "internal/modules/*/module.go")
	if err != nil || len(roots) == 0 {
		t.Fatalf("found no modules: %v", err)
	}
	flows := make([]string, 0, len(roots)+1)
	for _, root := range roots {
		module := filepath.Base(filepath.Dir(root))
		flows = append(flows, "./internal/modules/"+module+"/... ^TestFlowMain$")
		for _, file := range []string{"module.go", "app/app.go", "contract/contract.go", "store/store.go"} {
			assertSelects(
				t,
				tree,
				[]string{modules + module + "/" + file},
				[]string{"./internal/modules/" + module + "/..."},
			)
		}
	}
	assertSelects(
		t,
		tree,
		[]string{"apps/backend/internal/platform/errs/errs.go"},
		append(flows, "./internal/platform/errs"),
	)
	assertSelects(t, tree, []string{"apps/backend/go.mod"}, []string{"./..."})
}

func TestChangedSince(t *testing.T) {
	t.Setenv("GIT_DIR", "/a-hook-set-this")
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		args = append([]string{
			"-u", "GIT_DIR", "-u", "GIT_WORK_TREE", "-u", "GIT_INDEX_FILE", "git", "-C", root,
			"-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
		}, args...)
		cmd := exec.CommandContext(t.Context(), "env", args...) //nolint:gosec // test arguments
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "trunk")
	write("moved.go", "package moved")
	write("edited.go", "package edited")
	git("add", ".")
	git("commit", "-qm", "base")
	git("checkout", "-qb", "work")
	git("mv", "moved.go", "new name.go")
	git("commit", "-qm", "move")
	git("branch", "pushed")
	git("checkout", "-q", "trunk")
	write("only-on-trunk.go", "package trunk")
	git("add", ".")
	git("commit", "-qm", "trunk moves on")
	git("checkout", "-q", "work")
	write("edited.go", "package changed")
	write("untracked.go", "package untracked")

	got, err := ciselect.ChangedSince(t.Context(), root, "trunk")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"edited.go", "moved.go", "new name.go", "untracked.go"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, err := ciselect.ChangedSince(t.Context(), root, "no-such-ref"); err == nil {
		t.Error("an unknown base ref must fail, not select nothing")
	}

	git("branch", "old-trunk", "trunk")
	git("stash", "-qu")
	git("checkout", "-q", "trunk")
	git("merge", "-q", "--no-edit", "pushed")
	git("checkout", "-q", "work")
	git("merge", "-q", "--no-edit", "old-trunk")
	git("stash", "pop", "-q")
	got, err = ciselect.ChangedSince(t.Context(), root, "trunk")
	if err != nil || !slices.Contains(got, "edited.go") || !slices.Contains(got, "untracked.go") {
		t.Errorf("with two merge bases got %q, %v", got, err)
	}
}

func assertSelects(t *testing.T, tree fs.FS, changed, want []string) {
	t.Helper()
	picks, err := ciselect.Select(tree, changed)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(picks))
	for _, pick := range picks {
		got = append(got, pick.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q selects %q, want %q", changed, got, want)
	}
}
