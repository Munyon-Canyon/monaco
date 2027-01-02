package scripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// decryptCall matches a command that decrypts an env file.
var decryptCall = regexp.MustCompile(`\bdotenvx\b["',\s]+(-\S+\s+)*["']?(run|get|decrypt)\b|with-dotenv-local\.sh`)

// Staging and money operations that read real secrets on purpose. Every other script a build, test, simulator
// run, journey, seed or release uses must work without .env.keys.
var decryptAllowed = map[string]bool{
	"scripts/with-dotenv-local.sh":      true,
	"scripts/with_dotenv_local_test.go": true,
	"scripts/grafana-sync.sh":           true,
	"scripts/nats-staging.sh":           true,
	"scripts/render-staging-env.sh":     true,
	"scripts/sweep-wallets.sh":          true,
	"scripts/no_decrypt_test.go":        true,
}

func decryptCallers(t *testing.T, root string, files []string) []string {
	t.Helper()
	var found []string
	for _, name := range files {
		if decryptAllowed[name] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if decryptCall.MatchString(line) {
				found = append(found, name+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
			}
		}
	}
	return found
}

func TestEverydayScripts_neverDecrypt(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--", "scripts", "Justfile", "bin", "apps/mobile", "apps/backend/cmd").Output()
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, name := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if info, err := os.Stat(filepath.Join(root, name)); err == nil && info.Mode().IsRegular() && info.Size() < 1<<20 {
			files = append(files, name)
		}
	}
	if found := decryptCallers(t, root, files); len(found) > 0 {
		t.Fatalf("these decrypt an env file; use scripts/with-local-env.sh or the committed app config:\n%s",
			strings.Join(found, "\n"))
	}
}

func TestEverydayScripts_neverDecrypt_catchesAPlantedCall(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "scripts", "ios-build"), "#!/usr/bin/env bash\nscripts/with-dotenv-local.sh xcodebuild\n")
	writeFile(t, filepath.Join(root, "Justfile"), "run:\n    id=\"$(dotenvx get PRIVY_APP_ID -f .env.local)\"\n")
	writeFile(t, filepath.Join(root, "scripts", "qa", "journey.py"), "sh([\"dotenvx\", \"-q\", \"run\", \"--\", \"env\"])\n")
	writeFile(t, filepath.Join(root, "scripts", "grafana-sync.sh"), "dotenvx run -f .env.staging -- true\n")

	found := decryptCallers(t, root, []string{"scripts/ios-build", "Justfile", "scripts/qa/journey.py", "scripts/grafana-sync.sh"})

	if len(found) != 3 || !strings.HasPrefix(found[0], "scripts/ios-build:2: ") || !strings.HasPrefix(found[1], "Justfile:2: ") ||
		!strings.HasPrefix(found[2], "scripts/qa/journey.py:1: ") {
		t.Fatalf("found %q, want the planted ios-build, Justfile and journey.py calls only", found)
	}
}
