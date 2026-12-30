package envai

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HumanSessionClient, PublicCallbackClient, InternalServiceClient and
// BillingServiceClient expose separate typed credential surfaces. Their core
// is not accessible to callers and never falls back to another credential.
type HumanSessionClient struct{ core *scopedClient }
type PublicCallbackClient struct{ core *scopedClient }
type InternalServiceClient struct{ core *scopedClient }
type BillingServiceClient struct{ core *scopedClient }

// ServiceConfig explicitly permits fixed-origin HTTP only to a trusted private
// service (unqualified service hostname or private/loopback IP). Human/public
// clients never use this opt-in. Prefer HTTPS wherever possible.
type ServiceConfig struct {
	Config
	AllowTrustedPrivateHTTP bool
}

func NewHumanSessionClient(config Config) (*HumanSessionClient, error) {
	c, err := newScopedClient(config, "session", false)
	if err != nil {
		return nil, err
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	c.http.Jar = jar
	return &HumanSessionClient{core: c}, nil
}
func NewPublicCallbackClient(config Config) (*PublicCallbackClient, error) {
	c, err := newScopedClient(config, "public", false)
	if err != nil {
		return nil, err
	}
	return &PublicCallbackClient{core: c}, nil
}
func NewInternalServiceClient(config ServiceConfig, token string) (*InternalServiceClient, error) {
	if !safeCredential(token) || strings.HasPrefix(token, "envai_sk_") {
		return nil, errors.New("envai: invalid internal service credential")
	}
	c, err := newScopedClient(config.Config, "internalServiceBearer", config.AllowTrustedPrivateHTTP)
	if err != nil {
		return nil, err
	}
	c.token = token
	return &InternalServiceClient{core: c}, nil
}
func NewBillingServiceClient(config ServiceConfig, secret []byte) (*BillingServiceClient, error) {
	if len(secret) < 32 || len(bytes.TrimSpace(secret)) == 0 || bytes.HasPrefix(secret, []byte("envai_sk_")) {
		return nil, errors.New("envai: invalid billing service secret")
	}
	for _, b := range secret {
		if b > 127 {
			return nil, errors.New("envai: invalid billing service secret")
		}
	}
	c, err := newScopedClient(config.Config, "billingServiceSignature", config.AllowTrustedPrivateHTTP)
	if err != nil {
		return nil, err
	}
	c.secret = bytes.Clone(secret)
	return &BillingServiceClient{core: c}, nil
}
func safeCredential(value string) bool {
	if value == "" || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if r < 33 || r > 126 {
			return false
		}
	}
	return true
}
func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
func privateServiceHost(host string) bool {
	if loopbackHost(host) {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsPrivate()
	}
	if host == "" || strings.Contains(host, ".") {
		return false
	}
	for _, r := range host {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

type scopedClient struct {
	*Client
	scope     string
	token     string
	secret    []byte
	sessionMu sync.Mutex
	csrf      string
	now       func() time.Time
	random    io.Reader
}

func newScopedClient(config Config, scope string, trustedPrivateHTTP bool) (*scopedClient, error) {
	if config.APIKey != "" || config.LegacyReadOnly || config.NativeTasks {
		return nil, &LocalUnsupportedError{Reason: "scoped client cannot use project credentials, legacy mode or native-task negotiation"}
	}
	u, err := url.Parse(config.BaseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("envai: invalid scoped base URL")
	}
	if u.Scheme == "http" {
		permitted := config.AllowHTTP && loopbackHost(u.Hostname())
		if trustedPrivateHTTP && (scope == "internalServiceBearer" || scope == "billingServiceSignature") && privateServiceHost(u.Hostname()) {
			permitted = true
		}
		if !permitted {
			return nil, errors.New("envai: scoped HTTP requires loopback testing or explicit trusted private service opt-in")
		}
		config.AllowHTTP = true
	}
	if config.JWKSURL != "" {
		j, e := url.Parse(config.JWKSURL)
		if e != nil || j.Scheme != u.Scheme || j.Host != u.Host {
			return nil, errors.New("envai: scoped JWKS URL must use the same origin")
		}
	}
	config.StrictValidation = true
	config.RetryAttempts = 0
	core, err := New(config)
	if err != nil {
		return nil, err
	}
	// Preserve TLS/test transport options but never ambient proxies, cookies or
	// automatic redirects. An opaque RoundTripper cannot enforce these boundaries.
	if core.http.Transport == nil {
		core.http.Transport = http.DefaultTransport
	}
	transport, ok := core.http.Transport.(*http.Transport)
	if !ok {
		return nil, errors.New("envai: scoped clients require an HTTP transport with controllable proxy policy")
	}
	cloned := transport.Clone()
	cloned.Proxy = nil
	core.http.Transport = cloned
	core.http.Jar = nil
	return &scopedClient{Client: core, scope: scope, now: time.Now, random: rand.Reader}, nil
}

// OperationMetadata describes the complete pinned operation inventory;
// Supported scopes are explicit, not inferred from a bearer boolean.
type OperationMetadata struct {
	ID, Method, Path string
	Scopes           []string
	ProjectSurface   bool
}

func OperationInventory() []OperationMetadata {
	raw, err := contracts.ReadFile("contract/operations.json")
	if err != nil {
		return nil
	}
	var ops []operation
	if json.Unmarshal(raw, &ops) != nil {
		return nil
	}
	out := make([]OperationMetadata, 0, len(ops))
	for _, op := range ops {
		out = append(out, OperationMetadata{ID: op.ID, Method: op.Method, Path: op.Path, Scopes: slices.Clone(op.Scopes), ProjectSurface: op.ProjectSurface})
	}
	return out
}
func (c *scopedClient) ids() []string {
	var ids []string
	for _, op := range c.operations {
		if slices.Contains(op.Scopes, c.scope) {
			ids = append(ids, op.ID)
		}
	}
	slices.Sort(ids)
	return ids
}
func (c *HumanSessionClient) OperationIDs() []string    { return c.core.ids() }
func (c *PublicCallbackClient) OperationIDs() []string  { return c.core.ids() }
func (c *InternalServiceClient) OperationIDs() []string { return c.core.ids() }
func (c *BillingServiceClient) OperationIDs() []string  { return c.core.ids() }
func (*HumanSessionClient) Format(s fmt.State, _ rune) {
	fmt.Fprint(s, "envai.HumanSessionClient{credentials:[REDACTED]}")
}
func (*PublicCallbackClient) Format(s fmt.State, _ rune) {
	fmt.Fprint(s, "envai.PublicCallbackClient{}")
}
func (*InternalServiceClient) Format(s fmt.State, _ rune) {
	fmt.Fprint(s, "envai.InternalServiceClient{credentials:[REDACTED]}")
}
func (*BillingServiceClient) Format(s fmt.State, _ rune) {
	fmt.Fprint(s, "envai.BillingServiceClient{credentials:[REDACTED]}")
}

const billingAudience = "envai-billing"

var billingSignatureHeaders = []string{"X-Envai-Billing-Audience", "X-Envai-Billing-Timestamp", "X-Envai-Billing-Nonce", "X-Envai-Billing-Signature"}

func isBillingSignatureHeader(name string) bool {
	return slices.Contains(billingSignatureHeaders, name)
}
func billingSignature(secret []byte, timestamp, nonce, method, path string, body []byte) string {
	digest := sha256.Sum256(body)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(strings.Join([]string{billingAudience, timestamp, nonce, strings.ToUpper(method), path, hex.EncodeToString(digest[:])}, "\n")))
	return hex.EncodeToString(mac.Sum(nil))
}
func (c *scopedClient) signBilling(reqURL *url.URL, method string, body []byte, params map[string]any) error {
	path := reqURL.EscapedPath()
	if reqURL.RawQuery != "" || reqURL.ForceQuery || reqURL.User != nil || reqURL.Fragment != "" || !strings.HasPrefix(path, "/internal/v1/billing/") || strings.ContainsAny(path, "?#@") || len(body) > 128<<10 {
		return errors.New("envai: invalid billing signature request")
	}
	nonceBytes := make([]byte, 16)
	if _, err := io.ReadFull(c.random, nonceBytes); err != nil {
		return errors.New("envai: billing nonce generation failed")
	}
	nonce := hex.EncodeToString(nonceBytes)
	timestamp := strconv.FormatInt(c.now().Unix(), 10)
	for _, name := range billingSignatureHeaders {
		if _, present := params[name]; present {
			return errors.New("envai: billing headers are signer-owned")
		}
	}
	params[billingSignatureHeaders[0]] = billingAudience
	params[billingSignatureHeaders[1]] = timestamp
	params[billingSignatureHeaders[2]] = nonce
	params[billingSignatureHeaders[3]] = billingSignature(c.secret, timestamp, nonce, method, path, body)
	return nil
}
func (c *scopedClient) do(ctx context.Context, id string, params map[string]any, body any, accept string) (*http.Response, error) {
	op, ok := c.operations[id]
	if !ok || !slices.Contains(op.Scopes, c.scope) {
		return nil, &LocalUnsupportedError{Reason: "operation unavailable for this credential scope"}
	}
	if c.scope == "session" && (id == "createImageGeneration" || id == "uploadImage") {
		return nil, &LocalUnsupportedError{Reason: "paid image operation requires project-key admission"}
	}
	// Keep caller-owned parameter maps immutable, including signer-owned headers.
	copied := make(map[string]any, len(params))
	for k, v := range params {
		copied[k] = v
	}
	params = copied
	uri, err := c.requestURLMode(op, params, true)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != c.base.Scheme || u.Host != c.base.Host || u.User != nil {
		return nil, errors.New("envai: scoped request left its configured origin")
	}
	var data []byte
	var ct string
	var reader io.Reader
	validationBody := body
	switch {
	case id == "handleProviderWebhook" || op.Body == "raw-json" || op.Body == "raw-binary":
		raw, ok := body.([]byte)
		if !ok || (raw == nil && id != "handleProviderWebhook") {
			return nil, errors.New("envai: raw callback body required")
		}
		data = bytes.Clone(raw)
		if op.Body == "raw-binary" {
			ct = "application/octet-stream"
		} else {
			ct = "application/json"
			if len(data) != 0 && !json.Valid(data) {
				return nil, &ProtocolError{"invalid raw JSON callback body"}
			}
		}
		if id == "handleProviderWebhook" {
			if raw == nil {
				validationBody = nil
				ct = ""
			} else {
				validationBody = json.RawMessage(data)
			}
		} else {
			validationBody = data
		}
	case op.Body == "multipart":
		parts, ok := body.([]MultipartPart)
		if !ok {
			return nil, errors.New("envai: multipart parts required")
		}
		if err = validateWikiBody(op, body); err != nil {
			return nil, err
		}
		if err = c.validateStrictRequest(op, params, body); err != nil {
			return nil, err
		}
		reader, ct, err = multipartReader(parts)
	default:
		data, ct, err = c.makeBody(op, body)
		if body != nil {
			validationBody = json.RawMessage(data)
		}
	}
	if err != nil {
		return nil, err
	}
	if c.scope == "billingServiceSignature" {
		if err = c.signBilling(u, op.Method, data, params); err != nil {
			return nil, err
		}
	}
	// Signed callback headers can be longer than the ordinary project metadata
	// header budget, but never contain controls/newlines or unbounded values.
	if c.scope == "public" {
		for _, p := range op.Parameters {
			if p.In == "header" {
				if v, ok := params[p.Name]; ok {
					value := fmt.Sprint(v)
					if value == "" || len(value) > 8192 || strings.ContainsAny(value, "\r\n\x00") {
						return nil, errors.New("envai: invalid callback header")
					}
					for _, r := range value {
						if r < 32 || r > 126 {
							return nil, errors.New("envai: invalid callback header")
						}
					}
				}
			}
		}
	} else {
		if err = c.validateOperationParams(op, params); err != nil {
			return nil, err
		}
	}
	if op.Body != "multipart" {
		if err = c.validateStrictRequest(op, params, validationBody); err != nil {
			return nil, err
		}
	}
	if reader == nil && (body != nil || len(data) > 0) {
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, op.Method, uri, reader)
	if err != nil {
		return nil, err
	}
	req.GetBody = nil
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "envai-go/0.1.0")
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if negotiated(op) {
		req.Header.Set(ContractHeader, "3")
	}
	for _, p := range op.Parameters {
		if p.In == "header" {
			if v, ok := params[p.Name]; ok {
				req.Header.Set(p.Name, fmt.Sprint(v))
			}
		}
	}
	switch c.scope {
	case "session":
		if op.Method != "GET" && op.Method != "HEAD" {
			if c.csrf == "" {
				return nil, &LocalUnsupportedError{Reason: "human mutation requires a fresh GetAuthCsrf receipt"}
			}
			req.Header.Set("X-CSRF-TOKEN", c.csrf)
			if id == "login" || id == "logout" || id == "resetPassword" || id == "registerUser" || id == "registerFromInvitation" {
				c.csrf = ""
			}
		}
		if id == "getAuthCsrf" {
			c.csrf = ""
		}
	case "internalServiceBearer":
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	start := time.Now()
	resp, err := c.http.Do(req)
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	if c.config.Observer != nil {
		c.config.Observer(RequestObservation{id, status, 0, time.Since(start)})
	}
	if err != nil {
		return nil, transportFailure(id, err)
	}
	if status < 200 || status >= 300 {
		return nil, c.apiError(resp, nil)
	}
	if err = validateStrictStatus(op, status); err != nil {
		resp.Body.Close()
		return nil, err
	}
	if err = c.checkAcknowledgment(op, resp); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return resp, nil
}
func (c *scopedClient) lockSession() func() {
	if c.scope == "session" {
		c.sessionMu.Lock()
		return c.sessionMu.Unlock
	}
	return func() {}
}
func (c *scopedClient) call(ctx context.Context, id string, params map[string]any, body, out any) error {
	unlock := c.lockSession()
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
	defer cancel()
	resp, err := c.do(ctx, id, params, body, "application/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, c.config.MaxResponseBytes+1))
	if err != nil {
		return transportFailure(id, err)
	}
	if int64(len(raw)) > c.config.MaxResponseBytes {
		return errors.New("envai: response exceeds configured limit")
	}
	op := c.operations[id]
	if id == "getProjectLogs" {
		raw, err = normalizeProjectLogEntryMetadata(raw)
		if err != nil {
			return err
		}
	}
	if err = c.validateStrictResponse(op, resp.StatusCode, raw); err != nil {
		return err
	}
	if op.Unwrap {
		var envelope map[string]json.RawMessage
		if json.Unmarshal(raw, &envelope) != nil {
			return &ProtocolError{"invalid JSON response"}
		}
		var ok bool
		raw, ok = envelope["data"]
		if !ok {
			return &ProtocolError{"response is missing data"}
		}
	}
	if id == "getAuthCsrf" {
		var fields map[string]json.RawMessage
		var token string
		if json.Unmarshal(raw, &fields) != nil || json.Unmarshal(fields["csrf_token"], &token) != nil || !safeCredential(token) || len(aliasedKeys(fields, "csrf_token")) > 0 {
			return &ProtocolError{"invalid CSRF receipt"}
		}
		if err = json.Unmarshal(raw, out); err != nil {
			return &ProtocolError{"invalid CSRF response"}
		}
		c.csrf = token
		return nil
	}
	if err = json.Unmarshal(raw, out); err != nil {
		return &ProtocolError{"invalid JSON response shape"}
	}
	return nil
}
func (c *scopedClient) download(ctx context.Context, id string, params map[string]any, body any) (*Download, error) {
	unlock := c.lockSession()
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
	resp, err := c.do(ctx, id, params, body, "*/*")
	if err != nil {
		cancel()
		return nil, err
	}
	return &Download{Body: &cancelBody{ReadCloser: resp.Body, cancel: cancel}, Header: resp.Header, Status: resp.StatusCode}, nil
}
