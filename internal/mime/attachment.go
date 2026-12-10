package mime

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"iter"
	"slices"

	"github.com/dkotik/mdsend"
	"github.com/dkotik/mdsend/header"
	"github.com/dkotik/mdsend/queue"
)

var _ AttachmentRepository = (queue.Queue)(nil)

type AttachmentRepository interface {
	ListAttachments(ctx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error]
}

type mockAttachmentRepository struct {
	attachments []mdsend.Attachment
}

func newMockAttachmentRepository(attachments ...mdsend.Attachment) AttachmentRepository {
	return mockAttachmentRepository{attachments: attachments}
}

func (m mockAttachmentRepository) ListAttachments(ctx context.Context, letterID string) iter.Seq2[mdsend.Attachment, error] {
	return func(yield func(mdsend.Attachment, error) bool) {
		for _, a := range m.attachments {
			if !yield(a, nil) {
				return
			}
		}
	}
}

type cachedAttachment struct {
	Name        string
	Hash        string
	ContentID   string
	ContentType string
	Content     []byte
}

func cloneCachedAttachments(attachments []cachedAttachment) []cachedAttachment {
	cloned := slices.Clone(attachments)
	for i := range cloned {
		cloned[i].Content = bytes.Clone(cloned[i].Content)
	}
	return cloned
}

func (a cachedAttachment) WriteHeader(w io.Writer) (err error) {
	if _, err = WriteHeader(w, header.ContentType, a.ContentType); err != nil {
		return err
	}
	if _, err = WriteHeader(w, header.ContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, escapeQuotes(a.Name))); err != nil {
		return err
	}
	if _, err = WriteHeader(w, header.ContentTransferEncoding, `base64`); err != nil {
		return err
	}
	// _, err = io.WriteString(w, CRNL)
	return nil
}

func (a cachedAttachment) WriteInlineHeader(w io.Writer) (err error) {
	if _, err = WriteHeader(w, header.ContentType, a.ContentType); err != nil {
		return err
	}
	if _, err = WriteHeader(w, header.ContentDisposition, fmt.Sprintf(`inline; filename="%s"`, escapeQuotes(a.Name))); err != nil {
		return err
	}
	if _, err = WriteHeader(w, header.ContentTransferEncoding, `base64`); err != nil {
		return err
	}
	if _, err = WriteHeader(w, header.ContentID, "<"+a.ContentID+">"); err != nil {
		return err
	}
	// _, err = io.WriteString(w, CRNL)
	return nil
}
