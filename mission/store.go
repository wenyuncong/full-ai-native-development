package mission

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Store struct {
	mu       sync.RWMutex
	root     string
	missions map[string]Mission
	events   map[string][]Event
	outbox   map[string]uint64
	watchers map[string]map[chan Event]struct{}
	backend  StateBackend
	version  int64
}

func NewStore() *Store {
	return &Store{
		missions: make(map[string]Mission),
		events:   make(map[string][]Event),
		outbox:   make(map[string]uint64),
		watchers: make(map[string]map[chan Event]struct{}),
	}
}

func NewPersistentStore(root string) (*Store, error) {
	return NewPersistentStoreWithBackend(root, nil)
}

func NewPersistentStoreWithBackend(root string, backend StateBackend) (*Store, error) {
	store := NewStore()
	store.root = strings.TrimSpace(root)
	store.backend = backend
	if store.root == "" {
		if backend != nil {
			if err := store.refreshBackendLocked(); err != nil {
				return nil, err
			}
		}
		return store, nil
	}
	if err := os.MkdirAll(store.root, 0o755); err != nil {
		return nil, err
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	if backend != nil {
		if err := store.refreshBackendLocked(); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *Store) StatePersistenceMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.backend != nil {
		return s.backend.Mode()
	}
	return "local-json"
}

func (s *Store) Create(input Mission) (Mission, error) {
	if input.Status == "" {
		input.Status = StatusDraft
	}
	if input.CreatedAt.IsZero() {
		input.CreatedAt = time.Now().UTC()
	}
	input.UpdatedAt = input.CreatedAt
	input.Version = 1
	if err := input.Validate(); err != nil {
		return Mission{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Mission{}, err
	}
	if _, found := s.missions[input.MissionID]; found {
		return Mission{}, fmt.Errorf("%w: %s", ErrDuplicateEvent, input.MissionID)
	}
	event := Event{
		EventID: newEventID(input.MissionID, 1, input.CreatedAt), Sequence: 1, MissionID: input.MissionID,
		Type: EventMissionCreated, At: input.CreatedAt, Payload: missionPayload(input),
	}
	if err := s.appendLocked(event); err != nil {
		return Mission{}, err
	}
	s.applyLocked(event)
	return cloneMission(s.missions[input.MissionID]), nil
}

func (s *Store) Find(missionID string) (Mission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Mission{}, err
	}
	value, found := s.missions[missionID]
	if !found {
		return Mission{}, ErrMissionNotFound
	}
	return cloneMission(value), nil
}

func (s *Store) List() []Mission {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	result := make([]Mission, 0, len(s.missions))
	for _, value := range s.missions {
		result = append(result, cloneMission(value))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

func (s *Store) ChangeStatus(missionID string, next Status, at time.Time) (Mission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Mission{}, err
	}
	current, found := s.missions[missionID]
	if !found {
		return Mission{}, ErrMissionNotFound
	}
	if !CanTransition(current.Status, next) {
		return Mission{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, current.Status, next)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	event := Event{
		EventID:   newEventID(missionID, uint64(len(s.events[missionID])+1), at),
		Sequence:  uint64(len(s.events[missionID]) + 1),
		MissionID: missionID, Type: EventStatusChanged, At: at,
		Payload: map[string]any{"status": string(next)},
	}
	if err := s.appendLocked(event); err != nil {
		return Mission{}, err
	}
	s.applyLocked(event)
	return cloneMission(s.missions[missionID]), nil
}

func (s *Store) LinkConversation(link ConversationLink) (Mission, error) {
	if strings.TrimSpace(link.ConversationLinkID) == "" || strings.TrimSpace(link.ConversationID) == "" ||
		strings.TrimSpace(link.Channel) == "" {
		return Mission{}, fmt.Errorf("%w: conversation link fields are required", ErrInvalidMission)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Mission{}, err
	}
	current, found := s.missions[link.MissionID]
	if !found {
		return Mission{}, ErrMissionNotFound
	}
	for _, existing := range current.ConversationLinks {
		if existing.ConversationLinkID == link.ConversationLinkID {
			return cloneMission(current), nil
		}
	}
	if link.CreatedAt.IsZero() {
		link.CreatedAt = time.Now().UTC()
	}
	event := Event{
		EventID:   newEventID(link.MissionID, uint64(len(s.events[link.MissionID])+1), link.CreatedAt),
		Sequence:  uint64(len(s.events[link.MissionID]) + 1),
		MissionID: link.MissionID, Type: EventConversationLinked, At: link.CreatedAt,
		Payload: map[string]any{"link": link},
	}
	if err := s.appendLocked(event); err != nil {
		return Mission{}, err
	}
	s.applyLocked(event)
	return cloneMission(s.missions[link.MissionID]), nil
}

func (s *Store) LinkTaskGraph(missionID, taskGraphID string, at time.Time) (Mission, error) {
	if strings.TrimSpace(taskGraphID) == "" {
		return Mission{}, fmt.Errorf("%w: taskGraphId is required", ErrInvalidMission)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Mission{}, err
	}
	if _, found := s.missions[missionID]; !found {
		return Mission{}, ErrMissionNotFound
	}
	for _, existing := range s.missions[missionID].TaskGraphIDs {
		if existing == taskGraphID {
			return cloneMission(s.missions[missionID]), nil
		}
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	event := Event{
		EventID:   newEventID(missionID, uint64(len(s.events[missionID])+1), at),
		Sequence:  uint64(len(s.events[missionID]) + 1),
		MissionID: missionID, Type: EventTaskGraphLinked, At: at,
		Payload: map[string]any{"taskGraphId": taskGraphID},
	}
	if err := s.appendLocked(event); err != nil {
		return Mission{}, err
	}
	s.applyLocked(event)
	return cloneMission(s.missions[missionID]), nil
}

// LinkPersistedTaskGraph ensures a Mission can only link a TaskGraph whose
// durable definition declares that same Mission as owner.
func (s *Store) LinkPersistedTaskGraph(
	missionID string,
	taskGraphID string,
	owns func(string, string) bool,
	at time.Time,
) (Mission, error) {
	if owns == nil || !owns(missionID, taskGraphID) {
		return Mission{}, fmt.Errorf("%w: TaskGraph %q is not owned by Mission %q", ErrInvalidMission, taskGraphID, missionID)
	}
	return s.LinkTaskGraph(missionID, taskGraphID, at)
}

func (s *Store) Events(missionID string) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return nil, err
	}
	if _, found := s.missions[missionID]; !found {
		return nil, ErrMissionNotFound
	}
	result := append([]Event(nil), s.events[missionID]...)
	return result, nil
}

// EventsAfter returns durable events after the supplied exclusive cursor.
// A reconnecting Host must reconcile the received events with its aggregate
// projection, because notifications can be delivered at least once.
func (s *Store) EventsAfter(missionID string, afterSequence uint64) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return nil, err
	}
	if _, found := s.missions[missionID]; !found {
		return nil, ErrMissionNotFound
	}
	events := s.events[missionID]
	if afterSequence >= uint64(len(events)) {
		return []Event{}, nil
	}
	return append([]Event(nil), events[afterSequence:]...), nil
}

