package recipientlist_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dkotik/mdsend/internal/tui/recipientlist"
	"github.com/dkotik/mdsend/internal/tui/scroll"
)

func TestModelView(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		state recipientlist.DeliveryState
		mark  string
	}{
		{name: "pending", state: recipientlist.DeliveryStatePending, mark: "?"},
		{name: "sent", state: recipientlist.DeliveryStateSent, mark: ">"},
		{name: "failed", state: recipientlist.DeliveryStateFailed, mark: "!"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var model tea.Model = recipientlist.Model{Recipients: []recipientlist.Recipient{
				{Name: "A", Address: "a@b", State: tt.state},
			}}
			model, _ = model.Update(tea.WindowSizeMsg{Width: 12, Height: 2})
			want := "│1/2 " + tt.mark + " A    \n│2/2 a@b    "
			if got := model.View().Content; got != want {
				t.Fatalf("View().Content = %q, want %q", got, want)
			}
		})
	}
}

func TestModelViewportSizes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		height int
	}{
		{name: "content overflows viewport", height: 1},
		{name: "content exactly fits viewport", height: 2},
		{name: "content shorter than viewport", height: 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var model tea.Model = recipientlist.Model{
				Recipients: []recipientlist.Recipient{{Name: "A", Address: "a@b"}},
				Momentum:   scroll.NewMomentum(1, 0),
			}
			model, _ = model.Update(tea.WindowSizeMsg{Width: 12, Height: tt.height})
			// Scrolling up at the top shows controls without changing the position.
			model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
			lines := strings.Split(model.View().Content, "\n")
			if len(lines) != tt.height {
				t.Fatalf("rendered %d lines, want %d", len(lines), tt.height)
			}
			for i, line := range lines {
				want := scroll.DisplayTrack
				if i == 0 {
					want = scroll.DisplayBar
				}
				if !strings.HasSuffix(line, want) {
					t.Errorf("line %d = %q, want scrollbar suffix %q", i, line, want)
				}
			}
		})
	}
}

func TestModelKeys(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		msg      tea.Msg
		scrolled bool
		first    string
		quit     bool
		controls bool
	}{
		{name: "down arrow", msg: tea.KeyPressMsg{Code: tea.KeyDown}, first: "│1/2 a@b", controls: true},
		{name: "vim down", msg: tea.KeyPressMsg{Code: 'j', Text: "j"}, first: "│1/2 a@b", controls: true},
		{name: "up arrow", msg: tea.KeyPressMsg{Code: tea.KeyUp}, scrolled: true, first: "│1/2 ? A", controls: true},
		{name: "vim up", msg: tea.KeyPressMsg{Code: 'k', Text: "k"}, scrolled: true, first: "│1/2 ? A", controls: true},
		{name: "quit", msg: tea.KeyPressMsg{Code: 'q', Text: "q"}, quit: true},
		{name: "escape", msg: tea.KeyPressMsg{Code: tea.KeyEscape}, quit: true},
		{name: "control c", msg: tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, quit: true},
		{name: "down release ignored", msg: tea.KeyReleaseMsg{Code: tea.KeyDown}, first: "│1/2 ? A"},
		{name: "quit release ignored", msg: tea.KeyReleaseMsg{Code: 'q'}, first: "│1/2 ? A"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			controls := make(chan *struct{}, 1)
			var model tea.Model = recipientlist.Model{
				Recipients: []recipientlist.Recipient{
					{Name: "A", Address: "a@b"},
					{Name: "B", Address: "b@c"},
				},
				Momentum: scroll.NewMomentum(1, 0), ControlsTimer: controls,
			}
			model, _ = model.Update(tea.WindowSizeMsg{Width: 12, Height: 2})
			if tt.scrolled {
				model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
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
			if got := model.View().Content; !strings.HasPrefix(got, tt.first) {
				t.Fatalf("View().Content = %q, want prefix %q", got, tt.first)
			}
			if !tt.controls {
				if cmd != nil {
					t.Fatal("key release returned an unexpected command")
				}
				return
			}
			if cmd == nil {
				t.Fatal("scroll key returned no controls activation command")
			}
			cmd()
			select {
			case <-controls:
			default:
				t.Fatal("scroll key did not activate controls")
			}
			if got := model.View().Content; !strings.Contains(got, scroll.DisplayBar) {
				t.Fatalf("View().Content = %q, want visible scroll bar", got)
			}
		})
	}
}
