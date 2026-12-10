package mime

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"iter"
	"math/rand/v2"
	"net/mail"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dkotik/mdsend"
)

type attachmentRepositoryFunc func(context.Context, string) iter.Seq2[mdsend.Attachment, error]

func (f attachmentRepositoryFunc) ListAttachments(ctx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error] {
	return f(ctx, letterID)
}

func cacheTestMessage() mdsend.Message {
	return mdsend.Message{
		LetterID: "letter",
		From:     mail.Address{Address: "sender@example.com"},
		To:       mail.Address{Address: "recipient@example.com"},
		Subject:  "Cached attachments",
		Text:     "Message text",
	}
}

func TestWriterAttachmentCacheReuse(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name        string
		attachments []mdsend.Attachment
	}{
		{name: "empty list"},
		{
			name: "attachment metadata and content",
			attachments: []mdsend.Attachment{{
				Name: "original.txt", Hash: "hash", ContentType: ContentTypeTextPlain, Content: []byte("one"),
			}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			loads := 0
			repository := attachmentRepositoryFunc(func(ctx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error] {
				loads++
				if letterID != "letter" {
					t.Fatalf("letter ID = %q, want letter", letterID)
				}
				return newMockAttachmentRepository(tt.attachments...).ListAttachments(ctx, letterID)
			})
			writer := NewWriter(repository, nil)
			var first, second bytes.Buffer
			if err := writer.Write(t.Context(), &first, cacheTestMessage()); err != nil {
				t.Fatal(err)
			}
			for i := range tt.attachments {
				tt.attachments[i].Name = "changed.txt"
				copy(tt.attachments[i].Content, "two")
			}
			if err := writer.Write(t.Context(), &second, cacheTestMessage()); err != nil {
				t.Fatal(err)
			}
			if loads != 1 {
				t.Fatalf("repository loads = %d, want 1", loads)
			}
			if !bytes.Equal(first.Bytes(), second.Bytes()) {
				t.Fatal("cache hit changed MIME output")
			}
		})
	}
}

func testAttachmentCacheTime(t *testing.T, test func(*testing.T)) {
	t.Helper()
	realStart := time.Now()
	synctest.Test(t, func(t *testing.T) {
		// hot measures time since package initialization outside the bubble.
		// Advance the fake monotonic clock past that epoch so TTLs are positive.
		if elapsed := time.Since(realStart); elapsed < 0 {
			time.Sleep(-elapsed + time.Second)
		}
		test(t)
	})
}

func TestWriterAttachmentCacheTTL(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		empty bool
	}{
		{name: "populated list refreshes metadata and content"},
		{name: "empty list refreshes", empty: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			testAttachmentCacheTime(t, func(t *testing.T) {
				loads := 0
				versions := []string{"one", "two", "tri"}
				repository := attachmentRepositoryFunc(func(ctx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error] {
					loads++
					var attachments []mdsend.Attachment
					if !tt.empty {
						version := versions[loads-1]
						attachments = []mdsend.Attachment{{
							Name: version + ".txt", Hash: "same-hash", ContentType: ContentTypeTextPlain, Content: []byte(version),
						}}
					}
					return newMockAttachmentRepository(attachments...).ListAttachments(ctx, letterID)
				})
				writer := NewWriter(repository, nil)
				for _, step := range []struct {
					name      string
					elapsed   time.Duration
					wantLoads int
				}{
					{name: "initial load", wantLoads: 1},
					{name: "hit before expiry", elapsed: 8 * time.Minute, wantLoads: 1},
					{name: "reload after TTL and jitter", elapsed: 4 * time.Minute, wantLoads: 2},
					{name: "hit refreshed entry", elapsed: 8 * time.Minute, wantLoads: 2},
					{name: "refreshed entry expires", elapsed: 4 * time.Minute, wantLoads: 3},
				} {
					time.Sleep(step.elapsed)
					var out bytes.Buffer
					if err := writer.Write(t.Context(), &out, cacheTestMessage()); err != nil {
						t.Fatalf("%s: %v", step.name, err)
					}
					if loads != step.wantLoads {
						t.Fatalf("%s: repository loads = %d, want %d", step.name, loads, step.wantLoads)
					}
					if !tt.empty {
						version := versions[step.wantLoads-1]
						for _, want := range []string{`filename="` + version + `.txt"`, base64.StdEncoding.EncodeToString([]byte(version))} {
							if !bytes.Contains(out.Bytes(), []byte(want)) {
								t.Fatalf("%s: output missing %q", step.name, want)
							}
						}
					}
				}
			})
		})
	}
}

type cacheInterruptionWriter struct {
	bytes.Buffer
	interrupt func()
}

func (w *cacheInterruptionWriter) Write(p []byte) (int, error) {
	if w.interrupt != nil {
		interrupt := w.interrupt
		w.interrupt = nil
		interrupt()
	}
	return w.Buffer.Write(p)
}

