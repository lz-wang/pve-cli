package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceUnknown(t *testing.T) {
	file := filepath.Join(t.TempDir(), "copy.json")
	if err := os.WriteFile(file, []byte(`{"receipt":{"target_profile":"elsewhere"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"operation", "inspect", "--node", "n", "--type", "vm", "--vmid", "101"}, {"backup", "verify-receipt", file}} {
		var out bytes.Buffer
		argv := append([]string{"pve", "--config", writeTwoProfileConfig(t), "--profile", "n150"}, args...)
		e := RunWithDependencies(append(argv, "-o", "json"), "test", commandDeps(&out, &bytes.Buffer{}, &commandBackend{}))
		if e == nil || !strings.Contains(out.String(), `"status": "unknown"`) {
			t.Fatalf("%v %s", e, out.String())
		}
	}
}