// RecordExecutionUpdate appends a display-safe TaskRun lifecycle record to the
// owning Mission journal. It does not alter Mission status.
func (s *Store) RecordExecutionUpdate(
	missionID string,
	update ExecutionUpdate,
	at time.Time,
) error {
	if strings.TrimSpace(update.TaskGraphID) == "" || strings.TrimSpace(update.TaskID) == "" ||
		strings.TrimSpace(update.Role) == "" || strings.TrimSpace(update.Status) == "" ||
		strings.TrimSpace(update.Lifecycle) == "" || update.Attempt < 1 {
		return fmt.Errorf("%w: execution update fields are incomplete", ErrInvalidMission)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return err
	}
	if _, found := s.missions[missionID]; !found {
		return ErrMissionNotFound
	}
	event := Event{
		EventID:   newEventID(missionID, uint64(len(s.events[missionID])+1), at),
		Sequence:  uint64(len(s.events[missionID]) + 1),
		MissionID: missionID,
		Type:      EventExecutionUpdated,
		At:        at,
		Payload:   map[string]any{"execution": update},
	}
	if err := s.appendLocked(event); err != nil {
		return err
	}
	s.applyLocked(event)
	return nil
}

// RecordTaskEntry appends a governed user work request to a Mission journal.
// The entry is durable input for a planner/runtime; it does not schedule work.
func (s *Store) RecordTaskEntry(
	missionID string,
	entry TaskEntryRequest,
	at time.Time,
) error {
	if strings.TrimSpace(entry.EntryID) == "" || strings.TrimSpace(entry.Text) == "" {
		return fmt.Errorf("%w: task entry fields are incomplete", ErrInvalidMission)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return err
	}
	if _, found := s.missions[missionID]; !found {
		return ErrMissionNotFound
	}
	event := Event{
		EventID:   newEventID(missionID, uint64(len(s.events[missionID])+1), at),
		Sequence:  uint64(len(s.events[missionID]) + 1),
		MissionID: missionID,
		Type:      EventTaskEntryRequested,
		At:        at,
		Payload:   map[string]any{"entry": entry},
	}
	if err := s.appendLocked(event); err != nil {
		return err
	}
	s.applyLocked(event)
	return nil
}

