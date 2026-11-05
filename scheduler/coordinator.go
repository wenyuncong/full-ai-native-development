package scheduler

import (
	"time"
)

// Coordinator owns only the Scheduler writer lease. It never owns task state,
// external effects, or Worker authority.
type Coordinator interface {
	Acquire(nodeID string, ttl time.Duration, at time.Time) (Ownership, error)
	Renew(nodeID string, epoch int64, ttl time.Duration, at time.Time) (Ownership, error)
	Current(at time.Time) (Ownership, error)
	Mode() string
}

type localCoordinator struct {
	store *Store
}

func (c localCoordinator) Acquire(nodeID string, ttl time.Duration, at time.Time) (Ownership, error) {
	if c.store.ownership.Active(at) && c.store.ownership.NodeID != nodeID {
		return Ownership{}, ErrNotCoordinator
	}
	if c.store.ownership.NodeID != nodeID {
		c.store.ownership = Ownership{NodeID: nodeID, Epoch: c.store.ownership.Epoch + 1}
	}
	c.store.ownership.UpdatedAt = at
	c.store.ownership.ExpiresAt = at.Add(ttl)
	if err := c.store.ownership.Validate(); err != nil {
		return Ownership{}, err
	}
	return c.store.ownership, nil
}

func (c localCoordinator) Renew(nodeID string, epoch int64, ttl time.Duration, at time.Time) (Ownership, error) {
	if !c.store.ownership.Active(at) || c.store.ownership.NodeID != nodeID || c.store.ownership.Epoch != epoch {
		return Ownership{}, ErrNotCoordinator
	}
	c.store.ownership.UpdatedAt = at
	c.store.ownership.ExpiresAt = at.Add(ttl)
	if err := c.store.ownership.Validate(); err != nil {
		return Ownership{}, err
	}
	return c.store.ownership, nil
}

func (c localCoordinator) Current(at time.Time) (Ownership, error) {
	if !c.store.ownership.Active(at) {
		return Ownership{}, nil
	}
	return c.store.ownership, nil
}

func (localCoordinator) Mode() string {
	return "local-json"
}

func validateCoordinatorInput(nodeID string, ttl time.Duration, at time.Time) (time.Time, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if nodeID == "" || ttl <= 0 {
		return time.Time{}, ErrInvalidCoordinator
	}
	return at, nil
}
