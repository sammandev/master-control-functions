package api

import (
	"encoding/json"
	"strings"

	"webprogfndb/internal/store"
)

type troubleshootingScopeTags struct {
	DeviceNames   []string `json:"device_names"`
	FunctionNames []string `json:"function_names"`
	CategoryKeys  []string `json:"category_keys"`
}

func normalizeScopeTags(values []string, normalize func(string) string, allowBlank bool) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range values {
		value := normalize(raw)
		if seen[value] || (value == "" && !allowBlank) {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func (b *troubleshootingBody) validateScopeTags(fields map[string]string) {
	tags := b.ScopeTags
	if tags == nil {
		return
	}
	tags.DeviceNames = normalizeScopeTags(tags.DeviceNames, normalizeDeviceName, true)
	tags.FunctionNames = normalizeScopeTags(tags.FunctionNames, strings.TrimSpace, false)
	tags.CategoryKeys = normalizeScopeTags(tags.CategoryKeys, func(s string) string {
		return strings.ToLower(strings.TrimSpace(s))
	}, false)
	if len(tags.DeviceNames) == 0 {
		fields["device_name"] = "select at least one device or Global"
	} else {
		b.DeviceName = tags.DeviceNames[0]
		for _, device := range tags.DeviceNames {
			if device == "" && len(tags.DeviceNames) > 1 {
				fields["device_name"] = "Global cannot be combined with specific devices"
				break
			}
			if problem := validateDeviceName(device); problem != "" {
				fields["device_name"] = problem
				break
			}
		}
	}
	if len(tags.FunctionNames) == 0 {
		fields["function_name"] = "select at least one related function"
	} else {
		b.FunctionName = tags.FunctionNames[0]
	}
	if len(tags.CategoryKeys) == 0 {
		tags.CategoryKeys = []string{"connection"}
	}
	b.Category = tags.CategoryKeys[0]
}

func (b troubleshootingBody) categoryKeys() []string {
	if b.ScopeTags != nil {
		return b.ScopeTags.CategoryKeys
	}
	return []string{b.Category}
}

func (b troubleshootingBody) scopeJSON(existing *store.TroubleshootingGuide) (json.RawMessage, error) {
	if b.ScopeTags != nil {
		return json.Marshal(b.ScopeTags)
	}
	if existing != nil && b.DeviceName == existing.DeviceName && b.FunctionName == existing.FunctionName &&
		b.Category == existing.Category && len(existing.ScopeTags) > 0 {
		return existing.ScopeTags, nil
	}
	return json.RawMessage(`{}`), nil
}

func decodeTroubleshootingScope(raw json.RawMessage) (*troubleshootingScopeTags, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var tags troubleshootingScopeTags
	if err := json.Unmarshal(raw, &tags); err != nil {
		return nil, err
	}
	if len(tags.DeviceNames)+len(tags.FunctionNames)+len(tags.CategoryKeys) == 0 {
		return nil, nil
	}
	return &tags, nil
}
