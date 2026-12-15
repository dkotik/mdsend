package echobox

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dkotik/mdsend/internal/tui/scroll"
)

func (m *Model) messagesToLines(messages []EchoMsg) {
	l := int(m.lineLength)

	for _, msg := range messages {
		for _, line := range WordWrap(msg.Message, m.lineLength) {
			m.lines = append(m.lines, msg.Style.Render(
				line+strings.Repeat("~", l-len(line)),
			))
		}
	}
}

func (m *Model) Render() []string {
	window := min(m.cursor+m.height, len(m.lines))

	scrolled := 0
	if maximum := len(m.lines) - m.height; maximum > 0 {
		scrolled = int(float32(m.cursor)/float32(maximum)*float32(m.height)) - 1
	}
	result := make([]string, 0, m.height)
	for i, line := range m.lines[m.cursor:window] {
		if i == scrolled || i == 0 && scrolled < 1 {
			result = append(result, line+scroll.DisplayBar)
		} else {
			result = append(result, line+scroll.DisplayTrack)
		}

	}
	return result
	// return m.lines[m.cursor:window]
}

func (m Model) View() tea.View {
	return tea.NewView(strings.Join(m.Render(), "\n"))
}
