package scheduler

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// RedisCoordinator uses atomic Redis Lua scripts for the Scheduler writer
// lease. Scheduler task persistence remains a separate concern: enabling this
// adapter alone must not be described as multi-node Scheduler HA.
type RedisCoordinator struct {
	Address  string
	Key      string
	Password string
	TLS      bool
	Dial     func(network, address string, timeout time.Duration) (net.Conn, error)
}

func (c RedisCoordinator) Mode() string {
	return "redis-lease"
}

func (c RedisCoordinator) Acquire(nodeID string, ttl time.Duration, at time.Time) (Ownership, error) {
	at, err := validateCoordinatorInput(strings.TrimSpace(nodeID), ttl, at)
	if err != nil {
		return Ownership{}, err
	}
	return c.evalOwnership(
		`local value=redis.call('GET',KEYS[1])
if not value then
  local epoch=redis.call('INCR',KEYS[2])
  redis.call('PSETEX',KEYS[1],ARGV[3],ARGV[1]..'|'..epoch..'|'..ARGV[2])
  return {'ok',tostring(epoch),ARGV[2]}
end
local node,epoch,updated=string.match(value,'^([^|]+)|([^|]+)|(.+)$')
if node==ARGV[1] then
  redis.call('PSETEX',KEYS[1],ARGV[3],ARGV[1]..'|'..epoch..'|'..ARGV[2])
  return {'ok',epoch,ARGV[2]}
end
return {'fenced',node,epoch}`,
		nodeID, 0, ttl, at,
	)
}

func (c RedisCoordinator) Renew(nodeID string, epoch int64, ttl time.Duration, at time.Time) (Ownership, error) {
	at, err := validateCoordinatorInput(strings.TrimSpace(nodeID), ttl, at)
	if err != nil {
		return Ownership{}, err
	}
	if epoch < 1 {
		return Ownership{}, ErrNotCoordinator
	}
	return c.evalOwnership(
		`local value=redis.call('GET',KEYS[1])
if not value then return {'fenced'} end
local node,currentEpoch,updated=string.match(value,'^([^|]+)|([^|]+)|(.+)$')
if node~=ARGV[1] or currentEpoch~=ARGV[4] then return {'fenced',node,currentEpoch} end
redis.call('PSETEX',KEYS[1],ARGV[3],ARGV[1]..'|'..currentEpoch..'|'..ARGV[2])
return {'ok',currentEpoch,ARGV[2]}`,
		nodeID, epoch, ttl, at,
	)
}

func (c RedisCoordinator) Current(at time.Time) (Ownership, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	reply, err := c.command([]string{"GET", c.key()})
	if err != nil {
		return Ownership{}, err
	}
	if reply == "" {
		return Ownership{}, nil
	}
	node, remainder, found := strings.Cut(reply, "|")
	if !found {
		return Ownership{}, errors.New("Redis scheduler ownership record is malformed")
	}
	epochText, updatedText, found := strings.Cut(remainder, "|")
	if !found {
		return Ownership{}, errors.New("Redis scheduler ownership record is malformed")
	}
	epoch, err := strconv.ParseInt(epochText, 10, 64)
	if err != nil {
		return Ownership{}, fmt.Errorf("parse Redis scheduler epoch: %w", err)
	}
	updated, err := time.Parse(time.RFC3339Nano, updatedText)
	if err != nil {
		return Ownership{}, fmt.Errorf("parse Redis scheduler update time: %w", err)
	}
	ttlReply, err := c.command([]string{"PTTL", c.key()})
	if err != nil {
		return Ownership{}, err
	}
	remaining, err := strconv.ParseInt(ttlReply, 10, 64)
	if err != nil || remaining <= 0 {
		return Ownership{}, nil
	}
	value := Ownership{NodeID: node, Epoch: epoch, UpdatedAt: updated, ExpiresAt: at.Add(time.Duration(remaining) * time.Millisecond)}
	if err := value.Validate(); err != nil {
		return Ownership{}, err
	}
	return value, nil
}

