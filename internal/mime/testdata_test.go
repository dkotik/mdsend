package mime

import (
	"net/http"
	"testing"

	"github.com/dkotik/mdsend/internal"
)

func TestEmbeddedContentType(t *testing.T) {
	tests := []struct {
		name    string
		content []byte
	}{
		{name: "cat_1.jpg", content: internal.Cat1},
		{name: "cat_2.jpg", content: internal.Cat2},
		{name: "cat_3.jpg", content: internal.Cat3},
		{name: "cat_4.jpg", content: internal.Cat4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := http.DetectContentType(tt.content); got != ContentTypeImageJPEG {
				t.Errorf("content type = %q, want %q", got, ContentTypeImageJPEG)
			}
		})
	}
}
