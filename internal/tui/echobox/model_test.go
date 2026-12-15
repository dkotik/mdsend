package echobox_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/dkotik/mdsend/internal/tui/echobox"
	"github.com/dkotik/mdsend/internal/tui/scroll"
)

func TestModelView(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		style lipgloss.Style
	}{
		{name: "plain"},
		{name: "styled", style: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#43884a"))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var model tea.Model = echobox.Model{}
			model, _ = model.Update(tea.WindowSizeMsg{Width: 6, Height: 2})
			model, cmd := model.Update(echobox.EchoMsg{Message: "one\ntwo", Style: tt.style})
			if cmd == nil {
				t.Fatal("EchoMsg should enqueue a message batch")
			}
			model, _ = model.Update(cmd())
			want := tt.style.Render("one~~") + scroll.DisplayBar + "\n" + tt.style.Render("two~~") + scroll.DisplayTrack
			if got := model.View().Content; got != want {
				t.Fatalf("View().Content = %q, want %q", got, want)
			}
			model, _ = model.Update(echobox.ClearMsg(""))
			if got := model.View().Content; got != "" {
				t.Fatalf("View().Content after clearing = %q, want empty", got)
			}
		})
	}
}

func TestModelViewportSizes(t *testing.T) {
	t.Parallel()
	first := "one~~" + scroll.DisplayBar
	second := "two~~" + scroll.DisplayTrack
	for _, tt := range []struct {
		name   string
		height int
		want   string
	}{
		{name: "zero height", height: 0},
		{name: "content overflows viewport", height: 1, want: first},
		{name: "content exactly fits viewport", height: 2, want: first + "\n" + second},
		{name: "content shorter than viewport", height: 3, want: first + "\n" + second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var model tea.Model = echobox.Model{}
			model, _ = model.Update(tea.WindowSizeMsg{Width: 6, Height: tt.height})
			model, _ = model.Update([]echobox.EchoMsg{{Message: "one\ntwo"}})
			if got := model.View().Content; got != tt.want {
				t.Fatalf("View().Content = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestModelKeys(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		msg    tea.Msg
		bottom bool
		first  string
		quit   bool
	}{
		{name: "down arrow", msg: tea.KeyPressMsg{Code: tea.KeyDown}, first: "two~~"},
		{name: "vim down", msg: tea.KeyPressMsg{Code: 'j', Text: "j"}, first: "two~~"},
		{name: "up arrow", msg: tea.KeyPressMsg{Code: tea.KeyUp}, bottom: true, first: "two~~"},
		{name: "vim up", msg: tea.KeyPressMsg{Code: 'k', Text: "k"}, bottom: true, first: "two~~"},
		{name: "quit", msg: tea.KeyPressMsg{Code: 'q', Text: "q"}, quit: true},
		{name: "escape", msg: tea.KeyPressMsg{Code: tea.KeyEscape}, quit: true},
		{name: "control c", msg: tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, quit: true},
		{name: "down release ignored", msg: tea.KeyReleaseMsg{Code: tea.KeyDown}, first: "one~~"},
		{name: "quit release ignored", msg: tea.KeyReleaseMsg{Code: 'q'}, first: "one~~"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var model tea.Model = echobox.Model{Momentum: scroll.NewMomentum(1, 0)}
			model, _ = model.Update(tea.WindowSizeMsg{Width: 6, Height: 2})
			model, _ = model.Update([]echobox.EchoMsg{{Message: "one\ntwo\nthree\nfour"}})
			if tt.bottom {
				model, _ = model.Update(scroll.ToBottom)
			}
			model, cmd := model.Update(tt.msg)
			if tt.quit {
				if cmd == nil {
					t.Fatal("quit key returned no command")
				}
				if msg := cmd(); msg != tea.Quit() {
					t.Fatalf("quit command returned %T, want tea.QuitMsg", msg)
				}
				return
			}
			if cmd != nil {
				t.Fatal("non-quit key returned an unexpected command")
			}
			if got := model.View().Content; !strings.HasPrefix(got, tt.first) {
				t.Fatalf("View().Content = %q, want prefix %q", got, tt.first)
			}
		})
	}
}
