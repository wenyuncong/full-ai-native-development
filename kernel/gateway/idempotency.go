package gateway

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
)

var ErrIdempotencyInProgress = errors.New("command idempotency key is already in progress")

type IdempotencyStore interface {
	Begin(key string, ttl time.Duration) (audit.Record, bool, string, error)
	Complete(key string, token string, record audit.Record) error
	Abort(key string, token string) error
	Mode() string
}

type RedisIdempotencyStore struct {
	Client scheduler.RedisCoordinator
	Key    string
}

type redisIdempotencyEntry struct {
	Status    string       `json:"status"`
	Token     string       `json:"token,omitempty"`
	Record    audit.Record `json:"record,omitempty"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

func (s RedisIdempotencyStore) Mode() string {
	return "redis-claim"
}

func (s RedisIdempotencyStore) Begin(key string, ttl time.Duration) (audit.Record, bool, string, error) {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	token, err := newIdempotencyToken()
	if err != nil {
		return audit.Record{}, false, "", err
	}
	entry := redisIdempotencyEntry{Status: "pending", Token: token, UpdatedAt: time.Now().UTC()}
	encodedEntry, err := json.Marshal(entry)
	if err != nil {
		return audit.Record{}, false, "", err
	}
	reply, err := s.Client.ArrayCommand([]string{
		"EVAL",
		`local current=redis.call('GET',KEYS[1])
if current then
  local parsed=cjson.decode(current)
  if parsed.status=='completed' then return {'completed',current} end
  return {'pending'}
end
redis.call('PSETEX',KEYS[1],ARGV[2],ARGV[1])
return {'claimed',ARGV[3]}`,
		"1", s.key(key), string(encodedEntry), strconv.FormatInt(ttl.Milliseconds(), 10), token,
	})
	if err != nil {
		return audit.Record{}, false, "", err
	}
	if len(reply) == 0 {
		return audit.Record{}, false, "", errors.New("Redis idempotency claim returned an empty response")
	}
	switch reply[0] {
	case "claimed":
		if len(reply) < 2 {
			return audit.Record{}, false, "", errors.New("Redis idempotency claim returned no token")
		}
		return audit.Record{}, false, reply[1], nil
	case "completed":
		if len(reply) < 2 {
			return audit.Record{}, false, "", errors.New("Redis idempotency replay returned no record")
		}
		var completed redisIdempotencyEntry
		if err := json.Unmarshal([]byte(reply[1]), &completed); err != nil {
			return audit.Record{}, false, "", fmt.Errorf("decode Redis idempotency record: %w", err)
		}
		return completed.Record, true, "", nil
	case "pending":
		return audit.Record{}, false, "", ErrIdempotencyInProgress
	default:
		return audit.Record{}, false, "", fmt.Errorf("unsupported Redis idempotency status %q", reply[0])
	}
}

func (s RedisIdempotencyStore) Complete(key string, token string, record audit.Record) error {
	entry := redisIdempotencyEntry{Status: "completed", Record: record, UpdatedAt: time.Now().UTC()}
	encodedEntry, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	reply, err := s.Client.ArrayCommand([]string{
		"EVAL",
		`local current=redis.call('GET',KEYS[1])
if not current then return {'missing'} end
local parsed=cjson.decode(current)
if parsed.status=='completed' then return {'completed'} end
if parsed.token~=ARGV[1] then return {'pending'} end
redis.call('SET',KEYS[1],ARGV[2])
return {'ok'}`,
		"1", s.key(key), token, string(encodedEntry),
	})
	if err != nil {
		return err
	}
	if len(reply) == 0 || reply[0] != "ok" {
		return ErrIdempotencyInProgress
	}
	return nil
}

func (s RedisIdempotencyStore) Abort(key string, token string) error {
	reply, err := s.Client.ArrayCommand([]string{
		"EVAL",
		`local current=redis.call('GET',KEYS[1])
if not current then return {'missing'} end
local parsed=cjson.decode(current)
if parsed.status=='pending' and parsed.token==ARGV[1] then
  redis.call('DEL',KEYS[1])
  return {'ok'}
end
return {'ignored'}`,
		"1", s.key(key), token,
	})
	if err != nil {
		return err
	}
	if len(reply) == 0 {
		return errors.New("Redis idempotency abort returned an empty response")
	}
	return nil
}

func (s RedisIdempotencyStore) key(idempotencyKey string) string {
	prefix := strings.TrimSpace(s.Key)
	if prefix == "" {
		prefix = s.Client.KeyName() + ":idempotency"
	}
	return prefix + ":" + idempotencyKey
}

func newIdempotencyToken() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}
