package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func testTaskPackServer(t *testing.T) (*httptest.ResponseRecorder, func(method, path, body string) *httptest.ResponseRecorder, func(method, path, body string) *httptest.ResponseRecorder) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("AI_KERNEL_TASKPACK_PATH", filepath.Join(root, "taskpacks"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return response
	}
	return nil, call, call
}

func TestTaskPackGeneratePersistsAndListGet(t *testing.T) {
	_, call, _ := testTaskPackServer(t)
	create := call(http.MethodPost, "/v1/taskpack/generate", `{
		"goal":"为交付看板提供领域服务",
		"templateId":"domain-service",
		"inputs":[{"name":"entity","type":"string","required":true,"description":"看板条目"}]
	}`)
	if create.Code != http.StatusCreated && create.Code != http.StatusOK {
		t.Fatalf("generate = %d, body = %s", create.Code, create.Body.String())
	}
	var envelope struct {
		Code int `json:"code"`
		Data struct {
			ID         string `json:"id"`
			Version    string `json:"version"`
			Goal       string `json:"goal"`
			TemplateID string `json:"templateId"`
		} `json:"data"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Code != 0 || envelope.Data.ID == "" || envelope.Data.Version != "task-pack.v1" {
		t.Fatalf("envelope = %+v", envelope)
	}

	// Idempotent: same goal/template/inputs -> same id, no duplicate rows.
	repeat := call(http.MethodPost, "/v1/taskpack/generate", `{
		"goal":"为交付看板提供领域服务",
		"templateId":"domain-service",
		"inputs":[{"name":"entity","type":"string","required":true,"description":"看板条目"}]
	}`)
	var repeatEnvelope struct {
		Code int `json:"code"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(repeat.Body.Bytes(), &repeatEnvelope); err != nil {
		t.Fatal(err)
	}
	if repeatEnvelope.Data.ID != envelope.Data.ID {
		t.Fatalf("generation not idempotent: %s != %s", repeatEnvelope.Data.ID, envelope.Data.ID)
	}

	list := call(http.MethodGet, "/v1/taskpack?limit=10&offset=0", "")
	var listEnvelope struct {
		Data struct {
			Items []map[string]any `json:"items"`
			Page  map[string]any   `json:"page"`
		} `json:"data"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listEnvelope); err != nil {
		t.Fatal(err)
	}
	if list.Code != http.StatusOK || len(listEnvelope.Data.Items) != 1 {
		t.Fatalf("list = %d, body = %s", list.Code, list.Body.String())
	}
	if listEnvelope.Data.Page["total"] != float64(1) {
		t.Fatalf("page total = %v", listEnvelope.Data.Page["total"])
	}

	get := call(http.MethodGet, "/v1/taskpack/"+envelope.Data.ID, "")
	if get.Code != http.StatusOK || !bytes.Contains(get.Body.Bytes(), []byte(envelope.Data.ID)) {
		t.Fatalf("get = %d, body = %s", get.Code, get.Body.String())
	}
	notFound := call(http.MethodGet, "/v1/taskpack/tpk_doesnotexist", "")
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("not found = %d", notFound.Code)
	}
}

func TestTaskPackPutMarksManualAndValidates(t *testing.T) {
	_, call, _ := testTaskPackServer(t)
	create := call(http.MethodPost, "/v1/taskpack/generate", `{"goal":"原子能力注册","templateId":"atomic-capability","inputs":[{"name":"capability","type":"string","required":true}]}`)
	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	edited := call(http.MethodPut, "/v1/taskpack/"+created.Data.ID, fmt.Sprintf(`{
		"id":%q,"goal":"原子能力注册（人工补全）","templateId":"atomic-capability",
		"inputs":[{"name":"capability","type":"string","required":true}],
		"outputs":[{"name":"result","type":"object"}],
		"nonGoals":["x"],"acceptance":[{"id":"ac1","criterion":"可用","verifiable":true}],
		"scenarios":[{"id":"sc1","name":"s","given":"g","when":"w","then":"t"}],
		"boundaries":[{"kind":"scope","rule":"r"}],
		"risks":[{"id":"r1","description":"d","level":"low","mitigation":"m"}],
		"tasks":[{"id":"t1","title":"实现"}],
		"provenance":{"projectId":"p","templateVersion":"task-pack.v1","generatedBy":"manual"}
	}`, created.Data.ID))
	if edited.Code != http.StatusOK {
		t.Fatalf("put = %d, body = %s", edited.Code, edited.Body.String())
	}
	if !bytes.Contains(edited.Body.Bytes(), []byte(`"generatedBy":"manual"`)) {
		t.Fatalf("put did not mark manual: %s", edited.Body.String())
	}
	// Validation must reject bad risk level.
	bad := call(http.MethodPut, "/v1/taskpack/"+created.Data.ID, fmt.Sprintf(`{
		"id":%q,"goal":"x","templateId":"atomic-capability",
		"inputs":[{"name":"capability","type":"string","required":true}],
		"outputs":[],"nonGoals":[],"acceptance":[],"scenarios":[],
		"boundaries":[{"kind":"scope","rule":"r"}],
		"risks":[{"id":"r1","description":"d","level":"critical","mitigation":"m"}],
		"tasks":[],"provenance":{"generatedBy":"manual"}
	}`, created.Data.ID))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad put = %d, body = %s", bad.Code, bad.Body.String())
	}
}

func TestTaskPackTemplatesAndDomainMap(t *testing.T) {
	_, call, _ := testTaskPackServer(t)
	templates := call(http.MethodGet, "/v1/taskpack/templates", "")
	if templates.Code != http.StatusOK {
		t.Fatalf("templates = %d, body = %s", templates.Code, templates.Body.String())
	}
	var templateEnvelope struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(templates.Body.Bytes(), &templateEnvelope); err != nil {
		t.Fatal(err)
	}
	if len(templateEnvelope.Data.Items) != 5 {
		t.Fatalf("templates = %d items, body = %s", len(templateEnvelope.Data.Items), templates.Body.String())
	}
	domainMap := call(http.MethodGet, "/v1/taskpack/domain-map", "")
	if domainMap.Code != http.StatusOK {
		t.Fatalf("domain-map = %d, body = %s", domainMap.Code, domainMap.Body.String())
	}
	if !bytes.Contains(domainMap.Body.Bytes(), []byte(`"version":"domain-map.v1"`)) {
		t.Fatalf("domain-map version missing: %s", domainMap.Body.String())
	}
}

func TestTaskPackCompleteAndEnqueue(t *testing.T) {
	_, call, _ := testTaskPackServer(t)
	complete := call(http.MethodPost, "/v1/taskpack/complete", `{"goal":"生成仓库上下文包"}`)
	if complete.Code != http.StatusOK {
		t.Fatalf("complete = %d, body = %s", complete.Code, complete.Body.String())
	}
	if !bytes.Contains(complete.Body.Bytes(), []byte(`"pending_completion"`)) ||
		!bytes.Contains(complete.Body.Bytes(), []byte(`"taskpack.complete"`)) {
		t.Fatalf("complete body = %s", complete.Body.String())
	}
	create := call(http.MethodPost, "/v1/taskpack/generate", `{"goal":"命令边界服务","templateId":"command-boundary","inputs":[{"name":"command","type":"string","required":true}]}`)
	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	enqueue := call(http.MethodPost, "/v1/taskpack/"+created.Data.ID+"/enqueue", `{"idempotencyKey":"tpk-enqueue-gw-1"}`)
	if enqueue.Code != http.StatusOK {
		t.Fatalf("enqueue = %d, body = %s", enqueue.Code, enqueue.Body.String())
	}
	if !bytes.Contains(enqueue.Body.Bytes(), []byte(`"command":"taskpack.apply"`)) ||
		!bytes.Contains(enqueue.Body.Bytes(), []byte(created.Data.ID)) {
		t.Fatalf("enqueue body = %s", enqueue.Body.String())
	}
}
