package standalonesaas_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	standalonesaas "github.com/wenyuncong/full-ai-native-development/bridges/standalone-saas"
	"github.com/wenyuncong/full-ai-native-development/kernel/gateway"
)

func TestWorkspaceStatusTargetReadsOnlyOwnedStatusFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "kernel-status.json"), []byte(`{"service":"ready","revision":"v1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	target, err := standalonesaas.NewWorkspaceStatusTarget(root)
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference == "" || result.Output.(map[string]any)["source"] != "standalone-saas.workspace-status" {
		t.Fatalf("result = %#v", result)
	}
}