// Subscribe creates an in-process notification stream for newly appended
// events. Durable replay always comes from Events; subscribers must tolerate
// reconnects and read by sequence.
func (s *Store) Subscribe(missionID string) (<-chan Event, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return nil, nil, err
	}
	if _, found := s.missions[missionID]; !found {
		return nil, nil, ErrMissionNotFound
	}
	channel := make(chan Event, 16)
	if s.watchers[missionID] == nil {
		s.watchers[missionID] = make(map[chan Event]struct{})
	}
	s.watchers[missionID][channel] = struct{}{}
	cancel := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if watchers := s.watchers[missionID]; watchers != nil {
			delete(watchers, channel)
			if len(watchers) == 0 {
				delete(s.watchers, missionID)
			}
		}
	}
	return channel, cancel, nil
}

// PendingOutbox returns durable events that have not been acknowledged by a
// downstream projector or dispatcher. Delivery is at-least-once by design.
func (s *Store) PendingOutbox(missionID string, limit int) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return nil, err
	}
	if _, found := s.missions[missionID]; !found {
		return nil, ErrMissionNotFound
	}
	if limit < 1 {
		limit = len(s.events[missionID])
	}
	delivered := s.outbox[missionID]
	result := make([]Event, 0, limit)
	for _, event := range s.events[missionID] {
		if event.Sequence <= delivered {
			continue
		}
		result = append(result, event)
		if len(result) == limit {
			break
		}
	}
	return result, nil
}

// MarkOutboxDelivered persists a monotonic consumer checkpoint. It never
// mutates the append-only Mission event journal.
func (s *Store) MarkOutboxDelivered(missionID string, sequence uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return err
	}
	if _, found := s.missions[missionID]; !found {
		return ErrMissionNotFound
	}
	if sequence < s.outbox[missionID] || sequence > uint64(len(s.events[missionID])) {
		return ErrSequenceConflict
	}
	s.outbox[missionID] = sequence
	return s.persistOutboxLocked()
}

func (s *Store) appendLocked(event Event) error {
	if event.Sequence != uint64(len(s.events[event.MissionID])+1) {
		return ErrSequenceConflict
	}
	if s.root == "" {
		s.events[event.MissionID] = append(s.events[event.MissionID], event)
		s.notifyLocked(event)
		if s.backend != nil {
			return s.persistStateLocked()
		}
		return nil
	}
	path := filepath.Join(s.root, safeFileName(event.MissionID)+".jsonl")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(event)
	if err == nil {
		_, err = file.Write(append(encoded, '\n'))
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	s.events[event.MissionID] = append(s.events[event.MissionID], event)
	s.notifyLocked(event)
	return nil
}

func (s *Store) validateLoadedEvent(event Event) error {
	if strings.TrimSpace(event.EventID) == "" || strings.TrimSpace(event.MissionID) == "" ||
		strings.TrimSpace(event.Type) == "" || event.At.IsZero() {
		return errors.New("event requires eventId, missionId, type and at")
	}
	if event.Sequence != uint64(len(s.events[event.MissionID])+1) {
		return ErrSequenceConflict
	}
	if event.Type == EventMissionCreated && len(s.events[event.MissionID]) != 0 {
		return fmt.Errorf("duplicate mission.created for %s", event.MissionID)
	}
	return nil
}

func (s *Store) persistOutboxLocked() error {
	return s.persistOutboxStateLocked()
}

func (s *Store) notifyLocked(event Event) {
	for watcher := range s.watchers[event.MissionID] {
		select {
		case watcher <- event:
		default:
			// A slow client can reconnect and replay from the durable journal.
		}
	}
}
