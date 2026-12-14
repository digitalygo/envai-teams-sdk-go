package envai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// AttachmentMode is the optional multipart handling mode of an attachment
// upload. Omitting the mode part keeps the implicit native default; the
// deprecated protected_text mode accepts digital PDFs only. OCR and direct text
// are protected-turn capabilities of the server and are never upload modes.
type AttachmentMode string

const (
	AttachmentModeNative        AttachmentMode = "native"
	AttachmentModeProtectedText AttachmentMode = "protected_text"
)

// attachmentModePart is the multipart field name of the optional mode.
const attachmentModePart = "mode"

// AttachmentUpload is the typed multipart body of a chat attachment upload.
type AttachmentUpload struct {
	File MultipartPart
	// Mode is optional: an unset mode sends no mode part at all, which keeps the
	// server default and the existing caller behavior.
	Mode Optional[AttachmentMode]
}

// Parts returns the multipart parts of the upload. A mode outside the contract
// enum is refused before any request is built, and a file part that would
// duplicate the mode part is refused as well.
func (u AttachmentUpload) Parts() ([]MultipartPart, error) {
	if u.File.Name == "" {
		return nil, errors.New("envai: attachment upload requires a named file part")
	}
	if u.File.Name == attachmentModePart {
		return nil, errors.New("envai: attachment upload file part must not duplicate the mode part")
	}
	parts := []MultipartPart{u.File}
	if !u.Mode.Set {
		return parts, nil
	}
	if u.Mode.Null {
		return nil, errors.New("envai: attachment upload mode must be a string, not null")
	}
	switch u.Mode.Value {
	case AttachmentModeNative, AttachmentModeProtectedText:
	default:
		return nil, fmt.Errorf("envai: unsupported attachment upload mode %q", u.Mode.Value)
	}
	return append(parts, MultipartPart{Name: attachmentModePart, Data: []byte(u.Mode.Value)}), nil
}

// attachmentMessageIDs derives the attachment ids from the exact serialized
// request fields, not only from the typed field. An attachment_ids value
// carried in Extra (with the typed field unset) is therefore subject to the
// same idempotency, protected-resolver and response-correlation gates as a
// typed value; unrelated Extra fields are preserved untouched.
func attachmentMessageIDs(id string, body any) []string {
	if id != "sendChatMessage" || body == nil {
		return nil
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return nil
	}
	raw, ok := fields["attachment_ids"]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	var ids []string
	if json.Unmarshal(raw, &ids) != nil {
		return nil
	}
	return ids
}

// aliasedKeys reports the keys of fields that differ from canonical only by
// case. Go's struct decoding matches such a key case-insensitively and lets
// the later key win, so a payload that carries an alias next to (or instead
// of) the canonical key is ambiguous: the canonical key is never the value the
// caller would receive.
func aliasedKeys(fields map[string]json.RawMessage, canonical string) []string {
	var aliases []string
	for key := range fields {
		if key != canonical && strings.EqualFold(key, canonical) {
			aliases = append(aliases, key)
		}
	}
	sort.Strings(aliases)
	return aliases
}

// attachmentIDAliasKeys returns the serialized sendChatMessage fields that
// carry attachment IDs under a key differing from attachment_ids only by case.
// The exact-field gates cannot see such an alias, so it is refused locally
// instead of relying on the server to ignore it; unrelated Extra fields are
// preserved untouched.
func attachmentIDAliasKeys(id string, body any) []string {
	if id != "sendChatMessage" || body == nil {
		return nil
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return nil
	}
	return aliasedKeys(fields, "attachment_ids")
}

// attachmentUploadMode returns the mode of the exact serialized multipart
// body: only a part named exactly "mode" counts, so the generated operation
// path and the typed file helper are gated on what actually goes on the wire.
func attachmentUploadMode(body any) AttachmentMode {
	parts, ok := body.([]MultipartPart)
	if !ok {
		return ""
	}
	for _, part := range parts {
		if part.Name == attachmentModePart {
			return AttachmentMode(string(part.Data))
		}
	}
	return ""
}
func sameAttachmentIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// UploadAttachmentFile uploads a regular file with the implicit native default,
// exactly as before: no mode part is sent.
func (c *Client) UploadAttachmentFile(ctx context.Context, workspaceID, chatID, path, idempotencyKey, contentType string) (ChatAttachment, error) {
	return c.UploadAttachmentFileWithMode(ctx, workspaceID, chatID, path, idempotencyKey, contentType, Optional[AttachmentMode]{})
}

// UploadAttachmentFileWithMode uploads a regular file with an explicit typed
// mode. An unset mode keeps the implicit native default.
func (c *Client) UploadAttachmentFileWithMode(ctx context.Context, workspaceID, chatID, path, idempotencyKey, contentType string, mode Optional[AttachmentMode]) (ChatAttachment, error) {
	file, err := os.Open(path)
	if err != nil {
		return ChatAttachment{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ChatAttachment{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxWikiSourceBytes {
		return ChatAttachment{}, errors.New("envai: attachment must be a regular file of at most 1,000,000,000 bytes")
	}
	upload := AttachmentUpload{
		File: MultipartPart{Name: "file", Filename: filepath.Base(path), ContentType: contentType, Reader: file, Size: info.Size()},
		Mode: mode,
	}
	parts, err := upload.Parts()
	if err != nil {
		return ChatAttachment{}, err
	}
	return c.UploadChatAttachment(ctx, UploadChatAttachmentParams{WorkspaceID: workspaceID, ChatID: chatID, IdempotencyKey: idempotencyKey, Body: parts})
}
func (c *Client) WaitForAttachment(ctx context.Context, workspaceID, chatID, attachmentID string, interval, timeout time.Duration) (ChatAttachment, error) {
	if interval <= 0 || timeout <= 0 {
		return ChatAttachment{}, errors.New("envai: polling bounds must be positive")
	}
	bounded, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		value, err := c.GetChatAttachment(bounded, GetChatAttachmentParams{WorkspaceID: workspaceID, ChatID: chatID, AttachmentID: attachmentID})
		if err != nil {
			return ChatAttachment{}, err
		}
		if value.Lifecycle == "deleting" || value.Lifecycle == "deleted" || value.Conversion.Status == "completed" || value.Conversion.Status == "failed" && !value.Conversion.Recoverable || value.Conversion.Status == "not_required" && value.Lifecycle == "ready" {
			return value, nil
		}
		timer := time.NewTimer(interval)
		select {
		case <-bounded.Done():
			timer.Stop()
			return ChatAttachment{}, bounded.Err()
		case <-timer.C:
		}
	}
}
