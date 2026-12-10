package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dkotik/mdsend"
	"github.com/dkotik/mdsend/header"
	"github.com/dkotik/mdsend/queue"
	resendsdk "github.com/resend/resend-go/v4"
)

type migrationQueue struct {
	queue.Queue
	listAttachments func(context.Context, string) iter.Seq2[mdsend.Attachment, error]
}

func (q migrationQueue) ListAttachments(ctx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error] {
	return q.listAttachments(ctx, letterID)
}

type migrationRoundTripper func(*http.Request) (*http.Response, error)

func (f migrationRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSDKMigrationResendIdempotency(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		seedKey    string
		messageIDs [2]string
	}{
		{
			name:       "shared seed keeps recipients distinct and retry stable",
			seedKey:    "shared-letter-seed",
			messageIDs: [2]string{"persisted-message-first", "persisted-message-second"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			q := migrationQueue{listAttachments: func(context.Context, string) iter.Seq2[mdsend.Attachment, error] {
				return func(func(mdsend.Attachment, error) bool) {}
			}}
			var keys []string
			var recipients []string
			client := resendsdk.NewCustomClient(&http.Client{Transport: migrationRoundTripper(func(r *http.Request) (*http.Response, error) {
				defer r.Body.Close()
				values := r.Header.Values("Idempotency-Key")
				if len(values) != 1 {
					t.Fatalf("Idempotency-Key = %q, want exactly one value", values)
				}
				keys = append(keys, values[0])
				var payload struct {
					To []string `json:"to"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if len(payload.To) != 1 {
					t.Fatalf("recipients = %q, want exactly one", payload.To)
				}
				recipients = append(recipients, payload.To[0])
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"provider-message-id"}`)), Request: r}, nil
			})}, "migration-key")
			client.BaseURL = &url.URL{Scheme: "https", Host: "resend.example.test", Path: "/"}
			s := sender{Client: client, Queue: q}
			first := mdsend.Message{
				ID:       tt.messageIDs[0],
				LetterID: "migration-letter",
				SeedKey:  tt.seedKey,
				From:     mail.Address{Address: "sender@example.test"},
				To:       mail.Address{Address: "first@example.test"},
				Subject:  "SDK migration idempotency",
				Text:     "Shared letter, separate deliveries",
			}
			second := first
			second.ID = tt.messageIDs[1]
			second.To = mail.Address{Address: "second@example.test"}
			for i, message := range []mdsend.Message{first, second, first} {
				id, err := s.SendMail(t.Context(), message)
				if err != nil {
					t.Fatalf("send %d: %v", i, err)
				}
				if id != "provider-message-id" {
					t.Errorf("send %d: provider ID = %q", i, id)
				}
				if len(keys) != i+1 || len(recipients) != i+1 {
					t.Fatalf("send %d: captured %d keys and %d recipients, want %d each", i, len(keys), len(recipients), i+1)
				}
				if keys[i] != message.ID || recipients[i] != message.To.String() {
					t.Errorf("send %d: key=%q recipient=%q, want key=%q recipient=%q", i, keys[i], recipients[i], message.ID, message.To.String())
				}
			}
			if keys[0] == keys[1] {
				t.Errorf("different recipients share Idempotency-Key %q", keys[0])
			}
			if keys[2] != keys[0] {
				t.Errorf("retry key = %q, want original key %q", keys[2], keys[0])
			}
		})
	}
}

