package envai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
)

const ContractVersion = 3
const ContractHeader = "X-Envai-Contract-Version"

// CompatibilityError means the server cannot safely honor the selected contract.
// A mutation is never resubmitted or silently downgraded in response to this error.
type CompatibilityError struct {
	Reason string
	Cause  error
}

func (e *CompatibilityError) Error() string { return "envai: contract compatibility: " + e.Reason }
func (e *CompatibilityError) Unwrap() error { return e.Cause }

func (c *Client) selectedVersion() string {
	if c.config.LegacyReadOnly {
		return "2"
	}
	return "3"
}
func negotiated(op operation) bool {
	return op.ID == "getCapabilities" || op.ID == "getCapabilitiesLegacy" || strings.HasPrefix(op.Path, "/chats/") || strings.HasPrefix(op.Path, "/atp/v3/") || strings.Contains(op.Path, "/attachments") || strings.Contains(op.Path, "/completions") || (op.Authenticated && (strings.Contains(op.Path, "/wiki/") || strings.Contains(op.Path, "/files/sources")))
}
func atpOperation(op operation) bool {
	return op.ID == "getCapabilities" || op.ID == "getCapabilitiesLegacy" || strings.HasPrefix(op.Path, "/chats/") || strings.HasPrefix(op.Path, "/atp/v3/")
}
func (c *Client) checkMutation(ctx context.Context, op operation, params map[string]any, body any) error {
	if c.config.LegacyReadOnly && op.Method != "GET" {
		return &CompatibilityError{Reason: "legacy mode is read-only"}
	}
	if op.ID == "recoverChatDictionary" {
		return c.checkDictionaryRead(ctx, params)
	}
	if op.ID == "recoverProtectedContext" {
		if c.config.LegacyReadOnly {
			return &CompatibilityError{Reason: "protected context requires contract 3"}
		}
		if t, _ := params["turn_id"].(string); t == "" {
			return errors.New("envai: protected context turn_id is required")
		}
		caps, err := c.GetCapabilities(ctx, GetCapabilitiesParams{})
		if err != nil || !featureAdvertised(caps.Features, "protected_client_context_v1") {
			return &CompatibilityError{Reason: "server does not advertise protected_client_context_v1"}
		}
		return nil
	}
	if op.ID == "getDetachedTask" {
		// A job waiter that already negotiated its own capability for this exact
		// read marks the context; every other caller keeps the detached_background
		// gate and the post-response independent_jobs safeguard in call().
		if taskReadGate(ctx) != "" {
			if c.config.LegacyReadOnly || !c.config.NativeTasks {
				return &CompatibilityError{Reason: "background APIs require contract 3 and Config.NativeTasks"}
			}
			return nil
		}
		return c.requireFeatures(ctx, "detached_background")
	}
	if op.ID == "createProjectTool" || op.ID == "updateProjectTool" || op.ID == "resolveChatTool" {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		var flags map[string]json.RawMessage
		if json.Unmarshal(data, &flags) != nil {
			return errors.New("envai: invalid tool privacy payload")
		}
		field, definition := "pii", map[string]string{"createProjectTool": "ProjectToolCreateRequest", "updateProjectTool": "ProjectToolUpdateRequest", "resolveChatTool": "ToolOutputRequest"}[op.ID]
		if op.ID == "resolveChatTool" {
			field = "pii_fields"
		}
		if len(aliasedKeys(flags, field)) != 0 {
			return errors.New("envai: ambiguous privacy field")
		}
		if _, present := flags[field]; present {
			if validateDefinition("openapi.json", definition, data) != nil {
				return errors.New("envai: invalid tool privacy payload")
			}
			if op.ID != "resolveChatTool" {
				caps, err := c.GetCapabilities(ctx, GetCapabilitiesParams{})
				if err != nil || !featureAdvertised(caps.Features, "tool_pii_policy_v1") {
					return &CompatibilityError{Reason: "server does not advertise tool_pii_policy_v1"}
				}
			}
		}
	}
	if op.ID == "sendChatMessage" {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		var flags map[string]json.RawMessage
		if json.Unmarshal(data, &flags) != nil {
			return errors.New("envai: invalid message")
		}
		if _, present := flags["protected_context"]; present || flags["resume_after_seq"] != nil {
			key, _ := params["Idempotency-Key"].(string)
			if strings.TrimSpace(key) == "" {
				return errors.New("envai: protected context requires Idempotency-Key")
			}
		}
	}
	if !negotiated(op) || op.Method == "GET" {
		return nil
	}
	if request, ok := body.(ChatMessageRequest); op.ID == "sendChatMessage" && ok && request.AttachmentIDs.Set && request.AttachmentIDs.Null {
		return errors.New("envai: attachment_ids must be an array, not null")
	}
	ids := attachmentMessageIDs(op.ID, body)
	// An attachment_ids value carried under a key that differs only by case is
	// invisible to the exact-field gates, so it is refused here, before the
	// capability preflight and before any request is built.
	if aliases := attachmentIDAliasKeys(op.ID, body); len(aliases) > 0 {
		return fmt.Errorf("envai: attachment_ids must not be sent under alias key %s", strings.Join(aliases, ", "))
	}
	if len(ids) > 0 && params["Idempotency-Key"] == nil {
		return errors.New("envai: attachment messages require Idempotency-Key")
	}
	capability, err := c.GetCapabilities(ctx, GetCapabilitiesParams{})
	if err != nil {
		return &CompatibilityError{Reason: "contract 3 capabilities preflight failed before mutation", Cause: err}
	}

	if op.ID == "classifyChoice" || op.ID == "startIndependentJob" {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		if op.ID == "classifyChoice" {
			var input ChoiceClassificationRequest
			if json.Unmarshal(data, &input) != nil || len(input.Context) == 0 || strings.TrimSpace(string(input.Context)) == "null" {
				return errors.New("envai: choice context must be non-null JSON")
			}
			labels := map[string]bool{}
			for _, choice := range input.Choices {
				if labels[choice.Label] {
					return errors.New("envai: choice labels must be unique")
				}
				labels[choice.Label] = true
			}
		}
		definition := map[string]string{"classifyChoice": "ChoiceClassificationRequest", "startIndependentJob": "IndependentJobRequest"}[op.ID]
		if err := validateDefinition("openapi.json", definition, data); err != nil {
			return err
		}
	}
	requiredFeatures := []string{}
	if op.ID == "sendChatMessageWithModel" {
		requiredFeatures = append(requiredFeatures, "client_turn_context_v1")
	}
	if op.ID == "sendChatMessage" && protectedMessage(body) {
		requiredFeatures = append(requiredFeatures, piiCapability)
	}
	if c.config.NativeTasks && atpOperation(op) {
		requiredFeatures = append(requiredFeatures, "detached_background")
	}
	if (op.ID == "deliverWorkflowResult" || op.ID == "delegateToTeam" || op.ID == "cancelDetachedTask" || op.ID == "classifyPhase" || op.ID == "classifyChoice" || op.ID == "startIndependentJob") && !c.config.NativeTasks {
		return &CompatibilityError{Reason: "native API requires Config.NativeTasks"}
	}
	if op.ID == "resolveChatTool" {
		data, _ := json.Marshal(body)
		var flags map[string]json.RawMessage
		_ = json.Unmarshal(data, &flags)
		if _, present := flags["pii_fields"]; present {
			requiredFeatures = append(requiredFeatures, "tool_pii_policy_v1")
		}
	}
	switch op.ID {
	case "deliverWorkflowResult":
		requiredFeatures = append(requiredFeatures, "native_deliveries")
	case "delegateToTeam":
		requiredFeatures = append(requiredFeatures, "cross_team_delegation", "delegated_job_lifecycle")
	case "cancelDetachedTask":
		requiredFeatures = append(requiredFeatures, "detached_background")
	case "startIndependentJob":
		requiredFeatures = append(requiredFeatures, "independent_jobs")
	case "classifyChoice":
		requiredFeatures = append(requiredFeatures, "finite_choice_classification")
	case "classifyPhase":
		requiredFeatures = append(requiredFeatures, "phase_classification")
	}
	if op.ID == "sendChatMessage" || op.ID == "delegateToTeam" || op.ID == "startIndependentJob" || op.ID == "deliverWorkflowResult" {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		var flags map[string]json.RawMessage
		if err = json.Unmarshal(data, &flags); err != nil {
			return err
		}
		if op.ID == "deliverWorkflowResult" {
			var origin string
			_ = json.Unmarshal(flags["origin_turn_id"], &origin)
			if origin == "" {
				requiredFeatures = append(requiredFeatures, "originless_deliveries")
			}
		}
		if op.ID == "sendChatMessage" {
			if _, ok := flags["protected_context"]; ok || flags["resume_after_seq"] != nil {
				requiredFeatures = append(requiredFeatures, "protected_client_context_v1")
			}
			if _, ok := flags["tool_pii_fields"]; ok {
				requiredFeatures = append(requiredFeatures, "tool_pii_policy_v1")
			}
		}
		if raw, ok := flags["strict_model"]; ok {
			var enabled bool
			if json.Unmarshal(raw, &enabled) != nil || string(raw) == "null" {
				return errors.New("envai: strict_model must be boolean")
			}
			if enabled {
				if !c.config.NativeTasks {
					return &CompatibilityError{Reason: "strict_model requires Config.NativeTasks"}
				}
				requiredFeatures = append(requiredFeatures, "strict_model")
			}
		}
		if raw, ok := flags["notify_origin"]; ok {
			var enabled bool
			if json.Unmarshal(raw, &enabled) != nil || string(raw) == "null" {
				return errors.New("envai: notify_origin must be boolean")
			}
			requiredFeatures = append(requiredFeatures, "delegation_notify_origin")
		}
	}
	for _, feature := range requiredFeatures {
		if !featureAdvertised(capability.Features, feature) {
			return &CompatibilityError{Reason: "server does not advertise " + feature}
		}
	}
	// A protected turn that carries attachments is only safe when the server
	// advertises an explicit protected attachment resolver. Without one the turn
	// is refused locally: it is never downgraded to a plain request.
	if op.ID == "sendChatMessage" && len(ids) > 0 && protectedMessage(body) && !protectedResolverAdvertised(capability.Features) {
		return &CompatibilityError{Reason: "server does not advertise a protected attachment resolver"}
	}
	if op.ID == "uploadChatAttachment" {
		if !featureAdvertised(capability.Features, "chat_attachments") {
			return &CompatibilityError{Reason: "server does not advertise chat_attachments"}
		}
		if !featureAdvertised(capability.Features, "chat_attachment_originals") {
			return &CompatibilityError{Reason: "server does not advertise chat_attachment_originals"}
		}
		// An explicit protected_text upload is only safe when the server
		// advertises protected-text handling alongside the base attachment
		// features. The mode is read from the exact serialized multipart
		// parts, covering both the generated operation and the typed file
		// helper. Native omitted/explicit uploads keep their existing gates.
		if attachmentUploadMode(body) == AttachmentModeProtectedText && !featureAdvertised(capability.Features, "chat_attachment_protected_text") {
			return &CompatibilityError{Reason: "server does not advertise chat_attachment_protected_text"}
		}
	} else if strings.Contains(op.Path, "/attachments") || len(ids) > 0 {
		if !featureAdvertised(capability.Features, "chat_attachments") {
			return &CompatibilityError{Reason: "server does not advertise chat_attachments"}
		}
	}
	if op.ID == "uploadWikiSource" && sourceProcessingMode(body) == "original" && !featureAdvertised(capability.Features, "wiki_original_sources") {
		return &CompatibilityError{Reason: "server does not advertise wiki_original_sources"}
	}
	return nil
}
func featureAdvertised(features []string, name string) bool {
	for _, feature := range features {
		if feature == name {
			return true
		}
	}
	return false
}
func (c *Client) checkAcknowledgment(op operation, resp *http.Response) error {
	if !negotiated(op) {
		return nil
	}
	if c.config.NativeTasks && c.versionFor(op) == "3" && atpOperation(op) {
		values := resp.Header.Values("X-Envai-Extensions")
		if len(values) != 1 || values[0] != "native-tasks-v1" {
			return &CompatibilityError{Reason: "missing or mismatched native-tasks-v1 acknowledgment; mutation outcome may be uncertain, do not automatically retry"}
		}
	}
	values := resp.Header.Values(ContractHeader)
	// Explicit legacy reads remain usable against old servers that predate negotiation.
	if (c.config.LegacyReadOnly || strings.HasSuffix(op.ID, "Legacy")) && len(values) == 0 {
		return nil
	}
	if len(values) != 1 || values[0] != c.versionFor(op) {
		return &CompatibilityError{Reason: "missing or mismatched response acknowledgment"}
	}
	return nil
}
func (c *Client) validateNegotiatedJSON(id string, b []byte) error {
	definitions := map[string]string{
		"deliverWorkflowResult": "NativeDeliveryReceipt",
		"delegateToTeam":        "TeamDelegationReceipt",
		"getDetachedTask":       "DetachedTaskSnapshot",
		"classifyPhase":         "PhaseClassificationResult",
		"classifyChoice":        "ChoiceClassificationResult",
		"startIndependentJob":   "IndependentJobReceipt",
	}
	if definition := definitions[id]; definition != "" {
		if err := validateDefinition("openapi.json", definition, b); err != nil {
			return &ProtocolError{Reason: "invalid native response: " + err.Error()}
		}
	}
	if id == "getCapabilitiesLegacy" || (id == "getCapabilities" && c.config.LegacyReadOnly) {
		var capability struct {
			Version int `json:"protocol_version"`
		}
		if json.Unmarshal(b, &capability) != nil || capability.Version != 2 {
			return &CompatibilityError{Reason: "legacy capabilities must advertise protocol 2"}
		}
	}
	if id == "getCapabilities" && !c.config.LegacyReadOnly {
		var v struct {
			ProtocolVersion int    `json:"protocol_version"`
			ContractVersion int    `json:"contract_version"`
			Supported       []int  `json:"supported_contract_versions"`
			LegacyMode      string `json:"legacy_v2_mode"`
		}
		if json.Unmarshal(b, &v) != nil || v.ProtocolVersion != 3 || v.ContractVersion != 3 || v.LegacyMode != "historical_reads_replay_only" {
			return &CompatibilityError{Reason: "server does not advertise contract 3"}
		}
		supported := false
		for _, n := range v.Supported {
			if n == 3 {
				supported = true
			}
		}
		if !supported {
			return &CompatibilityError{Reason: "server does not support contract 3"}
		}
	}
	if id == "getCompletion" || id == "listCompletions" {
		var root map[string]json.RawMessage
		if json.Unmarshal(b, &root) != nil {
			return &ProtocolError{"invalid completion response"}
		}
		if id == "getCompletion" {
			return validateCompletionJSON(b, c.config.LegacyReadOnly)
		}
		if data := bytes.TrimSpace(root["data"]); len(data) == 0 || data[0] != '[' {
			return &ProtocolError{"completion page data must be an array"}
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(root["data"], &rows); err != nil {
			return &ProtocolError{"invalid completion page"}
		}
		for _, row := range rows {
			if err := validateCompletionJSON(row, c.config.LegacyReadOnly); err != nil {
				return err
			}
		}
	}
	return nil
}
func validateCompletionJSON(b []byte, legacy bool) error {
	var row map[string]json.RawMessage
	if json.Unmarshal(b, &row) != nil {
		return &ProtocolError{"invalid completion"}
	}
	cost, ok := row["cost_usd"]
	if !ok || (legacy && bytes.Equal(bytes.TrimSpace(cost), []byte("null"))) {
		return &ProtocolError{"completion cost is missing or not representable in legacy contract"}
	}
	if err := validateCostFields(b, !legacy); err != nil {
		return err
	}

	if snapshot := row["terminal_snapshot"]; len(snapshot) > 0 && !bytes.Equal(bytes.TrimSpace(snapshot), []byte("null")) {
		var snapshotFields map[string]json.RawMessage
		if json.Unmarshal(snapshot, &snapshotFields) != nil {
			return &ProtocolError{"invalid terminal snapshot"}
		}
		if err := validateCostFields(snapshotFields["data"], !legacy); err != nil {
			return err
		}
		if err := validateDefinition("terminal-snapshot.json", "CompletionTerminalSnapshot", snapshot); err != nil {
			return err
		}
		var identity struct {
			Data struct {
				TurnID string `json:"turn_id"`
			} `json:"data"`
		}
		var id string
		_ = json.Unmarshal(snapshot, &identity)
		_ = json.Unmarshal(row["id"], &id)
		if identity.Data.TurnID != id {
			return &ProtocolError{"terminal snapshot turn does not match completion"}
		}
	}
	return nil
}

// Validate monetary numeric fields before any float64 hydration. Only contract
// containers are traversed; unrelated future extension values remain opaque.
func validateCostFields(b []byte, allowNull bool) error {
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return &ProtocolError{"invalid cost-bearing object"}
	}
	if _, ok := value.(map[string]any); !ok {
		return &ProtocolError{"invalid cost-bearing object"}
	}
	return walkCostFields(value, allowNull, false)
}
func walkCostFields(value any, allowNull, descend bool) error {
	switch object := value.(type) {
	case map[string]any:
		for name, child := range object {
			switch name {
			case "cost_usd", "cost", "chat_cost":
				if child == nil {
					if allowNull {
						continue
					}
					return &ProtocolError{"legacy cost cannot be null"}
				}
				number, ok := child.(json.Number)
				if !ok {
					return &ProtocolError{"cost must be numeric or null"}
				}
				amount, err := number.Float64()
				if err != nil || math.IsInf(amount, 0) || math.IsNaN(amount) || amount < 0 || (amount == 0 && nonzeroDecimalMantissa(number.String())) {
					return &ProtocolError{"cost must be finite and nonnegative"}
				}
			default:
				if descend || name == "usage" || name == "chat_usage" {
					if err := walkCostFields(child, allowNull, true); err != nil {
						return err
					}
				}
			}
		}
	case []any:
		if descend {
			for _, child := range object {
				if err := walkCostFields(child, allowNull, true); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func nonzeroDecimalMantissa(value string) bool {
	for _, r := range value {
		if r == 'e' || r == 'E' {
			break
		}
		if r >= '1' && r <= '9' {
			return true
		}
	}
	return false
}

var schemaCache sync.Map

func validateDefinition(file, definition string, b []byte) error {
	fragment := "#/$defs/"
	if file == "openapi.json" {
		fragment = "#/components/schemas/"
	}
	return validateSchema(file, fragment+definition, b)
}
func validateSchema(file, fragment string, b []byte) error {
	key := file + fragment
	cached, ok := schemaCache.Load(key)
	if !ok {
		compiler := jsonschema.NewCompiler()
		compiler.AssertFormat()
		// The contract uses the ECMA-262 null escape; Go's RE2 spells it differently.
		// Adapt this escape only; retain the byte-exact source and constraint semantics.
		compiler.UseRegexpEngine(func(pattern string) (jsonschema.Regexp, error) {
			return regexp.Compile(strings.ReplaceAll(pattern, `\u0000`, `\x{0000}`))
		})
		compiler.UseLoader(denySchemaLoader{})
		for _, f := range []string{"events.json", "events-v2.json", "wiki.json", "terminal-snapshot.json", "openapi.json", "completion-v2.json"} {
			raw, err := contracts.ReadFile("contract/" + f)
			if err != nil {
				return err
			}
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
			if err != nil {
				return err
			}
			if err = compiler.AddResource("https://sdk.invalid/"+f, doc); err != nil {
				return err
			}
		}
		schema, err := compiler.Compile("https://sdk.invalid/" + key)
		if err != nil {
			return err
		}
		cached, _ = schemaCache.LoadOrStore(key, schema)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		return &ProtocolError{"invalid JSON"}
	}
	if err = cached.(*jsonschema.Schema).Validate(doc); err != nil {
		return &ProtocolError{fmt.Sprintf("invalid %s representation", fragment)}
	}
	return nil
}

// exactCanonicalFields returns an object holding only the values stored under
// the exact canonical keys, together with every remaining field as opaque
// extension data. Go's struct decoding also matches keys case-insensitively
// and lets the later key win, so a case-variant additive field must never
// hydrate or override a typed value: it stays unknown data instead.
func exactCanonicalFields(b []byte, keys []string) ([]byte, map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return nil, nil, err
	}
	if fields == nil {
		return nil, nil, errors.New("envai: object cannot be null")
	}
	canonical := make(map[string]json.RawMessage, len(keys))
	for _, key := range keys {
		if raw, ok := fields[key]; ok {
			canonical[key] = raw
			delete(fields, key)
		}
	}
	body, err := json.Marshal(canonical)
	if err != nil {
		return nil, nil, err
	}
	if len(fields) == 0 {
		return body, nil, nil
	}
	return body, fields, nil
}
func unknownFields(b []byte, keys []string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("envai: object cannot be null")
	}
	for _, key := range keys {
		delete(fields, key)
	}
	if len(fields) == 0 {
		return nil, nil
	}
	return fields, nil
}
func marshalUnknown(value any, extra map[string]json.RawMessage) ([]byte, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(extra) == 0 {
		return b, nil
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(b, &fields); err != nil {
		return nil, err
	}
	for k, v := range extra {
		if _, exists := fields[k]; exists {
			return nil, errors.New("envai: extra field conflicts with typed field")
		}
		fields[k] = v
	}
	return json.Marshal(fields)
}

func (c *Client) versionFor(op operation) string {
	if strings.HasSuffix(op.ID, "Legacy") {
		return "2"
	}
	return c.selectedVersion()
}
