package contracts

import "fmt"

// CompatibilityRule documents a machine-checkable compatibility rule derived
// from contracts/compatibility.json. Each rule returns a human-readable
// violation description when the change is NOT compatible.
//
// The frozen rules are:
//   - Removing required fields or changing a field type requires a new major version.
//   - Patch versions may add optional fields.
//   - Minor versions may add optional schemas or optional fields.
type CompatibilityRule struct {
	Name string
	// Check returns a list of violations between an old schema object and a
	// new schema object. An empty result means the change is compatible.
	Check func(oldSchema, newSchema map[string]any) []string
}

// CompatibilityRules is the ordered rule set enforced by CheckCompatibility.
var CompatibilityRules = []CompatibilityRule{
	{
		Name: "removed-required-field",
		Check: func(oldSchema, newSchema map[string]any) []string {
			var violations []string
			oldRequired, _ := oldSchema["required"].([]any)
			newRequiredSet := map[string]bool{}
			if required, ok := newSchema["required"].([]any); ok {
				for _, item := range required {
					newRequiredSet[item.(string)] = true
				}
			}
			for _, item := range oldRequired {
				field := item.(string)
				if !newRequiredSet[field] {
					violations = append(violations,
						fmt.Sprintf("required field %q was removed: requires a new major version", field))
				}
			}
			return violations
		},
	},
	{
		Name: "added-required-field",
		Check: func(oldSchema, newSchema map[string]any) []string {
			var violations []string
			oldRequiredSet := map[string]bool{}
			if required, ok := oldSchema["required"].([]any); ok {
				for _, item := range required {
					oldRequiredSet[item.(string)] = true
				}
			}
			if required, ok := newSchema["required"].([]any); ok {
				for _, item := range required {
					field := item.(string)
					if !oldRequiredSet[field] {
						violations = append(violations,
							fmt.Sprintf("new required field %q added: producers are incompatible; requires a new major version", field))
					}
				}
			}
			return violations
		},
	},
	{
		Name: "changed-field-type",
		Check: func(oldSchema, newSchema map[string]any) []string {
			var violations []string
			oldProperties, _ := oldSchema["properties"].(map[string]any)
			newProperties, _ := newSchema["properties"].(map[string]any)
			for name, oldPropAny := range oldProperties {
				newPropAny, found := newProperties[name]
				if !found {
					continue
				}
				oldProp, oldOK := oldPropAny.(map[string]any)
				newProp, newOK := newPropAny.(map[string]any)
				if !oldOK || !newOK {
					continue
				}
				oldType, _ := oldProp["type"].(string)
				newType, _ := newProp["type"].(string)
				if oldType != "" && newType != "" && oldType != newType {
					violations = append(violations,
						fmt.Sprintf("field %q type changed from %q to %q: requires a new major version", name, oldType, newType))
				}
			}
			return violations
		},
	},
	{
		Name: "removed-enum-value",
		Check: func(oldSchema, newSchema map[string]any) []string {
			var violations []string
			oldProperties, _ := oldSchema["properties"].(map[string]any)
			newProperties, _ := newSchema["properties"].(map[string]any)
			for name, oldPropAny := range oldProperties {
				newPropAny, found := newProperties[name]
				if !found {
					continue
				}
				oldProp, oldOK := oldPropAny.(map[string]any)
				newProp, newOK := newPropAny.(map[string]any)
				if !oldOK || !newOK {
					continue
				}
				oldEnum, oldHas := oldProp["enum"].([]any)
				newEnum, newHas := newProp["enum"].([]any)
				if !oldHas || !newHas {
					continue
				}
				newSet := map[string]bool{}
				for _, item := range newEnum {
					newSet[item.(string)] = true
				}
				for _, item := range oldEnum {
					value := item.(string)
					if !newSet[value] {
						violations = append(violations,
							fmt.Sprintf("enum value %q of field %q removed: previously valid values now rejected; requires a new major version", value, name))
					}
				}
			}
			return violations
		},
	},
}

// CheckCompatibility applies CompatibilityRules between an old and a new
// JSON-Schema object. It returns every detected violation; an empty slice
// means the change is backward compatible under the frozen rules.
func CheckCompatibility(oldSchema, newSchema map[string]any) []string {
	var violations []string
	for _, rule := range CompatibilityRules {
		violations = append(violations, rule.Check(oldSchema, newSchema)...)
	}
	return violations
}
