package mailgun

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"iter"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"

	"github.com/dkotik/mdsend"
	"github.com/dkotik/mdsend/header"
	"github.com/dkotik/mdsend/queue"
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

func TestSDKMigrationMailgun(t *testing.T) {
	t.Setenv("DEBUG", "")
	for _, tt := range []struct {
		name        string
		domain      string
		testMode    bool
		attachments bool
	}{
		{name: "plain message uses configured domain", domain: " mail.example.test "},
		{name: "normal and inline attachments", domain: "attachments.example.test", attachments: true},

		{name: "test mode preserves domain and attachments", domain: " sandbox.example.test ", testMode: true, attachments: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			message := mdsend.Message{
				LetterID: "migration-letter",
				From:     mail.Address{Name: "Sender", Address: "sender@different.example.test"},
				To:       mail.Address{Name: "Recipient", Address: "recipient@example.test"},
				Subject:  "SDK migration",
				Text:     "Plain text body",
				Headers:  []header.Header{{Name: "X-Migration", Value: "mailgun-v5"}},
			}
			var attachments []mdsend.Attachment
			if tt.attachments {
				message.HTML = `<p>HTML body</p><img src="cid:logo@example.test">`
				attachments = []mdsend.Attachment{
					{Name: "report.bin", ContentType: "application/octet-stream", Content: []byte("report bytes")},
					{Name: "logo.png", ContentType: "image/png", ContentID: "logo@example.test", Content: []byte{0, 1, 2, 253, 254, 255}},
				}
			}

			queueCalls := 0
			q := migrationQueue{listAttachments: func(ctx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error] {
				queueCalls++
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
			s, err := New(Configuration{Queue: q, APIKey: "migration-key", Domain: tt.domain, TestMode: tt.testMode})
			if err != nil {
				t.Fatal(err)
			}
			const responseID = "<provider-message@mailgun.example.test>"
			requests := 0
			s.(interface{ SetHTTPClient(*http.Client) }).SetHTTPClient(&http.Client{
				Transport: migrationRoundTripper(func(r *http.Request) (*http.Response, error) {
					requests++
					defer r.Body.Close()
					wantPath := "/v3/" + strings.TrimSpace(tt.domain) + "/messages.mime"
					if r.Method != http.MethodPost || r.URL.Path != wantPath {
						t.Errorf("request = %s %s, want POST %s", r.Method, r.URL.Path, wantPath)
					}
					if user, password, ok := r.BasicAuth(); !ok || user != "api" || password != "migration-key" {
						t.Error("request is missing expected API authentication")
					}
					reader, err := r.MultipartReader()
					if err != nil {
						t.Fatal(err)
					}
					fields := make(map[string][]string)
					for {
						part, err := reader.NextPart()
						if err == io.EOF {
							break
						}
						if err != nil {
							t.Fatal(err)
						}
						body, err := io.ReadAll(part)
						if err != nil {
							t.Fatal(err)
						}
						fields[part.FormName()] = append(fields[part.FormName()], string(body))
					}
					if got := fields["to"]; len(got) != 1 || got[0] != message.To.String() {
						t.Errorf("recipients = %q, want [%q]", got, message.To.String())
					}
					if got := fields["o:testmode"]; tt.testMode {
						if len(got) != 1 || got[0] != "yes" {
							t.Errorf("test mode = %q, want [yes]", got)
						}
					} else if len(got) != 0 {
						t.Errorf("test mode unexpectedly present: %q", got)
					}
					if len(fields["message"]) != 1 {
						t.Fatalf("MIME message count = %d, want 1", len(fields["message"]))
					}
					parsed, err := mail.ReadMessage(strings.NewReader(fields["message"][0]))
					if err != nil {
						t.Fatal(err)
					}
					for name, want := range map[string]string{
						"From": message.From.String(), "To": message.To.String(),
						"Subject": message.Subject, "X-Migration": "mailgun-v5",
					} {
						if got := parsed.Header.Get(name); got != want {
							t.Errorf("MIME %s = %q, want %q", name, got, want)
						}
					}
					parts := migrationMIMELeaves(t, textproto.MIMEHeader(parsed.Header), parsed.Body)
					wantParts := 1
					if tt.attachments {
						wantParts = 4
					}
					if len(parts) != wantParts {
						t.Fatalf("MIME leaf count = %d, want %d", len(parts), wantParts)
					}
					for _, part := range parts {
						if part.header.Get("Content-Disposition") == "" {
							contentType, _, err := mime.ParseMediaType(part.header.Get("Content-Type"))
							if err != nil {
								t.Fatal(err)
							}
							want := message.Text
							if contentType == "text/html" {
								want = message.HTML
							} else if contentType != "text/plain" {
								t.Errorf("unexpected body content type %q", contentType)
							}
							if string(part.body) != want {
								t.Errorf("%s body = %q, want %q", contentType, part.body, want)
							}
						}
					}
					for _, a := range attachments {
						matches := 0
						for _, part := range parts {
							disposition, params, _ := mime.ParseMediaType(part.header.Get("Content-Disposition"))
							if params["filename"] != a.Name {
								continue
							}
							matches++
							wantDisposition, wantID := "attachment", ""
							if a.ContentID != "" {
								wantDisposition, wantID = "inline", "<"+a.ContentID+">"
							}
							if disposition != wantDisposition || part.header.Get("Content-ID") != wantID || part.header.Get("Content-Type") != a.ContentType || !bytes.Equal(part.body, a.Content) {
								t.Errorf("attachment %q mismatch: disposition=%q, Content-ID=%q, Content-Type=%q, bytes=%x", a.Name, disposition, part.header.Get("Content-ID"), part.header.Get("Content-Type"), part.body)
							}
						}
						if matches != 1 {
							t.Errorf("attachment %q count = %d, want 1", a.Name, matches)
						}
					}
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"` + responseID + `","message":"Queued. Thank you."}`)), Request: r}, nil
				}),
			})
			id, err := s.SendMail(t.Context(), message)
			if err != nil {
				t.Fatal(err)
			}
			if id != responseID {
				t.Errorf("message ID = %q, want provider ID %q", id, responseID)
			}
			if requests != 1 || queueCalls != 1 {
				t.Errorf("requests = %d, attachment lookups = %d, want 1 each", requests, queueCalls)
			}
		})
	}
}

type migrationMIMEPart struct {
	header textproto.MIMEHeader
	body   []byte
}

func migrationMIMELeaves(t *testing.T, h textproto.MIMEHeader, body io.Reader) []migrationMIMEPart {
	t.Helper()
	contentType, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(contentType, "multipart/") {
		var leaves []migrationMIMEPart
		reader := multipart.NewReader(body, params["boundary"])
		for {
			part, err := reader.NextRawPart()
			if err == io.EOF {
				return leaves
			}
			if err != nil {
				t.Fatal(err)
			}
			leaves = append(leaves, migrationMIMELeaves(t, part.Header, part)...)
		}
	}
	switch h.Get("Content-Transfer-Encoding") {
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	}
	decoded, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	return []migrationMIMEPart{{header: h, body: decoded}}
}
