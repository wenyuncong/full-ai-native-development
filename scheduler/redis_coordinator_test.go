package scheduler

import (
	"bufio"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRedisCoordinatorFencesAndRenewsWithAtomicLease(t *testing.T) {
	server := newRedisLeaseTestServer(t)
	coordinator := RedisCoordinator{Address: server.address()}
	now := time.Date(2026, 8, 10, 3, 0, 0, 0, time.UTC)

	first, err := coordinator.Acquire("node-a", 10*time.Second, now)
	if err != nil || first.NodeID != "node-a" || first.Epoch != 1 {
		t.Fatalf("acquire node-a = %#v, err = %v", first, err)
	}
	if _, err := coordinator.Acquire("node-b", 10*time.Second, now.Add(time.Second)); err != ErrNotCoordinator {
		t.Fatalf("node-b must be fenced while node-a is active, got %v", err)
	}
	renewed, err := coordinator.Renew("node-a", first.Epoch, 10*time.Second, now.Add(2*time.Second))
	if err != nil || renewed.Epoch != first.Epoch {
		t.Fatalf("renew node-a = %#v, err = %v", renewed, err)
	}
	server.expire()
	takeover, err := coordinator.Acquire("node-b", 10*time.Second, now.Add(12*time.Second))
	if err != nil || takeover.NodeID != "node-b" || takeover.Epoch != 2 {
		t.Fatalf("takeover node-b = %#v, err = %v", takeover, err)
	}
	if _, err := coordinator.Renew("node-a", first.Epoch, 10*time.Second, now.Add(13*time.Second)); err != ErrNotCoordinator {
		t.Fatalf("former owner renewal must be fenced, got %v", err)
	}
}

type redisLeaseTestServer struct {
	listener net.Listener
	mu       sync.Mutex
	value    string
	epoch    int64
}

func newRedisLeaseTestServer(t *testing.T) *redisLeaseTestServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &redisLeaseTestServer{listener: listener}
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

func (s *redisLeaseTestServer) address() string {
	return s.listener.Addr().String()
}

func (s *redisLeaseTestServer) expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = ""
}

func (s *redisLeaseTestServer) handle(connection net.Conn) {
	defer connection.Close()
	reader := bufio.NewReader(connection)
	arguments, err := readTestRESPArray(reader)
	if err != nil || len(arguments) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch arguments[0] {
	case "EVAL":
		node := arguments[5]
		updated := arguments[6]
		if strings.Contains(arguments[1], "INCR") {
			if s.value == "" {
				s.epoch++
				s.value = node + "|" + strconv.FormatInt(s.epoch, 10) + "|" + updated
				writeTestRESPArray(connection, []string{"ok", strconv.FormatInt(s.epoch, 10), updated})
				return
			}
			currentNode, currentEpoch, _, _ := parseTestOwnership(s.value)
			if currentNode == node {
				s.value = node + "|" + currentEpoch + "|" + updated
				writeTestRESPArray(connection, []string{"ok", currentEpoch, updated})
				return
			}
			writeTestRESPArray(connection, []string{"fenced", currentNode, currentEpoch})
			return
		}
		if s.value == "" {
			writeTestRESPArray(connection, []string{"fenced"})
			return
		}
		currentNode, currentEpoch, _, _ := parseTestOwnership(s.value)
		if currentNode != node || currentEpoch != arguments[8] {
			writeTestRESPArray(connection, []string{"fenced", currentNode, currentEpoch})
			return
		}
		s.value = node + "|" + currentEpoch + "|" + updated
		writeTestRESPArray(connection, []string{"ok", currentEpoch, updated})
	case "GET":
		if s.value == "" {
			_, _ = connection.Write([]byte("$-1\r\n"))
			return
		}
		_, _ = connection.Write([]byte("$" + strconv.Itoa(len(s.value)) + "\r\n" + s.value + "\r\n"))
	case "PTTL":
		_, _ = connection.Write([]byte(":10000\r\n"))
	}
}

func parseTestOwnership(value string) (string, string, string, bool) {
	node, remainder, found := strings.Cut(value, "|")
	if !found {
		return "", "", "", false
	}
	epoch, updated, found := strings.Cut(remainder, "|")
	return node, epoch, updated, found
}

func readTestRESPArray(reader *bufio.Reader) ([]string, error) {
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

func writeTestRESPArray(connection net.Conn, values []string) {
	_, _ = connection.Write([]byte("*" + strconv.Itoa(len(values)) + "\r\n"))
	for _, value := range values {
		_, _ = connection.Write([]byte("$" + strconv.Itoa(len(value)) + "\r\n" + value + "\r\n"))
	}
}
