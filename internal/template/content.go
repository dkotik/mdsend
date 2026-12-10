package template

import (
	"bytes"
	"io"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/renderer"
)

type executable interface {
	Execute(w io.Writer, data any) error
}

func renderTemplate(t executable, data any) (_ string, err error) {
	b := buffers.Get().(*bytes.Buffer)
	defer func() {
		b.Reset()
		buffers.Put(b)
	}()
	if err = t.Execute(b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

func renderMarkdown(
	r renderer.Renderer[io.Writer],
	source []byte,
	tree ast.Node,
) (_ string, err error) {
	b := buffers.Get().(*bytes.Buffer)
	defer func() {
		b.Reset()
		buffers.Put(b)
	}()
	if err = r.Render(b, source, tree); err != nil {
		return "", err
	}
	return b.String(), nil
}
