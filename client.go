package envai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"io"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed contract/*.json
var contracts embed.FS

type Config struct {
	// StrictValidation validates canonical HTTP parameters/bodies before preflight
	// and JSON success responses before unwrapping. The default remains additive.
	StrictValidation bool
	// NativeTasks opts into native-tasks-v1 discovery, streams, admissions and tool outputs.
	NativeTasks bool
	// LegacyReadOnly selects strict ATP v2 historical reads; all mutations are rejected.
	LegacyReadOnly   bool
	BaseURL          string
	APIKey           string
	JWKSURL          string
	HTTPClient       *http.Client
	RequestTimeout   time.Duration
	MaxResponseBytes int64
	RetryAttempts    int
	RetryDelay       time.Duration
	AllowHTTP        bool
	Observer         func(RequestObservation)
}

type RequestObservation struct {
	Operation string
	Status    int
	Attempt   int
	Duration  time.Duration
}
type operation struct {
	ID             string      `json:"id"`
	Method         string      `json:"method"`
	Path           string      `json:"path"`
	Authenticated  bool        `json:"authenticated"`
	Scopes         []string    `json:"scopes"`
	ProjectSurface bool        `json:"project_surface"`
	Kind           string      `json:"kind"`
	Body           string      `json:"body"`
	Unwrap         bool        `json:"unwrap"`
	Parameters     []parameter `json:"parameters"`
}
type parameter struct {
	Name     string `json:"name"`
	In       string `json:"in"`
	Required bool   `json:"required"`
	Repeated bool   `json:"repeated"`
}
type Client struct {
	config     Config
	base       *url.URL
	http       *http.Client
	operations map[string]operation
}

// TransportError is a network, cancellation or deadline failure. Cause retains
// errors.Is/errors.As semantics while Error omits URLs and credential material.
type TransportError struct {
	Operation string
	Cause     error
}

func (e *TransportError) Error() string {
	return "envai: transport request failed during " + e.Operation
}
func (e *TransportError) Unwrap() error { return e.Cause }
func transportFailure(operation string, err error) error {
	if err == nil {
		return nil
	}
	return &TransportError{Operation: operation, Cause: sanitizeTransportError(err)}
}

type APIError struct {
	Status     int
	Type       string
	Code       string
	Message    string
	Details    json.RawMessage
	RequestID  string
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	return fmt.Sprintf("envai: HTTP %d (%s/%s)", e.Status, e.Type, e.Code)
}

// ErrAPIKeyManagementUnsupported indicates a session-only administration operation.
// This bearer/project-key client never sends these requests or capability preflights.
var ErrAPIKeyManagementUnsupported = errors.New("envai: API key management requires a human session and CSRF; bearer/project-key clients are unsupported")

// LocalUnsupportedError is a refusal the SDK raises before any request is
// built. Nothing is sent, not even a capability preflight, so a locally refused
// call never mutates or discloses anything.
type LocalUnsupportedError struct{ Reason string }

func (e *LocalUnsupportedError) Error() string { return "envai: locally unsupported: " + e.Reason }

type ProtocolError struct{ Reason string }

func (e *ProtocolError) Error() string { return "envai: protocol violation: " + e.Reason }

type MultipartPart struct {
	Name        string
	Filename    string
	ContentType string
	Data        []byte
	// Reader and Size enable bounded streaming instead of buffering Data.
	Reader io.Reader
	Size   int64
}
type Download struct {
	Body   io.ReadCloser
	Header http.Header
	Status int
}

func (d *Download) Close() error { return d.Body.Close() }

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error { defer b.cancel(); return b.ReadCloser.Close() }

func New(config Config) (*Client, error) {
	u, err := url.Parse(config.BaseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && config.AllowHTTP)) {
		return nil, errors.New("envai: base URL must be HTTPS, without credentials, query or fragment; HTTP requires AllowHTTP")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path == "" {
		u.Path = "/api/v1"
	}
	if !strings.HasSuffix(u.Path, "/api/v1") {
		return nil, errors.New("envai: base URL must end with /api/v1")
	}
	if strings.ContainsAny(config.APIKey, "\r\n") {
		return nil, errors.New("envai: invalid API key")
	}
	if config.RequestTimeout == 0 {
		config.RequestTimeout = 60 * time.Second
	}
	if config.RequestTimeout < 0 || config.RetryAttempts < 0 || config.RetryAttempts > 10 {
		return nil, errors.New("envai: invalid timeout or retry budget")
	}
	if config.MaxResponseBytes == 0 {
		config.MaxResponseBytes = 8 << 20
	}
	if config.MaxResponseBytes < 1 || config.MaxResponseBytes == int64(^uint64(0)>>1) {
		return nil, errors.New("envai: invalid response limit")
	}
	if config.RetryDelay == 0 {
		config.RetryDelay = 250 * time.Millisecond
	}
	if config.RetryDelay < 0 {
		return nil, errors.New("envai: invalid retry delay")
	}
	hc := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 10 * time.Second}}
	if config.HTTPClient != nil {
		*hc = *config.HTTPClient
	}
	hc.Jar = nil // Project-key requests never carry ambient human-session cookies.
	hc.Timeout = 0
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if config.JWKSURL == "" {
		j := *u
		j.Path = "/.well-known/jwks.json"
		j.RawPath = ""
		config.JWKSURL = j.String()
	}
	j, err := url.Parse(config.JWKSURL)
	if err != nil || (j.Scheme != "https" && !(j.Scheme == "http" && config.AllowHTTP)) || j.Host == "" || j.User != nil || j.Fragment != "" || j.RawQuery != "" {
		return nil, errors.New("envai: JWKS URL must use an allowed HTTP(S) origin without credentials or query")
	}
	data, _ := contracts.ReadFile("contract/operations.json")
	var list []operation
	if err = json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	c := &Client{config: config, base: u, http: hc, operations: map[string]operation{}}
	for _, op := range list {
		c.operations[op.ID] = op
	}
	return c, nil
}

func (c *Client) OperationIDs() []string {
	list := make([]string, 0, len(c.operations))
	for id, op := range c.operations {
		if op.ProjectSurface {
			list = append(list, id)
		}
	}
	slices.Sort(list)
	return list
}
func (c *Client) requestURL(op operation, params map[string]any) (string, error) {
	return c.requestURLMode(op, params, false)
}

func (c *Client) requestURLMode(op operation, params map[string]any, scoped bool) (string, error) {
	path := op.Path
	if !scoped && atpOperation(op) {
		path = strings.TrimPrefix(path, "/atp/v3")
		if !c.config.LegacyReadOnly && !strings.HasSuffix(op.ID, "Legacy") {
			path = "/atp/v3" + path
		}
	}
	q := url.Values{}
	allowed := map[string]bool{}
	for _, p := range op.Parameters {
		allowed[p.Name] = true
		v, exists := params[p.Name]
		if p.Required && (!exists || v == nil || fmt.Sprint(v) == "") {
			if scoped && slices.Contains(op.Scopes, "billingServiceSignature") && isBillingSignatureHeader(p.Name) {
				continue
			}
			return "", fmt.Errorf("envai: required parameter %s missing", p.Name)
		}
		if !exists {
			continue
		}
		if v == nil {
			if p.Repeated {
				return "", fmt.Errorf("envai: parameter %s must be a string list", p.Name)
			}
			continue
		}
		value := fmt.Sprint(v)
		if p.In == "path" {
			if value == "." || value == ".." || strings.ContainsAny(value, "/\\\x00") {
				return "", errors.New("envai: invalid path parameter")
			}
			path = strings.ReplaceAll(path, "{"+p.Name+"}", url.PathEscape(value))
		} else if p.In == "query" {
			if p.Repeated {
				values, ok := v.([]string)
				if !ok || len(values) == 0 {
					return "", fmt.Errorf("envai: parameter %s must be a nonempty string list", p.Name)
				}
				for _, item := range values {
					q.Add(p.Name, item)
				}
			} else {
				q.Set(p.Name, value)
			}
		}
	}
	for k := range params {
		if !allowed[k] {
			return "", fmt.Errorf("envai: unknown parameter %s", k)
		}
	}
	u := *c.base
	if op.ID == "getWikiWebhookJwks" {
		u.Path = "/.well-known/wiki-webhook-jwks.json"
		u.RawPath = ""
		u.RawQuery = ""
		return u.String(), nil
	}
	if op.ID == "getJwks" {
		return c.config.JWKSURL, nil
	}
	basePath, escapedBase := c.base.Path, c.base.EscapedPath()
	if scoped && slices.Contains(op.Scopes, "billingServiceSignature") {
		basePath = ""
		escapedBase = ""
	}
	u.Path = basePath + path
	u.RawPath = ""
	if strings.Contains(path, "%") {
		raw := escapedBase + path
		decoded, err := url.PathUnescape(raw)
		if err != nil {
			return "", err
		}
		u.Path = decoded
		u.RawPath = raw
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (c *Client) makeBody(op operation, body any) ([]byte, string, error) {
	if body == nil {
		return nil, "", nil
	}
	if op.Body == "multipart" {
		parts, ok := body.([]MultipartPart)
		if !ok {
			return nil, "", errors.New("envai: multipart parts required")
		}
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		for _, p := range parts {
			if p.Name == "" || strings.ContainsAny(p.Name+p.Filename+p.ContentType, "\r\n") {
				return nil, "", errors.New("envai: invalid multipart metadata")
			}
			h := textproto.MIMEHeader{}
			disp := `form-data; name="` + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(p.Name) + `"`
			if p.Filename != "" {
				disp += `; filename="` + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(p.Filename) + `"`
			}
			h.Set("Content-Disposition", disp)
			if p.ContentType != "" {
				h.Set("Content-Type", p.ContentType)
			}
			part, err := w.CreatePart(h)
			if err != nil {
				return nil, "", err
			}
			if _, err = part.Write(p.Data); err != nil {
				return nil, "", err
			}
		}
		if err := w.Close(); err != nil {
			return nil, "", err
		}
		return b.Bytes(), w.FormDataContentType(), nil
	}
	data, err := json.Marshal(body)
	return data, "application/json", err
}

func (c *Client) do(ctx context.Context, id string, params map[string]any, body any, accept string) (*http.Response, error) {
	op, ok := c.operations[id]
	if !ok {
		return nil, errors.New("envai: unknown operation")
	}
	if !op.ProjectSurface {
		return nil, &LocalUnsupportedError{Reason: "operation requires a separately scoped SDK client"}
	}
	if op.Path == "/api-keys" || strings.HasPrefix(op.Path, "/api-keys/") {
		return nil, ErrAPIKeyManagementUnsupported
	}
	uri, err := c.requestURL(op, params)
	if err != nil {
		return nil, err
	}
	if op.Authenticated && c.config.APIKey == "" {
		return nil, errors.New("envai: API key is required")
	}
	if err = c.validateOperationParams(op, params); err != nil {
		return nil, err
	}
	if err = validateWikiBody(op, body); err != nil {
		return nil, err
	}
	if op.ID == "sendChatMessage" {
		data, marshalErr := json.Marshal(body)
		if marshalErr != nil {
			return nil, marshalErr
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &fields) != nil {
			return nil, errors.New("envai: invalid message body")
		}
		if _, privacyErr := messagePrivacy(fields); privacyErr != nil {
			return nil, privacyErr
		}
		if raw, exists := fields["model"]; exists {
			var model string
			if string(raw) == "null" || json.Unmarshal(raw, &model) != nil || model == "" || strings.TrimSpace(model) != model {
				return nil, errors.New("envai: model must be a nonempty unpadded string")
			}
		}
	}
	if op.ID == "sendChatMessageWithModel" {
		raw, marshalErr := json.Marshal(body)
		if marshalErr != nil || validateDefinition("openapi.json", "ChatMessageWithModelRequest", raw) != nil {
			return nil, errors.New("envai: invalid client turn context request")
		}
		key, _ := params["Idempotency-Key"].(string)
		if strings.TrimSpace(key) == "" {
			return nil, errors.New("envai: client turn context requires Idempotency-Key")
		}
	}
	if c.config.StrictValidation {
		if err = c.validateStrictRequest(op, params, body); err != nil {
			return nil, err
		}
	}
	if err = c.checkMutation(ctx, op, params, body); err != nil {
		return nil, err
	}
	var data []byte
	var ct string
	var streaming io.Reader
	if op.Body == "multipart" {
		if parts, ok := body.([]MultipartPart); ok {
			streaming, ct, err = multipartReader(parts)
		} else {
			err = errors.New("envai: multipart parts required")
		}
	} else {
		data, ct, err = c.makeBody(op, body)
	}
	if err != nil {
		return nil, err
	}
	jobWait, _ := ctx.Value(jobWaitKey{}).(context.Context)
	for attempt := 0; ; attempt++ {
		var reader io.Reader = bytes.NewReader(data)
		if streaming != nil {
			reader = streaming
		}
		req, err := http.NewRequestWithContext(ctx, op.Method, uri, reader)
		if err != nil {
			return nil, err
		}
		// Prevent net/http from replaying a buffered POST merely because it carries
		// an Idempotency-Key after an ambiguous reused-connection failure.
		if op.Method != "GET" {
			req.GetBody = nil
		}
		req.Header.Set("Accept", accept)
		if negotiated(op) {
			req.Header.Set(ContractHeader, c.versionFor(op))
			if c.config.NativeTasks && c.versionFor(op) == "3" {
				req.Header.Set("X-Envai-Extensions", "native-tasks-v1")
			}
		}
		for _, p := range op.Parameters {
			if p.In == "header" {
				if v, ok := params[p.Name]; ok {
					req.Header.Set(p.Name, fmt.Sprint(v))
				}
			}
		}
		req.Header.Set("User-Agent", "envai-go/0.1.0")
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		if op.Authenticated {
			req.Header.Set("Authorization", "Bearer "+c.config.APIKey)
		}
		if op.ID == "recoverChatDictionary" || op.ID == "recoverProtectedContext" {
			req.Header.Set("Cache-Control", "no-store")
		}
		if jobWait != nil {
			if stop := jobWaitStop(jobWait); stop != nil {
				return nil, stop
			}
			if stop := jobWaitStop(ctx); stop != nil {
				return nil, transportFailure(id, stop)
			}
		}
		start := time.Now()
		resp, err := c.http.Do(req)
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		if c.config.Observer != nil {
			c.config.Observer(RequestObservation{id, status, attempt, time.Since(start)})
		}
		if jobWait != nil {
			if stop := jobWaitStop(jobWait); stop != nil {
				if err == nil {
					resp.Body.Close()
				}
				return nil, stop
			}
		}
		if err != nil {
			return nil, transportFailure(id, err)
		}
		if op.Method == "GET" && op.Kind == "json" && attempt < c.config.RetryAttempts && (status == 429 || status == 502 || status == 503 || status == 504) {
			delay := time.Duration(float64(c.config.RetryDelay*time.Duration(1<<attempt)) * (0.8 + 0.4*rand.Float64()))
			if d := retryAfter(resp.Header.Get("Retry-After")); d > delay {
				delay = d
			}
			resp.Body.Close()
			if err := wait(ctx, delay); err != nil {
				return nil, transportFailure(id, err)
			}
			continue
		}
		if status < 200 || status >= 300 {
			if op.ID == "recoverChatDictionary" && status == http.StatusNotFound {
				versions := resp.Header.Values(ContractHeader)
				if len(versions) != 0 && (len(versions) != 1 || versions[0] != "3") {
					resp.Body.Close()
					return nil, &CompatibilityError{Reason: "mismatched dictionary recovery response acknowledgment"}
				}
			}
			if op.ID == "recoverProtectedContext" || (op.ID == "sendChatMessage" && protectedMessage(body)) {
				return nil, c.protectedAPIError(resp, op.ID)
			}
			apiErr := c.apiError(resp, jobWait)
			var api *APIError
			if negotiated(op) && errors.As(apiErr, &api) && contractUnavailable(op, status, api, c.config.LegacyReadOnly) {
				return nil, &CompatibilityError{Reason: "selected contract endpoint is unavailable or requires an upgrade", Cause: apiErr}
			}
			return nil, apiErr
		}
		if op.ID == "recoverChatDictionary" && status != http.StatusOK {
			resp.Body.Close()
			return nil, &ProtocolError{"invalid dictionary response status"}
		}
		if c.config.StrictValidation {
			if err = validateStrictStatus(op, status); err != nil {
				resp.Body.Close()
				return nil, err
			}
		}
		if err = c.checkAcknowledgment(op, resp); err != nil {
			resp.Body.Close()
			return nil, err
		}
		return resp, nil
	}
}

// contractUnavailable reports the answers that mean the selected contract route
// itself is missing or requires an upgrade. A server error envelope that names a
// different condition (a disabled product capability, an unknown chat or task) is
// the server's own answer and is surfaced as an API error. An envelope-less 404
// still means the negotiated endpoint does not exist.
func contractUnavailable(op operation, status int, api *APIError, legacyReadOnly bool) bool {
	if status == 400 && api.Code == "unsupported_contract_version" {
		return true
	}
	if status == 426 {
		return api.Code == "contract_upgrade_required" || api.Type == "contract_upgrade_required" || (api.Code == "" && api.Type == "")
	}
	return status == 404 && api.Code != "task_unknown" && op.ID != "recoverChatDictionary" && atpOperation(op) && !legacyReadOnly && api.Type == "" && api.Code == ""
}

func sanitizeTransportError(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}
func retryAfter(value string) time.Duration {
	if n, err := strconv.ParseInt(value, 10, 64); err == nil && n >= 0 && n < 86400*365 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(value); err == nil && time.Until(t) > 0 {
		return time.Until(t)
	}
	return 0
}
func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// A protected endpoint is not a trusted source of diagnostic text. Decode
// only its bounded canonical error envelope and retain exact recovery codes for
// the status/operation combinations defined by the server.
func (c *Client) protectedAPIError(resp *http.Response, operation string) error {
	defer resp.Body.Close()
	result := &APIError{Status: resp.StatusCode}
	const limit = 32768
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return result
	}
	var envelope, fields map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil || len(aliasedKeys(envelope, "error")) != 0 ||
		json.Unmarshal(envelope["error"], &fields) != nil || len(aliasedKeys(fields, "code")) != 0 {
		return result
	}
	var code string
	if json.Unmarshal(fields["code"], &code) == nil {
		result.Code = protectedRecoveryCode(operation, result.Status, code)
	}
	return result
}

func (c *Client) apiError(resp *http.Response, jobWait context.Context) error {
	defer resp.Body.Close()
	e := &APIError{Status: resp.StatusCode, RequestID: resp.Header.Get("X-Request-ID"), RetryAfter: retryAfter(resp.Header.Get("Retry-After"))}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, c.config.MaxResponseBytes))
	if jobWait != nil {
		if stop := jobWaitStop(jobWait); stop != nil {
			return stop
		}
	}
	var wire struct {
		Error struct {
			Type    string          `json:"type"`
			Code    string          `json:"code"`
			Message string          `json:"message"`
			Details json.RawMessage `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(b, &wire) == nil {
		e.Type = wire.Error.Type
		e.Code = wire.Error.Code
		e.Message = wire.Error.Message
		e.Details = wire.Error.Details
	}
	return e
}
func (c *Client) call(ctx context.Context, id string, params map[string]any, body any, out any) error {
	var expectedClientTurnDigest string
	if id == "sendChatMessageWithModel" {
		submitted, err := json.Marshal(body)
		if err != nil {
			return errors.New("envai: invalid client turn context request")
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(submitted, &fields) != nil {
			return errors.New("envai: invalid client turn context request")
		}
		contextJSON, err := jsoncanonicalizer.Transform(fields["client_turn_context"])
		if err != nil {
			return errors.New("envai: invalid client turn context canonical JSON")
		}
		digest := sha256.Sum256(contextJSON)
		expectedClientTurnDigest = hex.EncodeToString(digest[:])
		body = json.RawMessage(submitted)
	}
	ctx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
	defer cancel()
	resp, err := c.do(ctx, id, params, body, "application/json")
	if err != nil {
		if id == "recoverProtectedContext" {
			return sanitizePrivacyReadFailure(id, err)
		}
		if id == "recoverChatDictionary" {
			return sanitizeDictionaryFailure(err)
		}
		if id == "sendChatMessage" && protectedMessage(body) {
			var compatibility *CompatibilityError
			if errors.As(err, &compatibility) {
				return &CompatibilityError{Reason: compatibility.Reason}
			}
		}
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, c.config.MaxResponseBytes+1))
	if jobWait, _ := ctx.Value(jobWaitKey{}).(context.Context); jobWait != nil {
		if stop := jobWaitStop(jobWait); stop != nil {
			return stop
		}
	}
	if err != nil {
		err = transportFailure(id, err)
		if id == "recoverProtectedContext" {
			return sanitizePrivacyReadFailure(id, err)
		}
		if id == "recoverChatDictionary" {
			return sanitizeDictionaryFailure(err)
		}
		return err
	}
	if int64(len(b)) > c.config.MaxResponseBytes {
		return errors.New("envai: response exceeds configured limit")
	}
	if id == "sendChatMessageWithModel" {
		var receipt map[string]json.RawMessage
		var digest string
		if resp.StatusCode != 202 || json.Unmarshal(b, &receipt) != nil || json.Unmarshal(receipt["client_turn_context_digest"], &digest) != nil || digest != expectedClientTurnDigest {
			return &ProtocolError{"invalid client turn context acceptance"}
		}
	}
	if id == "sendChatMessage" && protectedMessage(body) {
		if err = validateProtectedAcceptance(resp.StatusCode, b); err != nil {
			return err
		}
	}
	if id == "recoverProtectedContext" {
		snapshot, ok := out.(*ProtectedContextResponse)
		if !ok || resp.StatusCode != 200 || validateDefinition("openapi.json", "ProtectedContextResponse", b) != nil || json.Unmarshal(b, snapshot) != nil {
			return &ProtocolError{"invalid protected context response"}
		}
		if snapshot.TurnID != params["turn_id"] {
			*snapshot = ProtectedContextResponse{}
			return &CompatibilityError{Reason: "protected context did not match requested turn"}
		}
		return nil
	}
	if id == "recoverChatDictionary" {
		dictionary, ok := out.(*DictionaryRecoveryResponse)
		if !ok || json.Unmarshal(b, dictionary) != nil {
			return &ProtocolError{"invalid dictionary recovery response"}
		}
		if err = dictionary.checkScope(params); err != nil {
			*dictionary = DictionaryRecoveryResponse{}
		}
		return err
	}
	if id == "getProjectLogs" {
		b, err = normalizeProjectLogEntryMetadata(b)
		if err != nil {
			return err
		}
	}
	if c.config.StrictValidation {
		if err = c.validateStrictResponse(c.operations[id], resp.StatusCode, b); err != nil {
			return err
		}
	}
	if c.operations[id].Unwrap {
		var envelope map[string]json.RawMessage
		if err = json.Unmarshal(b, &envelope); err != nil {
			return &ProtocolError{"invalid JSON response"}
		}
		var ok bool
		b, ok = envelope["data"]
		if !ok {
			return &ProtocolError{"response is missing data"}
		}
	}
	// An explicit protected_text upload must be confirmed by the exact
	// response mode echo, and by that echo alone: a case-variant alias of mode
	// would hydrate the returned attachment with the later value, so an
	// ambiguous response is unconfirmed too. Without a confirmation the
	// outcome is unconfirmed: the caller receives no attachment to use (as
	// protected or as native) and the mutation is never retried.
	if id == "uploadChatAttachment" && attachmentUploadMode(body) == AttachmentModeProtectedText {
		var fields map[string]json.RawMessage
		if json.Unmarshal(b, &fields) != nil || string(bytes.TrimSpace(fields["mode"])) != `"protected_text"` || len(aliasedKeys(fields, "mode")) > 0 {
			return &CompatibilityError{Reason: "protected_text upload response did not echo mode protected_text; upload outcome is unconfirmed, do not retry or use as native"}
		}
	}
	if ids := attachmentMessageIDs(id, body); len(ids) > 0 {
		var fields map[string]json.RawMessage
		var acceptedIDs []string
		if json.Unmarshal(b, &fields) != nil {
			return &ProtocolError{"message acceptance omitted or changed attachment IDs"}
		}
		raw, correlated := fields["attachment_ids"]
		if !correlated || json.Unmarshal(raw, &acceptedIDs) != nil || !sameAttachmentIDs(ids, acceptedIDs) || len(aliasedKeys(fields, "attachment_ids")) > 0 {
			return &ProtocolError{"message acceptance omitted or changed attachment IDs"}
		}
	}
	if err = c.validateNegotiatedJSON(id, b); err != nil {
		return err
	}
	if id == "getDetachedTask" {
		var task struct {
			Origin string `json:"origin_turn_id"`
		}
		if json.Unmarshal(b, &task) == nil && task.Origin == "" {
			if err = c.requireFeatures(ctx, "independent_jobs"); err != nil {
				return err
			}
		}
	}
	if err = validateNativeIdentity(id, params, body, b); err != nil {
		return err
	}
	if err = json.Unmarshal(b, out); err != nil {
		return &ProtocolError{"invalid JSON response shape"}
	}
	return transportFailure(id, ctx.Err())
}
func (c *Client) download(ctx context.Context, id string, params map[string]any, body any) (*Download, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
	resp, err := c.do(ctx, id, params, body, "*/*")
	if err != nil {
		cancel()
		return nil, err
	}
	return &Download{Body: &cancelBody{ReadCloser: resp.Body, cancel: cancel}, Header: resp.Header, Status: resp.StatusCode}, nil
}

func (c Config) Format(state fmt.State, verb rune) {
	fmt.Fprint(state, "envai.Config{APIKey:[REDACTED]}")
}
func (c *Client) Format(state fmt.State, verb rune) {
	fmt.Fprintf(state, "envai.Client{base_url:%q, credentials:[REDACTED]}", c.base.String())
}