func TestWriterAttachmentCacheSnapshot(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		html   string
		normal bool
		inline bool
	}{
		{name: "plain with attachment", normal: true},
		{name: "HTML with attachment", html: "<b>Message</b>", normal: true},
		{name: "HTML with inline", html: `<img src="cid:image@example.com">`, inline: true},
		{name: "HTML with normal and inline", html: `<img src="cid:image@example.com">`, normal: true, inline: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, interruption := range []string{"capacity eviction", "TTL expiry"} {
				t.Run(interruption, func(t *testing.T) {
					t.Parallel()
					for _, state := range []string{"miss", "hit"} {
						t.Run(state, func(t *testing.T) {
							t.Parallel()
							testAttachmentCacheTime(t, func(t *testing.T) {
								var attachments []mdsend.Attachment
								if tt.normal {
									attachments = append(attachments, mdsend.Attachment{
										Name: "normal.txt", Hash: "normal", ContentType: ContentTypeTextPlain, Content: []byte("normal"),
									})
								}
								if tt.inline {
									attachments = append(attachments, mdsend.Attachment{
										Name: "inline.txt", Hash: "inline", ContentID: "image@example.com", ContentType: ContentTypeTextPlain, Content: []byte("inline"),
									})
								}
								loads := 0
								repository := attachmentRepositoryFunc(func(ctx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error] {
									loads++
									return newMockAttachmentRepository(attachments...).ListAttachments(ctx, letterID)
								})
								newWriter := func() Writer { return NewWriter(repository, rand.New(rand.NewPCG(0, 0))) }
								message := cacheTestMessage()
								message.HTML = tt.html
								var want bytes.Buffer
								if err := newWriter().Write(t.Context(), &want, message); err != nil {
									t.Fatal(err)
								}
								writer := newWriter()
								if state == "hit" {
									if err := writer.Write(t.Context(), io.Discard, message); err != nil {
										t.Fatal(err)
									}
								}
								out := &cacheInterruptionWriter{interrupt: func() {
									if interruption == "TTL expiry" {
										time.Sleep(12 * time.Minute)
									} else {
										capacity, _ := writer.cachedAttachments.Capacity()
										for i := range capacity {
											writer.cachedAttachments.Set(fmt.Sprintf("other-%d", i), nil)
										}
									}
									if _, found := writer.cachedAttachments.MustGet(message.LetterID); found {
										t.Fatal("letter still cached after interruption")
									}
								}}
								if err := writer.Write(t.Context(), out, message); err != nil {
									t.Fatal(err)
								}
								if !bytes.Equal(out.Bytes(), want.Bytes()) {
									t.Fatal("cache interruption changed in-flight MIME output")
								}
								loadsBefore := loads
								var reloaded bytes.Buffer
								if err := writer.Write(t.Context(), &reloaded, message); err != nil {
									t.Fatal(err)
								}
								if loads != loadsBefore+1 || !bytes.Equal(reloaded.Bytes(), want.Bytes()) {
									t.Fatal("next write did not reload a complete attachment snapshot")
								}
							})
						})
					}
				})
			}
		})
	}
}

func TestWriterAttachmentCacheCopies(t *testing.T) {
	t.Parallel()
	for _, direction := range []string{"copy on write", "copy on read"} {
		t.Run(direction, func(t *testing.T) {
			t.Parallel()
			for _, tt := range []struct {
				name   string
				mutate func([]cachedAttachment)
			}{
				{name: "metadata", mutate: func(a []cachedAttachment) {
					a[0].Name, a[0].Hash, a[0].ContentID, a[0].ContentType = "changed", "changed", "changed", "changed"
				}},
				{name: "first content bytes", mutate: func(a []cachedAttachment) { a[0].Content[0] = 'X' }},
				{name: "second content bytes", mutate: func(a []cachedAttachment) { a[1].Content[0] = 'X' }},
				{name: "slice elements", mutate: func(a []cachedAttachment) { a[0], a[1] = a[1], a[0] }},
			} {
				t.Run(tt.name, func(t *testing.T) {
					t.Parallel()
					fixture := func() []cachedAttachment {
						return []cachedAttachment{
							{Name: "normal.txt", Hash: "normal", ContentType: ContentTypeTextPlain, Content: []byte("bm9ybWFs")},
							{Name: "inline.txt", Hash: "inline", ContentID: "image@example.com", ContentType: ContentTypeTextPlain, Content: []byte("aW5saW5l")},
						}
					}
					writer := NewWriter(nil, nil)
					input := fixture()
					writer.cachedAttachments.Set("letter", input)
					if direction == "copy on write" {
						tt.mutate(input)
					} else {
						output, found := writer.cachedAttachments.MustGet("letter")
						if !found {
							t.Fatal("cached attachments not found")
						}
						tt.mutate(output)
					}
					got, found := writer.cachedAttachments.MustGet("letter")
					if !found || !reflect.DeepEqual(got, fixture()) {
						t.Fatalf("cache shares mutable attachment data: %+v", got)
					}
				})
			}
		})
	}
}

func TestWriterAttachmentCacheConcurrent(t *testing.T) {
	t.Parallel()
	writer := NewWriter(newMockAttachmentRepository(mdsend.Attachment{
		Name: "normal.txt", Hash: "hash", ContentType: ContentTypeTextPlain, Content: []byte("normal"),
	}), nil)
	var want bytes.Buffer
	message := cacheTestMessage()
	if err := writer.Write(t.Context(), &want, message); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for i := range 16 {
		workers.Go(func() {
			m := message
			if i%2 == 0 {
				m.LetterID = fmt.Sprintf("letter-%d", i)
			}
			for range 16 {
				var out bytes.Buffer
				if err := writer.Write(t.Context(), &out, m); err != nil {
					t.Error(err)
					return
				}
				if !bytes.Equal(out.Bytes(), want.Bytes()) {
					t.Error("concurrent write changed MIME output")
					return
				}
			}
		})
	}
	workers.Wait()
}
