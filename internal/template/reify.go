package template

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/samber/hot"
)

// func (t *tmpl) Lookup(templateName string) bool {
// 	return t.HTML.Lookup(templateName) != nil
// }

func (t *tmpl) Execute(templateName string, data any) (v template.HTML, err error) {
	templateName = strings.TrimSpace(templateName)
	if templateName == "" {
		return "", errors.New("execute function requires a template name")
	}
	tmpl := t.HTML.Lookup(templateName)
	if tmpl == nil {
		return "", fmt.Errorf("no template %q found", templateName)
	}
	b := buffers.Get().(*bytes.Buffer)
	defer func(b *bytes.Buffer) {
		b.Reset()
		buffers.Put(b)
	}(b)
	if err = tmpl.Execute(b, data); err != nil {
		return "", fmt.Errorf("unable to execute template %q: %w", templateName, err)
	}
	return template.HTML(b.String()), nil
}

func (t *tmpl) Reify(templateName string) (v string, err error) {
	templateName = strings.TrimSpace(templateName)
	if templateName == "" {
		return "", errors.New("reify function requires a template name")
	}
	if t.ReifiedCache == nil {
		t.Reset()
	}
	v, ok := t.ReifiedCache.MustGet(templateName)
	if ok {
		return v, nil
	}
	raw, err := t.Execute(templateName, t.context)
	if err != nil {
		return "", fmt.Errorf("unable to execute template %q: %w", templateName, err)
	}
	v = string(raw)
	t.ReifiedCache.Set(templateName, v)
	return v, nil
}

func (t *tmpl) Reset() {
	if t.ReifiedCache != nil {
		t.ReifiedCache.Purge()
		return
	}
	// Keep every named template for the render; eviction must not change reified values.
	t.ReifiedCache = hot.NewHotCache[string, string](hot.LRU, max(1, len(t.HTML.Templates()))).
		WithTTL(24*time.Hour).
		WithJitter(1, time.Hour).
		Build()
}
