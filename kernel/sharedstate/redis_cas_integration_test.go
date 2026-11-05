package sharedstate_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/review"
	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

func TestRedisCASSharedStateAcrossIndependentStores(t *testing.T) {
	redis := newRedisCASTestServer(t)
	client := scheduler.RedisCoordinator{Address: redis.address(), Key: "test:kernel"}
	now := time.Date(2026, 8, 11, 8, 0, 0, 0, time.UTC)

	firstMissions, err := mission.NewPersistentStoreWithBackend("", mission.RedisStateBackend{Client: client, Key: "test:mission"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firstMissions.Create(mission.Mission{
		MissionID: "mission-shared", ProjectID: "project", Title: "Shared Mission",
		Status: mission.StatusDraft, PolicyRef: "policy://test", Acceptance: []string{"created"}, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	secondMissions, err := mission.NewPersistentStoreWithBackend("", mission.RedisStateBackend{Client: client, Key: "test:mission"})
	if err != nil {
		t.Fatal(err)
	}
	if found, err := secondMissions.Find("mission-shared"); err != nil || found.Version != 1 {
		t.Fatalf("mission shared reload = %#v, err = %v", found, err)
	}

	firstGraphs, err := taskgraph.NewPersistentStoreWithBackend("", taskgraph.RedisStateBackend{Client: client, Key: "test:taskgraph"})
	if err != nil {
		t.Fatal(err)
	}
	graph := taskgraph.Graph{
		TaskGraphID: "graph-shared", MissionID: "mission-shared", Version: 1, Status: "draft", CreatedAt: now,
		Tasks: []taskgraph.Task{{
			TaskID: "inspect", Role: "worker", Status: "planned", ReadOnly: true, Acceptance: []string{"inspected"},
		}},
	}
	if err := firstGraphs.Save(graph); err != nil {
		t.Fatal(err)
	}
	secondGraphs, err := taskgraph.NewPersistentStoreWithBackend("", taskgraph.RedisStateBackend{Client: client, Key: "test:taskgraph"})
	if err != nil {
		t.Fatal(err)
	}
	if !secondGraphs.MissionOwns("mission-shared", "graph-shared") {
		t.Fatal("second TaskGraph store did not observe shared Mission ownership")
	}
	if _, err := secondMissions.LinkPersistedTaskGraph("mission-shared", "graph-shared", secondGraphs.MissionOwns, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if events, err := firstMissions.Events("mission-shared"); err != nil || len(events) != 2 {
		t.Fatalf("first Mission store did not refresh linked graph event: events=%#v err=%v", events, err)
	}
}

func TestRedisCASAuditRecomputesChainAfterIndependentConflict(t *testing.T) {
	redis := newRedisCASTestServer(t)
	client := scheduler.RedisCoordinator{Address: redis.address(), Key: "test:kernel"}
	now := time.Date(2026, 8, 11, 9, 0, 0, 0, time.UTC)

	first, err := audit.NewPersistentStoreWithOptions("", audit.Options{
		Backend: audit.RedisStateBackend{Client: client, Key: "test:audit"},
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := audit.NewPersistentStoreWithOptions("", audit.Options{
		Backend: audit.RedisStateBackend{Client: client, Key: "test:audit"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := first.Save("key-a", testAuditRecord("exec-a", now)); err != nil {
		t.Fatal(err)
	}
	if err := second.Save("key-b", testAuditRecord("exec-b", now.Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	reloaded, err := audit.NewPersistentStoreWithOptions("", audit.Options{
		Backend: audit.RedisStateBackend{Client: client, Key: "test:audit"},
	})
	if err != nil {
		t.Fatal(err)
	}
	status := reloaded.ChainStatus()
	if !status.Valid || status.Records != 2 || status.LatestHash == "" {
		t.Fatalf("shared audit chain status = %#v", status)
	}
	found, err := reloaded.FindByExecutionID("exec-b")
	if err != nil || found.Evidence.ChainSequence != 2 || found.Evidence.PreviousChainHash == "" {
		t.Fatalf("conflict-recomputed audit record = %#v, err = %v", found, err)
	}
}

func TestRedisCASSharedExecutionStateAcrossIndependentStores(t *testing.T) {
	redis := newRedisCASTestServer(t)
	client := scheduler.RedisCoordinator{Address: redis.address(), Key: "test:kernel"}
	now := time.Date(2026, 8, 11, 10, 0, 0, 0, time.UTC)

	firstScheduler, err := scheduler.NewPersistentStoreWithCoordinatorAndBackend("", nil, scheduler.RedisStateBackend{Client: client, Key: "test:scheduler"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firstScheduler.Enqueue([]scheduler.Candidate{{
		MissionID: "mission-exec", TaskGraphID: "graph-exec", TaskID: "inspect", ReadOnly: true,
	}}, now); err != nil {
		t.Fatal(err)
	}
	secondScheduler, err := scheduler.NewPersistentStoreWithCoordinatorAndBackend("", nil, scheduler.RedisStateBackend{Client: client, Key: "test:scheduler"})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := secondScheduler.Claim("mission-exec", "graph-exec", "worker-a", "lease-a", "run-a", time.Minute, now.Add(time.Second))
	if err != nil || claimed.Status != scheduler.StatusLeased {
		t.Fatalf("shared scheduler claim = %#v, err = %v", claimed, err)
	}
	items, err := firstScheduler.List("mission-exec", now.Add(2*time.Second))
	if err != nil || len(items) != 1 || items[0].TaskRunID != "run-a" {
		t.Fatalf("first scheduler did not refresh shared claim: %#v, err = %v", items, err)
	}

	firstRuns, err := taskrun.NewPersistentStoreWithBackend("", taskrun.RedisStateBackend{Client: client, Key: "test:taskrun"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firstRuns.Create(taskrun.Run{
		TaskRunID: "run-a", MissionID: "mission-exec", TaskGraphID: "graph-exec", TaskID: "inspect",
		Attempt: 1, Status: taskrun.StatusCreated, WorkerRef: "worker-a", LeaseID: "lease-a",
		InputSnapshotRef: "snapshot://exec", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	secondRuns, err := taskrun.NewPersistentStoreWithBackend("", taskrun.RedisStateBackend{Client: client, Key: "test:taskrun"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secondRuns.Start("run-a", false, now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if found, err := firstRuns.Find("run-a"); err != nil || found.Status != taskrun.StatusExecuting {
		t.Fatalf("first TaskRun store did not refresh shared start: %#v, err = %v", found, err)
	}

	firstReview, err := review.NewPersistentStoreWithBackend("", review.RedisStateBackend{Client: client, Key: "test:review"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firstReview.RecordBundle(review.Bundle{
		EvidenceBundleID: "bundle-a", MissionID: "mission-exec", TaskRunID: "run-a", Status: "complete",
		Items:      []review.EvidenceItem{{EvidenceID: "evidence-a", Kind: "test", Reference: "test://passed", Required: true}},
		RecordedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	secondReview, err := review.NewPersistentStoreWithBackend("", review.RedisStateBackend{Client: client, Key: "test:review"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secondReview.RecordDecision(review.Decision{
		ReviewDecisionID: "decision-a", ReviewTaskRunID: "run-review", TargetTaskRunID: "run-a",
		Status: "accepted", ReviewerRef: "reviewer", EvidenceBundleID: "bundle-a", RecordedAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if found, err := firstReview.FindDecision("decision-a"); err != nil || found.Status != "accepted" {
		t.Fatalf("first Review store did not refresh shared decision: %#v, err = %v", found, err)
	}
}

func TestRedisClaimIdempotencyAcrossIndependentStores(t *testing.T) {
	redis := newRedisCASTestServer(t)
	client := scheduler.RedisCoordinator{Address: redis.address(), Key: "test:kernel"}
	first := gateway.RedisIdempotencyStore{Client: client, Key: "test:idempotency"}
	second := gateway.RedisIdempotencyStore{Client: client, Key: "test:idempotency"}

	_, replayed, token, err := first.Begin("idem-a", time.Minute)
	if err != nil || replayed || token == "" {
		t.Fatalf("first idempotency begin replayed=%v token=%q err=%v", replayed, token, err)
	}
	if _, _, _, err := second.Begin("idem-a", time.Minute); !errors.Is(err, gateway.ErrIdempotencyInProgress) {
		t.Fatalf("second begin must observe pending claim, got %v", err)
	}
	record := testAuditRecord("exec-idem", time.Date(2026, 8, 11, 11, 0, 0, 0, time.UTC))
	if err := first.Complete("idem-a", token, record); err != nil {
		t.Fatal(err)
	}
	replayedRecord, replayed, replayToken, err := second.Begin("idem-a", time.Minute)
	if err != nil || !replayed || replayToken != "" || replayedRecord.Evidence.ExecutionID != "exec-idem" {
		t.Fatalf("completed idempotency replay = %#v replayed=%v token=%q err=%v", replayedRecord, replayed, replayToken, err)
	}

	_, _, abortToken, err := first.Begin("idem-b", time.Minute)
	if err != nil || abortToken == "" {
		t.Fatalf("abort begin token=%q err=%v", abortToken, err)
	}
	if err := first.Abort("idem-b", abortToken); err != nil {
		t.Fatal(err)
	}
	if _, replayed, nextToken, err := second.Begin("idem-b", time.Minute); err != nil || replayed || nextToken == "" {
		t.Fatalf("aborted idempotency was not claimable again: replayed=%v token=%q err=%v", replayed, nextToken, err)
	}
}

func testAuditRecord(executionID string, recordedAt time.Time) audit.Record {
	return audit.Record{
		Evidence: audit.Evidence{
			ExecutionID: executionID, Command: "test.echo", RequestHash: "request",
			PolicyDecision:  policy.Decision{Allowed: true, Reason: "allowed"},
			TargetReference: "test://target", ResultHash: "result", RecordedAt: recordedAt,
		},
		Result: map[string]any{"ok": true},
	}
}

type redisCASTestServer struct {
	listener net.Listener
	mu       sync.Mutex
	values   map[string]string
	epochs   map[string]int64
}

func newRedisCASTestServer(t *testing.T) *redisCASTestServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &redisCASTestServer{listener: listener, values: make(map[string]string), epochs: make(map[string]int64)}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go server.handle(connection)
		}
	}()
	return server
}

func (s *redisCASTestServer) address() string {
	return s.listener.Addr().String()
}

func (s *redisCASTestServer) handle(connection net.Conn) {
	defer connection.Close()
	arguments, err := readRESPArray(bufio.NewReader(connection))
	if err != nil || len(arguments) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch strings.ToUpper(arguments[0]) {
	case "GET":
		if len(arguments) < 2 || s.values[arguments[1]] == "" {
			writeRESPNull(connection)
			return
		}
		writeRESPString(connection, s.values[arguments[1]])
	case "SET":
		if len(arguments) >= 3 {
			s.values[arguments[1]] = arguments[2]
		}
		writeRESPSimple(connection, "OK")
	case "PSETEX":
		if len(arguments) >= 4 {
			s.values[arguments[1]] = arguments[3]
		}
		writeRESPSimple(connection, "OK")
	case "DEL":
		if len(arguments) >= 2 {
			delete(s.values, arguments[1])
			writeRESPInteger(connection, 1)
			return
		}
		writeRESPInteger(connection, 0)
	case "INCR":
		if len(arguments) >= 2 {
			s.epochs[arguments[1]]++
			writeRESPInteger(connection, s.epochs[arguments[1]])
			return
		}
		writeRESPInteger(connection, 0)
	case "PTTL":
		writeRESPInteger(connection, 10000)
	case "EVAL":
		s.handleEval(connection, arguments)
	default:
		writeRESPError(connection, "unsupported command")
	}
}

func (s *redisCASTestServer) handleEval(connection net.Conn, arguments []string) {
	if len(arguments) < 2 {
		writeRESPError(connection, "invalid eval")
		return
	}
	script := arguments[1]
	if strings.Contains(script, "cjson.decode(ARGV[2])") {
		if len(arguments) < 6 {
			writeRESPError(connection, "invalid cas eval")
			return
		}
		key, expectedText, state := arguments[3], arguments[4], arguments[5]
		expected, _ := strconv.ParseInt(expectedText, 10, 64)
		version := int64(0)
		if current := s.values[key]; current != "" {
			var envelope struct {
				Version int64 `json:"version"`
			}
			_ = json.Unmarshal([]byte(current), &envelope)
			version = envelope.Version
		}
		if version != expected {
			writeRESPArray(connection, []string{"conflict", strconv.FormatInt(version, 10)})
			return
		}
		next := version + 1
		s.values[key] = `{"version":` + strconv.FormatInt(next, 10) + `,"state":` + state + `}`
		writeRESPArray(connection, []string{"ok", strconv.FormatInt(next, 10)})
		return
	}
	if strings.Contains(script, "return {'claimed',ARGV[3]}") {
		s.handleIdempotencyBegin(connection, arguments)
		return
	}
	if strings.Contains(script, "parsed.token~=ARGV[1]") {
		s.handleIdempotencyComplete(connection, arguments)
		return
	}
	if strings.Contains(script, "redis.call('DEL',KEYS[1])") {
		s.handleIdempotencyAbort(connection, arguments)
		return
	}
	writeRESPError(connection, "unsupported eval")
}

func (s *redisCASTestServer) handleIdempotencyBegin(connection net.Conn, arguments []string) {
	if len(arguments) < 7 {
		writeRESPError(connection, "invalid idempotency begin")
		return
	}
	key, entry, token := arguments[3], arguments[4], arguments[6]
	if current := s.values[key]; current != "" {
		var parsed struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal([]byte(current), &parsed)
		if parsed.Status == "completed" {
			writeRESPArray(connection, []string{"completed", current})
			return
		}
		writeRESPArray(connection, []string{"pending"})
		return
	}
	s.values[key] = entry
	writeRESPArray(connection, []string{"claimed", token})
}

func (s *redisCASTestServer) handleIdempotencyComplete(connection net.Conn, arguments []string) {
	if len(arguments) < 6 {
		writeRESPError(connection, "invalid idempotency complete")
		return
	}
	key, token, entry := arguments[3], arguments[4], arguments[5]
	current := s.values[key]
	if current == "" {
		writeRESPArray(connection, []string{"missing"})
		return
	}
	var parsed struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	_ = json.Unmarshal([]byte(current), &parsed)
	if parsed.Status == "completed" {
		writeRESPArray(connection, []string{"completed"})
		return
	}
	if parsed.Token != token {
		writeRESPArray(connection, []string{"pending"})
		return
	}
	s.values[key] = entry
	writeRESPArray(connection, []string{"ok"})
}

func (s *redisCASTestServer) handleIdempotencyAbort(connection net.Conn, arguments []string) {
	if len(arguments) < 5 {
		writeRESPError(connection, "invalid idempotency abort")
		return
	}
	key, token := arguments[3], arguments[4]
	current := s.values[key]
	if current == "" {
		writeRESPArray(connection, []string{"missing"})
		return
	}
	var parsed struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	_ = json.Unmarshal([]byte(current), &parsed)
	if parsed.Status == "pending" && parsed.Token == token {
		delete(s.values, key)
		writeRESPArray(connection, []string{"ok"})
		return
	}
	writeRESPArray(connection, []string{"ignored"})
}

func readRESPArray(reader *bufio.Reader) ([]string, error) {
	prefix, err := reader.ReadByte()
	if err != nil || prefix != '*' {
		return nil, err
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	count, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, count)
	for range count {
		if _, err := reader.ReadByte(); err != nil {
			return nil, err
		}
		lengthText, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		length, err := strconv.Atoi(strings.TrimSpace(lengthText))
		if err != nil {
			return nil, err
		}
		value := make([]byte, length+2)
		if _, err := reader.Read(value); err != nil {
			return nil, err
		}
		result = append(result, string(value[:length]))
	}
	return result, nil
}

func writeRESPArray(connection net.Conn, values []string) {
	_, _ = connection.Write([]byte("*" + strconv.Itoa(len(values)) + "\r\n"))
	for _, value := range values {
		writeRESPBulk(connection, value)
	}
}

func writeRESPBulk(connection net.Conn, value string) {
	_, _ = connection.Write([]byte("$" + strconv.Itoa(len(value)) + "\r\n" + value + "\r\n"))
}

func writeRESPString(connection net.Conn, value string) {
	writeRESPBulk(connection, value)
}

func writeRESPSimple(connection net.Conn, value string) {
	_, _ = connection.Write([]byte("+" + value + "\r\n"))
}

func writeRESPInteger(connection net.Conn, value int64) {
	_, _ = connection.Write([]byte(":" + strconv.FormatInt(value, 10) + "\r\n"))
}

func writeRESPNull(connection net.Conn) {
	_, _ = connection.Write([]byte("$-1\r\n"))
}

func writeRESPError(connection net.Conn, value string) {
	_, _ = connection.Write([]byte("-ERR " + value + "\r\n"))
}
