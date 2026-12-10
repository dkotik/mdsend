package template

import (
	"bytes"
	htmltemplate "html/template"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dkotik/mdsend"
	"github.com/dkotik/mdsend/address"
)

func TestReifyCache(t *testing.T) {
	tests := []struct {
		name  string
		wait  time.Duration
		reset bool
		want  string
	}{
		{name: "cached within render", wait: time.Second, want: "1"},
		{name: "reset between recipients", reset: true, want: "2"},
		{name: "expired value is refreshed", wait: 25 * time.Hour, want: "2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			realStart := time.Now()
			synctest.Test(t, func(t *testing.T) {
				// hot's monotonic epoch is initialized outside the synctest bubble.
				if elapsed := time.Since(realStart); elapsed < 0 {
					time.Sleep(-elapsed + time.Second)
				}
				calls := 0
				tmpl := &tmpl{HTML: htmltemplate.Must(htmltemplate.New("").Funcs(htmltemplate.FuncMap{
					"next": func() string {
						calls++
						return strconv.Itoa(calls)
					},
				}).Parse(`{{ define "token" }}{{ next }}{{ end }}`))}
				if got, err := tmpl.Reify("token"); err != nil || got != "1" {
					t.Fatalf("first Reify = %q, %v; want 1, nil", got, err)
				}
				time.Sleep(tt.wait)
				if tt.reset {
					tmpl.Reset()
				}
				if got, err := tmpl.Reify("token"); err != nil || got != tt.want {
					t.Fatalf("second Reify = %q, %v; want %q, nil", got, err, tt.want)
				}
			})
		})
	}
}

func TestReifyTemplate(t *testing.T) {
	template, err := New(mdsend.Letter{
		Frontmatter: map[string]any{
			address.FieldFrom:       "Test <test@test.com>",
			mdsend.FieldNameSubject: "test",
		},
		Content: `
			{{- define "token" }}{{ RFC3339 }}{{ end -}}
			{{ reify "token" }}||{{ reify "token" -}}
		`,
	}, Options{})
	if err != nil {
		t.Fatal("cannot create template:", err)
	}

	synctest.Test(t, func(t *testing.T) {
		template := template.(*tmpl)
		template.Reset()
		b := &bytes.Buffer{}
		if template.Text.Lookup("") == nil {
			t.Fatal("content template is nil")
		}
		if err = template.Text.Execute(b, nil); err != nil {
			t.Fatal("unable to execute template", err)
		}
		early := b.String()
		first, second, ok := strings.Cut(early, "||")
		if !ok {
			t.Fatal("template did not render a pair of time tokens:", early)
		}
		if first != second {
			t.Fatal("first token does not match the second:", first, "vs", second)
		}
		<-time.After(time.Second)
		b.Reset()
		if err = template.Text.Execute(b, nil); err != nil {
			t.Fatal("unable to execute template")
		}
		later := b.String()
		if early != later {
			t.Fatal("reification failed")
		}
		first, second, ok = strings.Cut(later, "||")
		if !ok {
			t.Fatal("template did not render a pair of time tokens:", later)
		}
		if first != second {
			t.Fatal("first token does not match the second:", first, "vs", second)
		}
	})
}
