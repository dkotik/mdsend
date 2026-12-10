package mime

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"io"
	stdmime "mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"

	"github.com/dkotik/mdsend"
	"github.com/dkotik/mdsend/internal"
)

func TestAttachmentEncodingRoundTrip(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		content   []byte
		remainder int
	}{
		{name: "complete base64 block", content: internal.Cat1, remainder: 0},
		{name: "one trailing byte", content: internal.Cat4, remainder: 1},
		// JPEG permits bytes after its end marker; add one to exercise a two-byte final block.
		{name: "two trailing bytes", content: append(bytes.Clone(internal.Cat4), 0xa5), remainder: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			content := tt.content
			if got := len(content) % 3; got != tt.remainder {
				t.Fatalf("fixture length remainder = %d, want %d", got, tt.remainder)
			}
			original, err := jpeg.Decode(bytes.NewReader(content))
			if err != nil {
				t.Fatal("invalid source image:", err)
			}
			for _, layout := range []struct {
				name   string
				html   string
				normal bool
				inline bool
			}{
				{name: "plain text with attachment", normal: true},
				{name: "HTML with attachment", html: "<p>Image attached</p>", normal: true},
				{name: "HTML with inline image", html: `<img src="cid:cat@example.test">`, inline: true},
				{name: "HTML with regular and inline images", html: `<img src="cid:cat@example.test">`, normal: true, inline: true},
			} {
				t.Run(layout.name, func(t *testing.T) {
					t.Parallel()
					var attachments []mdsend.Attachment
					if layout.normal {
						attachments = append(attachments, mdsend.Attachment{
							Name: "image.jpg", Hash: "regular", ContentType: ContentTypeImageJPEG, Content: content,
						})
					}
					if layout.inline {
						attachments = append(attachments, mdsend.Attachment{
							Name: "inline.jpg", Hash: "inline", ContentID: "cat@example.test", ContentType: ContentTypeImageJPEG, Content: content,
						})
					}
					writer := NewWriter(newMockAttachmentRepository(attachments...), nil)
					for _, name := range []string{"initial encoding", "cached encoding"} {
						t.Run(name, func(t *testing.T) {
							var encoded bytes.Buffer
							if err := writer.Write(t.Context(), &encoded, mdsend.Message{
								LetterID: "image-round-trip",
								From:     mail.Address{Address: "sender@example.test"},
								To:       mail.Address{Address: "recipient@example.test"},
								Subject:  "Image round trip",
								Text:     "Image attached",
								HTML:     layout.html,
							}); err != nil {
								t.Fatal("encode MIME message:", err)
							}
							message, err := mail.ReadMessage(&encoded)
							if err != nil {
								t.Fatal("parse MIME message:", err)
							}
							decoded := decodeImageAttachments(t, textproto.MIMEHeader(message.Header), message.Body)
							if len(decoded) != len(attachments) {
								t.Fatalf("decoded %d images, want %d", len(decoded), len(attachments))
							}
							for _, want := range attachments {
								got, ok := decoded[want.Name]
								if !ok {
									t.Fatalf("missing image %q", want.Name)
								}
								if got.ContentID != want.ContentID {
									t.Errorf("%s content ID = %q, want %q", want.Name, got.ContentID, want.ContentID)
								}
								if !bytes.Equal(got.Content, content) {
									t.Fatalf("%s image corrupted: decoded %d bytes, want %d byte-for-byte identical bytes", want.Name, len(got.Content), len(content))
								}
								image, err := jpeg.Decode(bytes.NewReader(got.Content))
								if err != nil {
									t.Fatal("decode round-tripped JPEG:", err)
								}
								if image.Bounds() != original.Bounds() {
									t.Errorf("image bounds = %v, want %v", image.Bounds(), original.Bounds())
								}
							}
						})
					}
				})
			}
		})
	}
}

func decodeImageAttachments(t *testing.T, header textproto.MIMEHeader, body io.Reader) map[string]mdsend.Attachment {
	t.Helper()
	images := make(map[string]mdsend.Attachment)
	var visit func(textproto.MIMEHeader, io.Reader)
	visit = func(header textproto.MIMEHeader, body io.Reader) {
		t.Helper()
		contentType, params, err := stdmime.ParseMediaType(header.Get("Content-Type"))
		if err != nil {
			t.Fatal("parse MIME content type:", err)
		}
		if strings.HasPrefix(contentType, "multipart/") {
			reader := multipart.NewReader(body, params["boundary"])
			for {
				part, err := reader.NextRawPart()
				if err == io.EOF {
					return
				}
				if err != nil {
					t.Fatal("read MIME part:", err)
				}
				visit(part.Header, part)
				if err := part.Close(); err != nil {
					t.Fatal("close MIME part:", err)
				}
			}
		}
		if contentType != ContentTypeImageJPEG {
			return
		}
		if got := header.Get("Content-Transfer-Encoding"); got != "base64" {
			t.Fatalf("image transfer encoding = %q, want base64", got)
		}
		disposition, params, err := stdmime.ParseMediaType(header.Get("Content-Disposition"))
		if err != nil {
			t.Fatal("parse image disposition:", err)
		}
		contentID := strings.TrimSuffix(strings.TrimPrefix(header.Get("Content-ID"), "<"), ">")
		wantDisposition := "attachment"
		if contentID != "" {
			wantDisposition = "inline"
		}
		if disposition != wantDisposition {
			t.Errorf("image disposition = %q, want %q", disposition, wantDisposition)
		}
		content, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding.Strict(), body))
		if err != nil {
			t.Fatal("decode base64 image:", err)
		}
		name := params["filename"]
		if _, exists := images[name]; exists {
			t.Fatalf("duplicate image attachment %q", name)
		}
		images[name] = mdsend.Attachment{Name: name, ContentID: contentID, ContentType: contentType, Content: content}
	}
	visit(header, body)
	return images
}
