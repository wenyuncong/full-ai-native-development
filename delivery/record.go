// Package delivery defines a compact, language-neutral 5S delivery record.
package delivery

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type Record struct {
	Version    string    `json:"version"`
	DeliveryID string    `json:"deliveryId"`
	Title      string    `json:"title"`
	ChangeType string    `json:"changeType"`
	TargetLine string    `json:"targetLine"`
	State      string    `json:"state"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Scope      Scope     `json:"scope"`
	Specify    Specify   `json:"specify"`
	Ship       Ship      `json:"ship"`
	Safeguard  Safeguard `json:"safeguard"`
	Sell       Sell      `json:"sell"`
}

type Scope struct {
	Status string   `json:"status"`
	In     []string `json:"in"`
	Out    []string `json:"out"`
}

type Specify struct {
	Status     string   `json:"status"`
	TruthOwner string   `json:"truthOwner"`
	Acceptance []string `json:"acceptance"`
	Gate       string   `json:"gate"`
	Rollback   string   `json:"rollback"`
}

type Ship struct {
	Status     string   `json:"status"`
	Commit     string   `json:"commit"`
	References []string `json:"references"`
}

type Safeguard struct {
	Status   string   `json:"status"`
	Evidence []string `json:"evidence"`
}

type Sell struct {
	Status      string   `json:"status"`
	Decision    string   `json:"decision"`
	Target      string   `json:"target"`
	KnownLimits []string `json:"knownLimits"`
}

func Load(path string) (Record, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Record{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.DisallowUnknownFields()
	var record Record
	if err := decoder.Decode(&record); err != nil {
		return Record{}, fmt.Errorf("decode 5S delivery record: %w", err)
	}
	if err := Validate(record); err != nil {
		return Record{}, err
	}
	return record, nil
}

func Validate(record Record) error {
	if empty(record.Version, record.DeliveryID, record.Title, record.ChangeType, record.TargetLine, record.State) {
		return errors.New("5S delivery record requires version, deliveryId, title, changeType, targetLine, and state")
	}
	if !oneOf(record.State, "planned", "in_progress", "complete", "blocked") {
		return fmt.Errorf("5S delivery record has unsupported state %q", record.State)
	}
	if err := validateStage("scope", record.Scope.Status); err != nil {
		return err
	}
	if len(record.Scope.In) == 0 {
		return errors.New("5S scope requires at least one in-scope item")
	}
	if err := validateStage("specify", record.Specify.Status); err != nil {
		return err
	}
	if empty(record.Specify.TruthOwner, record.Specify.Gate, record.Specify.Rollback) || len(record.Specify.Acceptance) == 0 {
		return errors.New("5S specify requires truthOwner, gate, rollback, and acceptance")
	}
	if !oneOf(record.Specify.Gate, "L0", "L1", "L2", "L3") {
		return fmt.Errorf("5S specify has unsupported gate %q", record.Specify.Gate)
	}
	if err := validateStage("ship", record.Ship.Status); err != nil {
		return err
	}
	if err := validateStage("safeguard", record.Safeguard.Status); err != nil {
		return err
	}
	if err := validateStage("sell", record.Sell.Status); err != nil {
		return err
	}
	if record.State == "complete" {
		if !allComplete(record) {
			return errors.New("complete 5S delivery record requires every stage to be complete")
		}
		if empty(record.Ship.Commit, record.Sell.Decision, record.Sell.Target) || len(record.Safeguard.Evidence) == 0 {
			return errors.New("complete 5S delivery record requires ship commit, safeguard evidence, and sell decision/target")
		}
	}
	return nil
}

func Ready(record Record) bool {
	return record.State == "complete" && allComplete(record)
}

func allComplete(record Record) bool {
	return record.Scope.Status == "complete" &&
		record.Specify.Status == "complete" &&
		record.Ship.Status == "complete" &&
		record.Safeguard.Status == "complete" &&
		record.Sell.Status == "complete"
}

func validateStage(name string, status string) error {
	if !oneOf(status, "planned", "in_progress", "complete", "blocked") {
		return fmt.Errorf("5S %s has unsupported status %q", name, status)
	}
	return nil
}

func empty(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}

func oneOf(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}