func (c RedisCoordinator) evalOwnership(script, nodeID string, epoch int64, ttl time.Duration, at time.Time) (Ownership, error) {
	if strings.TrimSpace(c.Address) == "" {
		return Ownership{}, errors.New("Redis scheduler coordinator requires an address")
	}
	arguments := []string{"EVAL", script, "2", c.key(), c.epochKey(), nodeID, at.UTC().Format(time.RFC3339Nano), strconv.FormatInt(ttl.Milliseconds(), 10)}
	if epoch > 0 {
		arguments = append(arguments, strconv.FormatInt(epoch, 10))
	} else {
		arguments = append(arguments, "")
	}
	reply, err := c.arrayCommand(arguments)
	if err != nil {
		return Ownership{}, err
	}
	if len(reply) == 0 || reply[0] != "ok" {
		return Ownership{}, ErrNotCoordinator
	}
	parsedEpoch, err := strconv.ParseInt(reply[1], 10, 64)
	if err != nil {
		return Ownership{}, fmt.Errorf("parse Redis scheduler epoch: %w", err)
	}
	updated, err := time.Parse(time.RFC3339Nano, reply[2])
	if err != nil {
		return Ownership{}, fmt.Errorf("parse Redis scheduler update time: %w", err)
	}
	value := Ownership{NodeID: nodeID, Epoch: parsedEpoch, UpdatedAt: updated, ExpiresAt: updated.Add(ttl)}
	if err := value.Validate(); err != nil {
		return Ownership{}, err
	}
	return value, nil
}

func (c RedisCoordinator) key() string {
	if value := strings.TrimSpace(c.Key); value != "" {
		return value
	}
	return "ai-development-kernel:scheduler:ownership"
}

func (c RedisCoordinator) KeyName() string {
	return c.key()
}

func (c RedisCoordinator) epochKey() string {
	return c.key() + ":epoch"
}

func (c RedisCoordinator) Command(arguments []string) (string, error) {
	return c.command(arguments)
}

func (c RedisCoordinator) command(arguments []string) (string, error) {
	connection, err := c.connect()
	if err != nil {
		return "", err
	}
	defer connection.Close()
	if err := writeRESP(connection, arguments); err != nil {
		return "", err
	}
	return readRESPString(bufio.NewReader(connection))
}

func (c RedisCoordinator) ArrayCommand(arguments []string) ([]string, error) {
	return c.arrayCommand(arguments)
}

func (c RedisCoordinator) arrayCommand(arguments []string) ([]string, error) {
	connection, err := c.connect()
	if err != nil {
		return nil, err
	}
	defer connection.Close()
	if err := writeRESP(connection, arguments); err != nil {
		return nil, err
	}
	return readRESPArray(bufio.NewReader(connection))
}

func (c RedisCoordinator) connect() (net.Conn, error) {
	dial := c.Dial
	if dial == nil {
		dial = net.DialTimeout
	}
	connection, err := dial("tcp", c.Address, 5*time.Second)
	if err != nil {
		return nil, err
	}
	if c.TLS {
		connection = tls.Client(connection, &tls.Config{ServerName: strings.Split(c.Address, ":")[0], MinVersion: tls.VersionTLS12})
	}
	if err := connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		connection.Close()
		return nil, err
	}
	if strings.TrimSpace(c.Password) != "" {
		if err := writeRESP(connection, []string{"AUTH", c.Password}); err != nil {
			connection.Close()
			return nil, err
		}
		if _, err := readRESPString(bufio.NewReader(connection)); err != nil {
			connection.Close()
			return nil, err
		}
	}
	return connection, nil
}

func writeRESP(connection net.Conn, arguments []string) error {
	if _, err := fmt.Fprintf(connection, "*%d\r\n", len(arguments)); err != nil {
		return err
	}
	for _, argument := range arguments {
		if _, err := fmt.Fprintf(connection, "$%d\r\n%s\r\n", len(argument), argument); err != nil {
			return err
		}
	}
	return nil
}

func readRESPString(reader *bufio.Reader) (string, error) {
	prefix, err := reader.ReadByte()
	if err != nil {
		return "", err
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimSuffix(line, "\r\n")
	switch prefix {
	case '+', ':':
		return line, nil
	case '$':
		length, err := strconv.Atoi(line)
		if err != nil {
			return "", err
		}
		if length < 0 {
			return "", nil
		}
		value := make([]byte, length+2)
		if _, err := reader.Read(value); err != nil {
			return "", err
		}
		return string(value[:length]), nil
	case '-':
		return "", errors.New("Redis: " + line)
	default:
		return "", fmt.Errorf("unsupported Redis response %q", prefix)
	}
}

func readRESPArray(reader *bufio.Reader) ([]string, error) {
	prefix, err := reader.ReadByte()
	if err != nil {
		return nil, err
	}
	if prefix == '-' {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			return nil, readErr
		}
		return nil, errors.New("Redis: " + strings.TrimSpace(line))
	}
	if prefix != '*' {
		return nil, fmt.Errorf("expected Redis array, got %q", prefix)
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
		value, err := readRESPString(reader)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, nil
}
