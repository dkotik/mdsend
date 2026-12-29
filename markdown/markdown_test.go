package markdown

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestHTMLCompatibility(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, source, want string
	}{
		{"typographic entities", `"quoted" -- --- ...`, "<p style=\"\">&ldquo;quoted&rdquo; &ndash; &mdash; &hellip;</p>\n"},
		{"literal Unicode", "“quoted” …", "<p style=\"\">“quoted” …</p>\n"},
		{"escaped markup", `\<script\> &amp;`, "<p style=\"\">&lt;script&gt; &amp;</p>\n"},
		{"code punctuation", "`... --`", "<p style=\"\"><code style=\"font-family:monospace;\">... --</code></p>\n"},
		{"strong", "**bold**", "<p style=\"\"><strong>bold</strong></p>\n"},
		{"literal checkbox", "- [x] done", "<ul>\n<li style=\"\">[x] done</li>\n</ul>\n"},
		{"reference-like footnote", "text[^a]\n\n[^a]: note", "<p style=\"\">text<a href=\"note\">^a</a></p>\n"},
		{"literal definition list", "Term\n: definition", "<p style=\"\">Term\n: definition</p>\n"},
		{"backslash line break", "first\\\nsecond", "<p style=\"\">first<br>\nsecond</p>\n"},
		{"backslash line break with CRLF", "first\\\r\nsecond", "<p style=\"\">first<br>\nsecond</p>\n"},
		{"escaped backslash before newline", "first\\\\\nsecond", "<p style=\"\">first\\\nsecond</p>\n"},
		{"soft line break", "first\nsecond", "<p style=\"\">first\nsecond</p>\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source := []byte(tc.source)
			var b bytes.Buffer
			if err := NewRendererHTML().Render(&b, source, NewParser(Theme{}).Parse(source)); err != nil {
				t.Fatal(err)
			}
			if got := b.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGetFirstHeadingText(t *testing.T) {
	document, err := os.ReadFile(
		filepath.Join("testdata", "links.md"),
	)
	if err != nil {
		t.Fatal(err)
	}
	firstHeadingText := GetFirstHeadingText(document)
	if firstHeadingText != "Subtitle" {
		t.Fatal("unexpected first heading text:", firstHeadingText)
	}
}
