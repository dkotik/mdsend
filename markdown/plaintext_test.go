package markdown

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebdah/goldie/v2"
)

func TestPlaintextCompatibility(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, source, want string
	}{
		{"heading", "# Heading with spaces", "\nHeading with spaces\n===================\n\n"},
		{"strong", "plain **bold** and *italic*", "plain **bold** and *italic*\n\n"},
		{"code span", "a `code` span", "a `code` span\n\n"},
		{"fenced code", "```go\nexample\n```", "\nexample\n\n"},
		{"tight list", "- one\n- two", "\n- one\n- two\n\n"},
		{"literal checkbox", "- [x] done", "\n- [x] done\n\n"},
		{"reference-like footnote", "text[^a]\n\n[^a]: note", "text🔗 ^a<note>\n\n"},
		{"omitted typographic substitutions", `Let’s say "hello"...`, "Let’s say hello\n\n"},
		{"literal definition list", "Term\n: definition", "Term: definition\n\n"},
		{"raw escaped text", `escaped \* and &amp;`, "escaped \\* and &amp;\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source := []byte(tc.source)
			var b bytes.Buffer
			if err := NewPlaintextRenderer().Render(&b, source, NewParser(Theme{}).Parse(source)); err != nil {
				t.Fatal(err)
			}
			if got := b.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPlaintextRendererWriteError(t *testing.T) {
	t.Parallel()
	source := []byte("text")
	document := NewParser(Theme{}).Parse(source)
	for _, tc := range []struct {
		name   string
		render func(io.Writer) error
	}{
		{"bytes", func(w io.Writer) error { return NewPlaintextRenderer().Render(w, source, document) }},
		{"string", func(w io.Writer) error { return NewPlaintextRenderer().RenderStringSource(w, string(source), document) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.render(failingPlaintextWriter{}); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("got %v, want %v", err, io.ErrClosedPipe)
			}
		})
	}
}

type failingPlaintextWriter struct{}

func (failingPlaintextWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestPlaintextRenderer(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("testdata", "links.md"))
	if err != nil {
		t.Fatal(err)
	}
	document := NewParser(DefaultLightTheme).Parse(source)

	b := &bytes.Buffer{}
	if err := NewPlaintextRenderer().Render(b, source, document); err != nil {
		t.Fatal(err)
	}
	goldie.New(t).Assert(t, "plaintext", b.Bytes())
}
