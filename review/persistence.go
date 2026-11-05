package review

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type persisted struct {
	Bundles    []Bundle                 `json:"bundles"`
	Decisions  []Decision               `json:"decisions"`
	Closures   []ClosureRecord          `json:"closures"`
	Challenges []ConfirmationChallenge   `json:"challenges,omitempty"`
}

func (s *Store) load() error {
	content, err := os.ReadFile(filepath.Join(s.root, "review-records.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var value persisted
	if err := json.Unmarshal(content, &value); err != nil {
		return fmt.Errorf("decode review store: %w", err)
	}
	return s.restoreLocked(value)
}

func (s *Store) persistLocked() error {
	if s.backend != nil {
		next, err := s.backend.Save(s.version, s.snapshotLocked())
		if err != nil {
			return err
		}
		s.version = next
		return nil
	}
	if s.root == "" {
		return nil
	}
	value := s.snapshotLocked()
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(s.root, ".review-records-*.json")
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
	return os.Rename(temporaryPath, filepath.Join(s.root, "review-records.json"))
}

func (s *Store) refreshBackendLocked() error {
	if s.backend == nil {
		return nil
	}
	value, version, err := s.backend.Load()
	if err != nil {
		return err
	}
	s.clearLocked()
	if err := s.restoreLocked(value); err != nil {
		return err
	}
	s.version = version
	return nil
}

func (s *Store) snapshotLocked() persisted {
	value := persisted{}
	for _, item := range s.bundles {
		value.Bundles = append(value.Bundles, item)
	}
	for _, item := range s.decisions {
		value.Decisions = append(value.Decisions, item)
	}
	for _, item := range s.closures {
		value.Closures = append(value.Closures, item)
	}
	for _, item := range s.challenges {
		value.Challenges = append(value.Challenges, item)
	}
	sort.Slice(value.Bundles, func(i, j int) bool { return value.Bundles[i].EvidenceBundleID < value.Bundles[j].EvidenceBundleID })
	sort.Slice(value.Decisions, func(i, j int) bool { return value.Decisions[i].ReviewDecisionID < value.Decisions[j].ReviewDecisionID })
	sort.Slice(value.Closures, func(i, j int) bool { return value.Closures[i].ClosureRecordID < value.Closures[j].ClosureRecordID })
	sort.Slice(value.Challenges, func(i, j int) bool { return value.Challenges[i].ChallengeID < value.Challenges[j].ChallengeID })
	return value
}

func (s *Store) restoreLocked(value persisted) error {
	for _, bundle := range value.Bundles {
		if err := bundle.Validate(); err != nil {
			return err
		}
		if _, found := s.bundles[bundle.EvidenceBundleID]; found {
			return fmt.Errorf("%w: duplicate evidence bundle %q", ErrInvalidRecord, bundle.EvidenceBundleID)
		}
		s.bundles[bundle.EvidenceBundleID] = bundle
	}
	for _, decision := range value.Decisions {
		if err := decision.Validate(); err != nil {
			return err
		}
		if _, found := s.bundles[decision.EvidenceBundleID]; !found {
			return fmt.Errorf("%w: decision references unknown bundle", ErrInvalidRecord)
		}
		if _, found := s.decisions[decision.ReviewDecisionID]; found {
			return fmt.Errorf("%w: duplicate review decision %q", ErrInvalidRecord, decision.ReviewDecisionID)
		}
		s.decisions[decision.ReviewDecisionID] = decision
	}
	for _, closure := range value.Closures {
		if err := closure.Validate(); err != nil {
			return err
		}
		if _, found := s.decisions[closure.ReviewDecisionID]; !found {
			return fmt.Errorf("%w: closure references unknown decision", ErrInvalidRecord)
		}
		if _, found := s.closures[closure.ClosureRecordID]; found {
			return fmt.Errorf("%w: duplicate closure record %q", ErrInvalidRecord, closure.ClosureRecordID)
		}
		s.closures[closure.ClosureRecordID] = closure
	}
	for _, challenge := range value.Challenges {
		if err := challenge.Validate(); err != nil {
			return err
		}
		if _, found := s.challenges[challenge.ChallengeID]; found {
			return fmt.Errorf("%w: duplicate confirmation challenge %q", ErrInvalidRecord, challenge.ChallengeID)
		}
		s.challenges[challenge.ChallengeID] = challenge
	}
	return nil
}

func (s *Store) clearLocked() {
	s.bundles = make(map[string]Bundle)
	s.decisions = make(map[string]Decision)
	s.closures = make(map[string]ClosureRecord)
	s.challenges = make(map[string]ConfirmationChallenge)
}