func TestSDKMigrationResend(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		messageID  string
		cancelSend bool
	}{
		{name: "message ID becomes Idempotency-Key header", messageID: "migration/message/recipient"},
		{name: "empty message ID omits Idempotency-Key header"},
		{name: "request observes caller cancellation", messageID: "migration/canceled", cancelSend: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			type contextKey struct{}
			ctx, cancel := context.WithTimeout(context.WithValue(t.Context(), contextKey{}, "migration-context"), time.Minute)
			defer cancel()
			message := mdsend.Message{
				ID:       tt.messageID,
				LetterID: "migration-letter",
				SeedKey:  "shared-letter-seed-not-message-id",
				From:     mail.Address{Name: "Sender", Address: "sender@verified.example.test"},
				To:       mail.Address{Name: "Recipient", Address: "recipient@other.example.test"},
				Subject:  "SDK migration",
				Text:     "Plain text body",
				HTML:     `<p>HTML body</p><img src="cid:logo@example.test">`,
				Headers:  []header.Header{{Name: "X-Migration", Value: "resend-v4"}},
			}
			attachments := []mdsend.Attachment{
				{Name: "report.bin", ContentType: "application/octet-stream", Content: []byte{0, 1, 2, 3, 255}},
				{Name: "logo.png", ContentType: "image/png", ContentID: "<logo@example.test>", Content: []byte{137, 80, 78, 71, 0, 255, 254}},
			}
			queueCalls := 0
			q := migrationQueue{listAttachments: func(gotCtx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error] {
				queueCalls++
				if gotCtx != ctx {
					t.Error("attachment lookup did not receive caller context")
				}
				if letterID != message.LetterID {
					t.Errorf("attachment letter ID = %q, want %q", letterID, message.LetterID)
				}
				return func(yield func(mdsend.Attachment, error) bool) {
					for _, a := range attachments {
						if !yield(a, nil) {
							return
						}
					}
				}
			}}
			const responseID = "provider-resend-message-id"
			requests := 0
			client := resendsdk.NewCustomClient(&http.Client{Transport: migrationRoundTripper(func(r *http.Request) (*http.Response, error) {
				requests++
				defer r.Body.Close()
				if r.Method != http.MethodPost || r.URL.String() != "https://resend.example.test/emails" {
					t.Errorf("request = %s %s, want POST https://resend.example.test/emails", r.Method, r.URL)
				}
				if r.Header.Get("Authorization") != "Bearer migration-key" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("request is missing expected authentication or JSON content type")
				}
				if got := r.Header.Values("Idempotency-Key"); message.ID == "" {
					if len(got) != 0 {
						t.Errorf("empty message ID sent Idempotency-Key: %q", got)
					}
				} else if len(got) != 1 || got[0] != message.ID {
					t.Errorf("Idempotency-Key = %q, want [%q]", got, message.ID)
				}
				if got := r.Context().Value(contextKey{}); got != "migration-context" {
					t.Errorf("request context value = %v, want migration-context", got)
				}
				wantDeadline, _ := ctx.Deadline()
				if deadline, ok := r.Context().Deadline(); !ok || !deadline.Equal(wantDeadline) {
					t.Errorf("request deadline = %v (%v), want %v", deadline, ok, wantDeadline)
				}
				// Decode the wire format independently of the SDK's attachment marshaler.
				var payload struct {
					From        string            `json:"from"`
					To          []string          `json:"to"`
					Subject     string            `json:"subject"`
					Text        string            `json:"text"`
					HTML        string            `json:"html"`
					Headers     map[string]string `json:"headers"`
					Attachments []struct {
						Filename    string `json:"filename"`
						Content     []byte `json:"content"`
						ContentType string `json:"content_type"`
						ContentID   string `json:"content_id"`
						Path        string `json:"path"`
					} `json:"attachments"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if payload.From != message.From.String() || len(payload.To) != 1 || payload.To[0] != message.To.String() {
					t.Errorf("sender/recipient domains changed: from=%q to=%q", payload.From, payload.To)
				}
				if payload.Subject != message.Subject || payload.Text != message.Text || payload.HTML != message.HTML {
					t.Errorf("message body changed: subject=%q text=%q html=%q", payload.Subject, payload.Text, payload.HTML)
				}
				if len(payload.Headers) != 1 || payload.Headers["X-Migration"] != "resend-v4" {
					t.Errorf("email headers = %v, want only X-Migration: resend-v4", payload.Headers)
				}
				if len(payload.Attachments) != len(attachments) {
					t.Fatalf("attachment count = %d, want %d", len(payload.Attachments), len(attachments))
				}
				for i, want := range attachments {
					got := payload.Attachments[i]
					if got.Filename != want.Name || got.ContentType != want.ContentType || got.ContentID != want.ContentID || got.Path != "" || !bytes.Equal(got.Content, want.Content) {
						t.Errorf("attachment %d = %+v, want filename=%q content_type=%q content_id=%q raw bytes=%x and no remote path", i, got, want.Name, want.ContentType, want.ContentID, want.Content)
					}
				}
				if tt.cancelSend {
					cancel()
					if !errors.Is(r.Context().Err(), context.Canceled) {
						t.Fatalf("request context error = %v, want context.Canceled", r.Context().Err())
					}
					return nil, r.Context().Err()
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"` + responseID + `"}`)), Request: r}, nil
			})}, "migration-key")
			client.BaseURL = &url.URL{Scheme: "https", Host: "resend.example.test", Path: "/"}
			s := sender{Client: client, Queue: q, Buffer: new(bytes.Buffer)}
			id, err := s.SendMail(ctx, message)
			if tt.cancelSend {
				if !errors.Is(err, context.Canceled) || id != "" {
					t.Errorf("SendMail = (%q, %v), want empty ID and context.Canceled", id, err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if id != responseID {
					t.Errorf("message ID = %q, want provider ID %q", id, responseID)
				}
			}
			if requests != 1 || queueCalls != 1 {
				t.Errorf("requests = %d, attachment lookups = %d, want 1 each", requests, queueCalls)
			}
		})
	}
}
