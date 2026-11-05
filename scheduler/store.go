package scheduler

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
	mu              sync.RWMutex
	root            string
	tasks           map[string]Task
	ownership       Ownership
	coordinatorNode string
	coordinatorTTL  time.Duration
	coordinator     Coordinator
	stateBackend    StateBackend
	stateVersion    int64
}

func NewPersistentStore(root string) (*Store, error) {
	return NewPersistentStoreWithCoordinator(root, nil)
}

func NewPersistentStoreWithCoordinator(root string, coordinator Coordinator) (*Store, error) {
	return NewPersistentStoreWithCoordinatorAndBackend(root, coordinator, nil)
}

func NewPersistentStoreWithCoordinatorAndBackend(root string, coordinator Coordinator, backend StateBackend) (*Store, error) {
	store := &Store{root: strings.TrimSpace(root), tasks: make(map[string]Task)}
	if coordinator == nil {
		store.coordinator = localCoordinator{store: store}
	} else {
		store.coordinator = coordinator
	}
	store.stateBackend = backend
	if store.root == "" {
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

// ConfigureCoordinator enables ownership fencing for all later Scheduler
// mutations made through this Store. It is intentionally optional so the
// in-memory package remains useful for isolated unit tests.
func (s *Store) ConfigureCoordinator(nodeID string, ttl time.Duration, at time.Time) (Ownership, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if _, err := validateCoordinatorInput(strings.TrimSpace(nodeID), ttl, at); err != nil {
		return Ownership{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.coordinator.Mode() == "local-json" {
		if err := s.refreshOwnershipLocked(); err != nil {
			return Ownership{}, err
		}
	}
	ownership, err := s.coordinator.Acquire(nodeID, ttl, at)
	if err != nil {
		return Ownership{}, err
	}
	s.ownership = ownership
	s.coordinatorNode, s.coordinatorTTL = nodeID, ttl
	if err := s.persistLocked(); err != nil {
		return Ownership{}, err
	}
	return ownership, nil
}

func (s *Store) Ownership(at time.Time) Ownership {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.ownership.Active(at) {
		return Ownership{}
	}
	return s.ownership
}

func (s *Store) CoordinatorMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.coordinator.Mode()
}

func (s *Store) StatePersistenceMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stateBackend != nil {
		return s.stateBackend.Mode()
	}
	return "local-json"
}

func (s *Store) Enqueue(candidates []Candidate, at time.Time) ([]Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return nil, err
	}
	result := make([]Task, 0, len(candidates))
	for _, candidate := range candidates {
		task := Task{
			MissionID: candidate.MissionID, TaskGraphID: candidate.TaskGraphID, TaskID: candidate.TaskID,
			DependsOn: append([]string(nil), candidate.DependsOn...), ReadOnly: candidate.ReadOnly,
			WriteEligible: candidate.WriteEligible, TimeoutSeconds: candidate.TimeoutSeconds,
			Status: StatusQueued, CreatedAt: at, UpdatedAt: at,
		}
		if err := task.Validate(); err != nil {
			return nil, err
		}
		if existing, found := s.tasks[task.Key()]; found {
			result = append(result, existing)
			continue
		}
		s.tasks[task.Key()] = task
		result = append(result, task)
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Store) Claim(missionID, graphID, workerRef, leaseID, taskRunID string, leaseTTL time.Duration, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if strings.TrimSpace(workerRef) == "" || strings.TrimSpace(leaseID) == "" || strings.TrimSpace(taskRunID) == "" || leaseTTL <= 0 {
		return Task{}, errors.New("claim requires worker, lease, TaskRun, and positive lease duration")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	if err := s.recoverExpiredLocked(at); err != nil {
		return Task{}, err
	}
	candidates := s.readyLocked(missionID, graphID)
	if len(candidates) == 0 {
		return Task{}, ErrNoReadyTask
	}
	value := candidates[0]
	value.Status = StatusLeased
	value.Attempt++
	value.TaskRunID, value.WorkerRef, value.LeaseID = taskRunID, workerRef, leaseID
	value.LeaseExpiresAt, value.UpdatedAt = at.Add(leaseTTL), at
	if value.TimeoutSeconds > 0 {
		value.DeadlineAt = at.Add(time.Duration(value.TimeoutSeconds) * time.Second)
		if value.LeaseExpiresAt.After(value.DeadlineAt) {
			value.LeaseExpiresAt = value.DeadlineAt
		}
	} else {
		value.DeadlineAt = time.Time{}
	}
	s.tasks[value.Key()] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) ReleaseClaim(taskRunID string, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	value, found := s.byTaskRunLocked(taskRunID)
	if !found {
		return Task{}, ErrNotFound
	}
	if value.Status != StatusLeased {
		return Task{}, fmt.Errorf("cannot release claim in %s", value.Status)
	}
	value.Status, value.UpdatedAt = StatusQueued, at
	value.TaskRunID, value.WorkerRef, value.LeaseID = "", "", ""
	value.LeaseExpiresAt, value.DeadlineAt = time.Time{}, time.Time{}
	s.tasks[value.Key()] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) Heartbeat(taskRunID, workerRef, leaseID string, leaseTTL time.Duration, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if leaseTTL <= 0 {
		return Task{}, errors.New("heartbeat lease duration must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	if err := s.recoverExpiredLocked(at); err != nil {
		return Task{}, err
	}
	value, found := s.byTaskRunLocked(taskRunID)
	if !found {
		return Task{}, ErrNotFound
	}
	if value.WorkerRef != workerRef || value.LeaseID != leaseID {
		return Task{}, ErrNotHolder
	}
	if value.Status != StatusLeased && value.Status != StatusExecuting {
		return Task{}, fmt.Errorf("cannot heartbeat scheduled task in %s", value.Status)
	}
	value.LeaseExpiresAt, value.UpdatedAt = at.Add(leaseTTL), at
	if !value.DeadlineAt.IsZero() && value.LeaseExpiresAt.After(value.DeadlineAt) {
		value.LeaseExpiresAt = value.DeadlineAt
	}
	s.tasks[value.Key()] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) Start(taskRunID, workerRef, leaseID string, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	if err := s.recoverExpiredLocked(at); err != nil {
		return Task{}, err
	}
	value, found := s.byTaskRunLocked(taskRunID)
	if !found {
		return Task{}, ErrNotFound
	}
	if value.WorkerRef != workerRef || value.LeaseID != leaseID {
		return Task{}, ErrNotHolder
	}
	if value.Status != StatusLeased {
		return Task{}, fmt.Errorf("cannot start scheduled task in %s", value.Status)
	}
	value.Status, value.UpdatedAt = StatusExecuting, at
	s.tasks[value.Key()] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) Finish(taskRunID, workerRef string, status Status, at time.Time) (Task, error) {
	if status != StatusSucceeded && status != StatusFailed && status != StatusCancelled {
		return Task{}, errors.New("scheduler finish status must be succeeded, failed, or cancelled")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	if err := s.recoverExpiredLocked(at); err != nil {
		return Task{}, err
	}
	value, found := s.byTaskRunLocked(taskRunID)
	if !found {
		return Task{}, ErrNotFound
	}
	if value.WorkerRef != workerRef {
		return Task{}, ErrNotHolder
	}
	if value.Status != StatusLeased && value.Status != StatusExecuting {
		return Task{}, fmt.Errorf("cannot finish scheduled task in %s", value.Status)
	}
	value.Status, value.UpdatedAt = status, at
	value.LeaseExpiresAt = time.Time{}
	s.tasks[value.Key()] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) Cancel(taskRunID string, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	value, found := s.byTaskRunLocked(taskRunID)
	if !found {
		return Task{}, ErrNotFound
	}
	if value.Status == StatusSucceeded || value.Status == StatusFailed || value.Status == StatusCancelled {
		return Task{}, fmt.Errorf("cannot cancel scheduled task in %s", value.Status)
	}
	value.Status, value.UpdatedAt, value.LeaseExpiresAt = StatusCancelled, at, time.Time{}
	s.tasks[value.Key()] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) PauseClaim(taskRunID string, workerRef, leaseID string, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	value, found := s.byTaskRunLocked(taskRunID)
	if !found {
		return Task{}, ErrNotFound
	}
	if value.WorkerRef != workerRef || value.LeaseID != leaseID {
		return Task{}, ErrNotHolder
	}
	if value.Status != StatusExecuting {
		return Task{}, fmt.Errorf("cannot pause scheduled task in %s", value.Status)
	}
	value.Status, value.UpdatedAt = StatusPaused, at
	value.LeaseExpiresAt, value.DeadlineAt = time.Time{}, time.Time{}
	s.tasks[value.Key()] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) Pause(missionID, graphID, taskID string, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	key := missionID + "/" + graphID + "/" + taskID
	value, found := s.tasks[key]
	if !found {
		return Task{}, ErrNotFound
	}
	if value.Status == StatusPaused {
		return value, nil
	}
	if value.Status != StatusQueued && value.Status != StatusLost {
		return Task{}, fmt.Errorf("cannot pause scheduled task in %s", value.Status)
	}
	value.Status, value.UpdatedAt = StatusPaused, at
	value.TaskRunID, value.WorkerRef, value.LeaseID = "", "", ""
	value.LeaseExpiresAt, value.DeadlineAt = time.Time{}, time.Time{}
	s.tasks[key] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) Resume(missionID, graphID, taskID string, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	key := missionID + "/" + graphID + "/" + taskID
	value, found := s.tasks[key]
	if !found {
		return Task{}, ErrNotFound
	}
	if value.Status == StatusQueued {
		return value, nil
	}
	if value.Status != StatusPaused {
		return Task{}, fmt.Errorf("cannot resume scheduled task in %s", value.Status)
	}
	value.Status, value.UpdatedAt = StatusQueued, at
	s.tasks[key] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

// Requeue clears a completed, failed, lost, or cancelled assignment so a
// declared TaskGraph node can receive a fresh Worker attempt. Prior TaskRun
// evidence remains immutable in the TaskRun store.
func (s *Store) Requeue(missionID, graphID, taskID string, at time.Time) (Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return Task{}, err
	}
	key := missionID + "/" + graphID + "/" + taskID
	value, found := s.tasks[key]
	if !found {
		return Task{}, ErrNotFound
	}
	if value.Status != StatusSucceeded && value.Status != StatusFailed &&
		value.Status != StatusLost && value.Status != StatusCancelled {
		return Task{}, fmt.Errorf("cannot requeue scheduled task in %s", value.Status)
	}
	value.Status, value.UpdatedAt = StatusQueued, at
	value.TaskRunID, value.WorkerRef, value.LeaseID = "", "", ""
	value.LeaseExpiresAt, value.DeadlineAt = time.Time{}, time.Time{}
	s.tasks[key] = value
	if err := s.persistLocked(); err != nil {
		return Task{}, err
	}
	return value, nil
}

func (s *Store) List(missionID string, at time.Time) ([]Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return nil, err
	}
	if err := s.recoverExpiredLocked(at); err != nil {
		return nil, err
	}
	result := make([]Task, 0, len(s.tasks))
	for _, value := range s.tasks {
		if missionID == "" || value.MissionID == missionID {
			result = append(result, value)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].Key() < result[j].Key()
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}

func (s *Store) RecoverExpired(at time.Time) ([]Task, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCoordinatorLocked(at); err != nil {
		return nil, err
	}
	expired := make([]Task, 0)
	for key, value := range s.tasks {
		if (value.Status == StatusLeased || value.Status == StatusExecuting) &&
			scheduledTaskExpired(value, at) {
			value.Status, value.LastLostAt, value.UpdatedAt = StatusLost, at, at
			value.LeaseExpiresAt = time.Time{}
			s.tasks[key] = value
			expired = append(expired, value)
		}
	}
	if len(expired) > 0 {
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	}
	return expired, nil
}

func (s *Store) readyLocked(missionID, graphID string) []Task {
	result := make([]Task, 0)
	for _, value := range s.tasks {
		if value.MissionID != missionID || value.TaskGraphID != graphID ||
			(!value.ReadOnly && !value.WriteEligible) ||
			(value.Status != StatusQueued && value.Status != StatusLost) || !s.dependenciesSucceededLocked(value) {
			continue
		}
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].TaskID < result[j].TaskID })
	return result
}

func (s *Store) dependenciesSucceededLocked(task Task) bool {
	for _, dependency := range task.DependsOn {
		value, found := s.tasks[task.MissionID+"/"+task.TaskGraphID+"/"+dependency]
		if !found || value.Status != StatusSucceeded {
			return false
		}
	}
	return true
}

func (s *Store) byTaskRunLocked(taskRunID string) (Task, bool) {
	for _, value := range s.tasks {
		if value.TaskRunID == taskRunID {
			return value, true
		}
	}
	return Task{}, false
}

func (s *Store) recoverExpiredLocked(now time.Time) error {
	changed := false
	for key, value := range s.tasks {
		if (value.Status == StatusLeased || value.Status == StatusExecuting) &&
			scheduledTaskExpired(value, now) {
			value.Status, value.LastLostAt, value.UpdatedAt = StatusLost, now, now
			value.LeaseExpiresAt = time.Time{}
			s.tasks[key] = value
			changed = true
		}
	}
	if changed {
		return s.persistLocked()
	}
	return nil
}

func (s *Store) ensureCoordinatorLocked(at time.Time) error {
	if s.stateBackend != nil {
		if err := s.refreshBackendLocked(); err != nil {
			return err
		}
	}
	if s.coordinatorNode == "" {
		return nil
	}
	if s.coordinator.Mode() == "local-json" {
		if err := s.refreshOwnershipLocked(); err != nil {
			return err
		}
	}
	ownership, err := s.coordinator.Renew(s.coordinatorNode, s.ownership.Epoch, s.coordinatorTTL, at)
	if err != nil {
		return err
	}
	s.ownership = ownership
	return nil
}

// refreshOwnershipLocked gives a local process the latest persisted fence
// before it changes Scheduler state. It is best-effort only: production
// multi-node coordination still requires an atomic shared-store adapter.
func (s *Store) refreshOwnershipLocked() error {
	if s.root == "" {
		return nil
	}
	content, err := os.ReadFile(filepath.Join(s.root, "scheduler.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var value persisted
	if len(content) > 0 && content[0] == '[' {
		return nil
	}
	if err := json.Unmarshal(content, &value); err != nil {
		return fmt.Errorf("decode scheduler ownership: %w", err)
	}
	if value.Ownership == nil {
		s.ownership = Ownership{}
		return nil
	}
	if err := value.Ownership.Validate(); err != nil {
		return err
	}
	s.ownership = *value.Ownership
	return nil
}

func scheduledTaskExpired(value Task, at time.Time) bool {
	return (!value.LeaseExpiresAt.IsZero() && !value.LeaseExpiresAt.After(at)) ||
		(!value.DeadlineAt.IsZero() && !value.DeadlineAt.After(at))
}

type persisted struct {
	Tasks     []Task     `json:"tasks"`
	Ownership *Ownership `json:"ownership,omitempty"`
}

func (s *Store) load() error {
	content, err := os.ReadFile(filepath.Join(s.root, "scheduler.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var value persisted
	if len(content) > 0 && content[0] == '[' {
		if err := json.Unmarshal(content, &value.Tasks); err != nil {
			return fmt.Errorf("decode legacy scheduler store: %w", err)
		}
	} else if err := json.Unmarshal(content, &value); err != nil {
		return fmt.Errorf("decode scheduler store: %w", err)
	}
	for _, task := range value.Tasks {
		if err := task.Validate(); err != nil {
			return err
		}
		if _, found := s.tasks[task.Key()]; found {
			return fmt.Errorf("duplicate scheduled task %s", task.Key())
		}
		s.tasks[task.Key()] = task
	}
	if value.Ownership != nil {
		if err := value.Ownership.Validate(); err != nil {
			return err
		}
		s.ownership = *value.Ownership
	}
	return nil
}

func (s *Store) persistLocked() error {
	if s.stateBackend != nil {
		nextVersion, err := s.stateBackend.Save(s.stateVersion, persisted{
			Tasks:     s.sortedTasksLocked(),
			Ownership: ownershipPointer(s.ownership),
		})
		if err != nil {
			return err
		}
		s.stateVersion = nextVersion
		return nil
	}
	if s.root == "" {
		return nil
	}
	value := persisted{Tasks: make([]Task, 0, len(s.tasks))}
	for _, task := range s.tasks {
		value.Tasks = append(value.Tasks, task)
	}
	sort.Slice(value.Tasks, func(i, j int) bool { return value.Tasks[i].Key() < value.Tasks[j].Key() })
	if s.ownership.Epoch > 0 {
		ownership := s.ownership
		value.Ownership = &ownership
	}
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(s.root, ".scheduler-*.json")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(append(encoded, '\n')); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, filepath.Join(s.root, "scheduler.json"))
}

func (s *Store) refreshBackendLocked() error {
	value, version, err := s.stateBackend.Load()
	if err != nil {
		return err
	}
	if value.Tasks == nil {
		value.Tasks = []Task{}
	}
	s.tasks = make(map[string]Task, len(value.Tasks))
	for _, task := range value.Tasks {
		if err := task.Validate(); err != nil {
			return err
		}
		s.tasks[task.Key()] = task
	}
	if value.Ownership != nil {
		if err := value.Ownership.Validate(); err != nil {
			return err
		}
		s.ownership = *value.Ownership
	}
	s.stateVersion = version
	return nil
}

func (s *Store) sortedTasksLocked() []Task {
	result := make([]Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		result = append(result, task)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Key() < result[j].Key() })
	return result
}

func ownershipPointer(value Ownership) *Ownership {
	if value.Epoch < 1 {
		return nil
	}
	copy := value
	return &copy
}
