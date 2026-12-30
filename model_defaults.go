package envai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Model defaults are required members that may each be explicitly null.
// This is an SDK-local compatibility correction to the pinned contract.
func requiredModelDefaultFields(raw []byte) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("envai: model defaults must be an object")
	}
	for _, key := range []string{"orchestrator", "subagent"} {
		value, ok := fields[key]
		if !ok {
			return nil, fmt.Errorf("envai: missing required model default %s", key)
		}
		var model *string
		if err := json.Unmarshal(value, &model); err != nil {
			return nil, fmt.Errorf("envai: model default %s must be a string or null", key)
		}
	}
	return fields, nil
}

func requiredModelCatalogDefaults(raw []byte) (map[string]json.RawMessage, map[string]json.RawMessage, error) {
	var response map[string]json.RawMessage
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, nil, err
	}
	defaults, ok := response["defaults"]
	if !ok {
		return nil, nil, errors.New("envai: missing required model defaults")
	}
	fields, err := requiredModelDefaultFields(defaults)
	return response, fields, err
}

func projectModelDefaultsForStrictValidation(raw []byte) ([]byte, error) {
	response, fields, err := requiredModelCatalogDefaults(raw)
	if err != nil {
		return nil, err
	}
	changed := false
	for _, key := range []string{"orchestrator", "subagent"} {
		if bytes.Equal(bytes.TrimSpace(fields[key]), []byte("null")) {
			fields[key] = json.RawMessage(`""`)
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	response["defaults"], err = json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return json.Marshal(response)
}
