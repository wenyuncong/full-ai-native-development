package ainative

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateFilesAcceptsInitializedAIProject(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "project-map.json"), `{
  "version":"0.1.0","projectId":"sample","name":"Sample","summary":"Sample",
  "goals":[{"id":"goal","title":"Goal","acceptance":["test"],"status":"planned"}],
  "truths":[{"id":"truth","name":"Truth","owner":"Sample","location":"config","kind":"configuration"}],
  "capabilities":[{"id":"status","name":"Status","owner":"Sample","entry":"sample.status.read","hostCommand":"sample.status.read","risk":"L0","status":"active"}],
  "tasks":[{"id":"task","title":"Task","status":"planned","scope":["."],"truthRefs":["truth"],"capabilityRefs":["status"],"acceptance":["test"]}],
  "evidence":[{"id":"evidence","kind":"validation","reference":"go test","status":"planned","summary":"Sample"}]
}`)
	write(t, filepath.Join(root, "kernel-host.json"), `{
  "hostId":"sample.host","version":"0.1.0",
  "capabilities":[{"command":"sample.status.read","version":"0.1.0","riskLevel":"L0","requiredRoles":["developer"]}]
}`)
	write(t, filepath.Join(root, "ai-native-project.json"), `{
  "version":"0.1.0","projectId":"sample","aiRecognizable":true,
  "supportedAgentModes":["native","third-party"],
  "context":{"projectMap":"project-map.json","hostManifest":"kernel-host.json","evidenceRoot":"evidence/"},
  "agentRuntimes":[
    {"id":"project-native","mode":"native","adapterManifest":"adapters/native.json"},
    {"id":"external-agent","mode":"third-party","adapterManifest":"adapters/external.json"}
  ],
  "orchestration":{"capabilityRefs":["status"],"verification":["go test ./..."]}
}`)
	if err := os.MkdirAll(filepath.Join(root, "adapters"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "adapters", "native.json"), adapterFixture("native"))
	write(t, filepath.Join(root, "adapters", "external.json"), adapterFixture("third-party"))
	if _, err := ValidateFiles(root); err != nil {
		t.Fatal(err)
	}
}

func TestValidateFilesRejectsMissingThirdPartyAdapter(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "project-map.json"), `{
  "version":"0.1.0","projectId":"sample","name":"Sample","summary":"Sample",
  "goals":[{"id":"goal","title":"Goal","acceptance":["test"],"status":"planned"}],
  "truths":[{"id":"truth","name":"Truth","owner":"Sample","location":"config","kind":"configuration"}],
  "capabilities":[{"id":"status","name":"Status","owner":"Sample","entry":"sample.status.read","hostCommand":"sample.status.read","risk":"L0","status":"active"}],
  "tasks":[{"id":"task","title":"Task","status":"planned","scope":["."],"truthRefs":["truth"],"capabilityRefs":["status"],"acceptance":["test"]}],
  "evidence":[{"id":"evidence","kind":"validation","reference":"go test","status":"planned","summary":"Sample"}]
}`)
	write(t, filepath.Join(root, "kernel-host.json"), `{"hostId":"sample.host","version":"0.1.0","capabilities":[{"command":"sample.status.read","version":"0.1.0","riskLevel":"L0","requiredRoles":["developer"]}]}`)
	write(t, filepath.Join(root, "ai-native-project.json"), `{
  "version":"0.1.0","projectId":"sample","aiRecognizable":true,
  "supportedAgentModes":["native","third-party"],
  "context":{"projectMap":"project-map.json","hostManifest":"kernel-host.json","evidenceRoot":"evidence/"},
  "agentRuntimes":[{"id":"project-native","mode":"native","adapterManifest":"adapters/native.json"}],
  "orchestration":{"capabilityRefs":["status"],"verification":["go test ./..."]}
}`)
	if err := os.MkdirAll(filepath.Join(root, "adapters"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "adapters", "native.json"), adapterFixture("native"))
	if _, err := ValidateFiles(root); err == nil {
		t.Fatal("expected missing third-party adapter failure")
	}
}

func TestValidateAdapterAcceptsAIOSReferenceManifest(t *testing.T) {
	value, err := LoadAdapter(filepath.Join("..", "examples", "ai-os", "agent-adapter.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAdapter(value); err != nil {
		t.Fatal(err)
	}
}

func TestValidateAdapterRejectsUnknownEvidenceOperation(t *testing.T) {
	value := AdapterManifest{
		Version: "0.1.0", AdapterID: "adapter.test",
		Runtime: Runtime{Owner: "test", Name: "test", Version: "0.1.0"},
		Modes:   []string{"third-party"},
		Protocol: AdapterProtocol{
			TaskContext: "context", CapabilityDiscovery: "capabilities",
			Orchestration: "submit", Evidence: "evidence",
		},
		Operations: []AdapterOperation{{ID: "submit", Method: "submit", Entry: "submit"}},
		Evidence:   AdapterEvidence{OperationID: "missing", Reference: "ref"},
	}
	if err := ValidateAdapter(value); err == nil {
		t.Fatal("expected unknown evidence operation failure")
	}
}

func write(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func adapterFixture(mode string) string {
	return `{
  "version":"0.1.0","adapterId":"adapter.` + mode + `",
  "runtime":{"owner":"test","name":"test","version":"0.1.0"},
  "modes":["` + mode + `"],
  "protocol":{"taskContext":"context","capabilityDiscovery":"capabilities","orchestration":"submit","evidence":"evidence"},
  "operations":[{"id":"submit","method":"submit","entry":"submit"}],
  "evidence":{"operationId":"submit","reference":"test://operation/{operationId}"}
}`
}
