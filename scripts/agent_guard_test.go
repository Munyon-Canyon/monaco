package scripts_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type hookRun struct {
	code   int
	stdout string
	stderr string
}

func runHook(t *testing.T, script string, event map[string]any, env ...string) hookRun {
	t.Helper()
	input, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repoRoot(t), "scripts", script)
	if _, err := os.ReadFile(path); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", path)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return hookRun{exit.ExitCode(), stdout.String(), stderr.String()}
	}
	if err != nil {
		t.Fatal(err)
	}
	return hookRun{0, stdout.String(), stderr.String()}
}

func assertBlocked(t *testing.T, r hookRun, command, want string) {
	t.Helper()
	if r.code != 2 || !strings.Contains(r.stderr, want) {
		t.Errorf("%q: want exit 2 with %q, got %d stderr=%q", command, want, r.code, r.stderr)
	}
}

func assertAllowed(t *testing.T, r hookRun, command string) {
	t.Helper()
	if r.code != 0 {
		t.Errorf("%q: want allowed, got %d stderr=%q", command, r.code, r.stderr)
	}
}

func commitFile(t *testing.T, dir, name, subject string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(subject), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", name)
	git(t, dir, "-c", "user.email=b@example.com", "-c", "user.name=b", "commit", "-q", "-m", subject)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}

func runShellHook(t *testing.T, dir, script, input string, env ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command("bash", filepath.Join(dir, "scripts", script))
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), stdout.String(), stderr.String()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, stdout.String(), stderr.String()
}

func fileInLinkedWorktree(t *testing.T, repo, rel, src string) string {
	t.Helper()
	lane := filepath.Join(repo, ".worktrees", "lane")
	git(t, repo, "worktree", "add", "-q", "--detach", lane)
	path := filepath.Join(lane, rel)
	writeFile(t, path, src)
	return path
}

func fileInAnotherClone(t *testing.T, repo, rel, src string) string {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "other")
	git(t, filepath.Dir(clone), "clone", "-q", repo, clone)
	path := filepath.Join(clone, rel)
	writeFile(t, path, src)
	return path
}

const (
	perfBudgets  = "apps/mobile/MonacoUITests/perf-budgets.tsv"
	raisedBudget = "Home\tlaunch_first_frame_ms\t1000\n"
)

func gatesHookRepo(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	for _, rel := range []string{"scripts/agent-guard-gates.sh", "scripts/check-gate-changes.py"} {
		copyFile(t, filepath.Join(root, rel), filepath.Join(dir, rel))
	}
	writeFile(t, filepath.Join(dir, perfBudgets), "Home\tlaunch_first_frame_ms\t950\n")
	git(t, dir, "init", "-q")
	git(t, dir, "add", ".")
	git(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "base")
	return dir
}

func TestAgentGuardGates_checksAnEditInALinkedWorktree(t *testing.T) {
	t.Parallel()
	dir := gatesHookRepo(t)
	path := fileInLinkedWorktree(t, dir, perfBudgets, raisedBudget)

	code, stdout, stderr := runShellHook(t, dir, "agent-guard-gates.sh", claudeInput(path))

	want := perfBudgets + ":1: gate-file: raised `Home launch_first_frame_ms` 950 -> 1000."
	if code != 2 || stdout != "" || !strings.HasPrefix(stderr, want) {
		t.Fatalf("exit=%d stdout=%q stderr=%q, want 2, no stdout, stderr starting %q", code, stdout, stderr, want)
	}
}

func TestAgentGuardGates_ignoresAnEditInAnotherClone(t *testing.T) {
	t.Parallel()
	dir := gatesHookRepo(t)
	path := fileInAnotherClone(t, dir, perfBudgets, raisedBudget)

	code, stdout, stderr := runShellHook(t, dir, "agent-guard-gates.sh", claudeInput(path))

	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("exit=%d stdout=%q stderr=%q, want 0 and no output", code, stdout, stderr)
	}
}
