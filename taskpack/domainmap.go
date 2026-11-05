package taskpack

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
)

// shortHash returns a stable 8-char hex hash of the input (used as a
// fallback when cleaning yields an empty id).
func shortHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:8])
}

// cleanCapabilityID deterministically cleans a capability ID for use in the
// domain map. It keeps a-z/0-9/-/_ (lowercased), collapses repeats, and
// falls back to a hash of the raw id when cleaning yields an empty string.
func cleanCapabilityID(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	lastDash := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == ' ' || r == '.':
			if !lastDash && b.Len() > 0 {
				b.WriteRune('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-_")
	if out == "" {
		// Fallback: stable short hash so we never emit an empty ID.
		return "cap_hash_" + shortHash(raw)
	}
	return "cap_" + out
}

// DomainMapFrom derives the domain-map.v1 structure from a project model and
// its capability declarations (taskpack-contract §4). Read-only derivation;
// it never performs external scans.
func DomainMapFrom(project *projectmodel.Map) (DomainMap, error) {
	if project == nil {
		return DomainMap{}, fmt.Errorf("project model is required")
	}
	domainMap := DomainMap{Version: "domain-map.v1"}
	byDomain := map[string]*Domain{}
	usedIDs := map[string]int{}
	for index, capability := range project.Capabilities {
		domainID := "d" + fmt.Sprintf("%d", index+1)
		domainName := strings.TrimSpace(capability.Name)
		if domainName == "" {
			domainName = "unmapped"
		}
		domain, found := byDomain[domainName]
		if !found {
			domain = &Domain{ID: domainID, Name: domainName}
			byDomain[domainName] = domain
			domainMap.Domains = append(domainMap.Domains, *domain)
		}
		// Use the stable capability ID as the source of truth, not a slug
		// derived from the Chinese display name (which would collapse to
		// "cap_" or "cap_ai" for non-ASCII names).
		base := cleanCapabilityID(capability.ID)
		id := base
		if usedIDs[base] > 0 {
			id = fmt.Sprintf("%s~%d", base, usedIDs[base]+1)
		}
		usedIDs[base]++
		entry := DomainCapability{
			ID:        id,
			Command:   capability.Name,
			RiskLevel: projectmodel.NormalizeRiskLevel(capability.Risk),
			DomainRef: domain.ID,
			Active:    strings.EqualFold(capability.Status, "active") || capability.Status == "",
		}
		if entry.Command == "" {
			entry.Command = capability.HostCommand
		}
		domainMap.Capabilities = append(domainMap.Capabilities, entry)
	}
	sort.Slice(domainMap.Domains, func(i, j int) bool {
		return domainMap.Domains[i].Name < domainMap.Domains[j].Name
	})
	sort.Slice(domainMap.Capabilities, func(i, j int) bool {
		return domainMap.Capabilities[i].Command < domainMap.Capabilities[j].Command
	})
	domainMap.Relationships = []Relationship{}
	return domainMap, nil
}

// EnrichFromCapabilities appends capabilities declared outside the project
// model (e.g. host manifest commands) to the domain map.
func (domainMap *DomainMap) EnrichFromCapabilities(capabilities []projectmodel.Capability) {
	existing := map[string]bool{}
	for _, capability := range domainMap.Capabilities {
		existing[capability.Command] = true
	}
	usedIDs := map[string]int{}
	for _, capability := range domainMap.Capabilities {
		usedIDs[capability.ID]++
	}
	for _, capability := range capabilities {
		if existing[capability.Name] {
			continue
		}
		domainID := ""
		if len(domainMap.Domains) > 0 {
			domainID = domainMap.Domains[0].ID
		}
		base := cleanCapabilityID(capability.ID)
		id := base
		if usedIDs[base] > 0 {
			id = fmt.Sprintf("%s~%d", base, usedIDs[base]+1)
		}
		usedIDs[base]++
		domainMap.Capabilities = append(domainMap.Capabilities, DomainCapability{
			ID:        id,
			Command:   capability.Name,
			RiskLevel: projectmodel.NormalizeRiskLevel(capability.Risk),
			DomainRef: domainID,
			Active:    strings.EqualFold(capability.Status, "active") || capability.Status == "",
		})
	}
	sort.Slice(domainMap.Capabilities, func(i, j int) bool {
		return domainMap.Capabilities[i].Command < domainMap.Capabilities[j].Command
	})
}
