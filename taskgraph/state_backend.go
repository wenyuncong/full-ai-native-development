package taskgraph

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
)

var ErrStateConflict = errors.New("TaskGraph shared state version conflict")

type StateBackend interface {
	Load() (persisted, int64, error)
	Save(expectedVersion int64, value persisted) (int64, error)
	Mode() string
}

type RedisStateBackend struct {
	Client scheduler.RedisCoordinator
	Key    string
}

type redisPersistedState struct {
	Version int64     `json:"version"`
	State   persisted `json:"state"`
}

func (b RedisStateBackend) Mode() string {
	return "redis-cas"
}

func (b RedisStateBackend) key() string {
	if strings.TrimSpace(b.Key) != "" {
		return b.Key
	}
	return b.Client.KeyName() + ":taskgraph-state"
}

func (b RedisStateBackend) Load() (persisted, int64, error) {
	raw, err := b.Client.Command([]string{"GET", b.key()})
	if err != nil {
		return persisted{}, 0, err
	}
	if strings.TrimSpace(raw) == "" {
		return persisted{}, 0, nil
	}
	var envelope redisPersistedState
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return persisted{}, 0, fmt.Errorf("decode Redis TaskGraph state: %w", err)
	}
	return envelope.State, envelope.Version, nil
}

func (b RedisStateBackend) Save(expectedVersion int64, value persisted) (int64, error) {
	encodedState, err := json.Marshal(value)
	if err != nil {
		return 0, err
	}
	reply, err := b.Client.ArrayCommand([]string{
		"EVAL",
		`local current=redis.call('GET',KEYS[1])
local version=0
if current then version=cjson.decode(current).version end
if version~=tonumber(ARGV[1]) then return {'conflict',tostring(version)} end
local next=version+1
redis.call('SET',KEYS[1],cjson.encode({version=next,state=cjson.decode(ARGV[2])}))
return {'ok',tostring(next)}`,
		"1", b.key(), strconv.FormatInt(expectedVersion, 10), string(encodedState),
	})
	if err != nil {
		return 0, err
	}
	if len(reply) < 2 || reply[0] != "ok" {
		return 0, ErrStateConflict
	}
	version, err := strconv.ParseInt(reply[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse Redis TaskGraph state version: %w", err)
	}
	return version, nil
}
