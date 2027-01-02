package ciselect

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

func RepoRoot(ctx context.Context) (string, error) {
	out, err := git(ctx, ".", "rev-parse", "--show-toplevel")
	return strings.TrimSpace(out), err
}

func ChangedSince(ctx context.Context, root, base string) ([]string, error) {
	mergeBase, err := git(ctx, root, "merge-base", base, "HEAD")
	if err != nil {
		return nil, err
	}
	tracked, err := git(ctx, root,
		"diff", "--name-only", "--no-renames", "--no-relative", "-z", strings.TrimSpace(mergeBase), "--")
	if err != nil {
		return nil, err
	}
	untracked, err := git(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(tracked+untracked, func(r rune) bool { return r == 0 }), nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // fixed program, developer arguments
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return name == "GIT_DIR" || name == "GIT_WORK_TREE" || name == "GIT_INDEX_FILE"
	})
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
