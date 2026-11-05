package cmd

import (
	"image/color"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Motion for the daily form: moving to another question, or to the review or
// context screen and back, eases the new content in from the terminal's own
// background. Only colors change; the text and layout of every frame are the
// settled ones, so nothing moves under the author's eyes. `[seneca] motion =
// false` in config.toml turns it off.

const (
	fadeFrame  = 32 * time.Millisecond
	fadeFrames = 5 // about a sixth of a second
	// fadeFloor is how visible new content starts: tabbing eases a question in
	// without blanking it, so moving quickly never flashes an empty screen.
	fadeFloor = 0.3
)

// formFade is the switch being drawn: the frames it has left, counted rather
// than timed, and the generation that voids a superseded switch's ticks.
type formFade struct {
	remaining int
	seq       int
}

// fadeTickMsg draws the next frame of the switch Seq names.
type fadeTickMsg struct{ seq int }

// formScreen is what a switch compares across one Update.
type formScreen struct {
	phase  phase
	active int
}

func (m reflectionModel) screen() formScreen {
	return formScreen{phase: m.phase, active: m.active}
}

// motionInit asks the terminal for the colors it draws with: the fade blends
// toward the real background, and a terminal that does not answer is never
// faded rather than faded toward a guess.
func (m reflectionModel) motionInit() tea.Cmd {
	if !m.motion {
		return nil
	}
	return tea.Batch(tea.RequestBackgroundColor, tea.RequestForegroundColor)
}

// handleMotionMsg answers the messages motion owns. ok is false for every
// other message.
func (m reflectionModel) handleMotionMsg(msg tea.Msg) (reflectionModel, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.canvasBackground = msg.Color
		return m, nil, true
	case tea.ForegroundColorMsg:
		m.canvasForeground = msg.Color
		return m, nil, true
	case fadeTickMsg:
		if msg.seq != m.fade.seq || m.fade.remaining <= 0 {
			return m, nil, true
		}
		m.fade.remaining--
		if m.fade.remaining == 0 {
			return m, nil, true
		}
		return m, fadeTick(msg.seq), true
	}
	return m, nil, false
}

// stopFade finishes a fade at once, as the next key does.
func (m *reflectionModel) stopFade() {
	m.fade.seq++
	m.fade.remaining = 0
}

// noteSwitch starts a fade when an Update moved to another question or screen.
func (m *reflectionModel) noteSwitch(before formScreen) tea.Cmd {
	if !m.motion || m.screen() == before {
		return nil
	}
	m.fade.seq++
	m.fade.remaining = fadeFrames
	return fadeTick(m.fade.seq)
}

func fadeTick(seq int) tea.Cmd {
	return tea.Tick(fadeFrame, func(time.Time) tea.Msg { return fadeTickMsg{seq: seq} })
}

// fadeReveal is how far the new content has faded in, from fadeFloor on the
// switch's own frame to 1 once its last tick has run.
func (m reflectionModel) fadeReveal() float64 {
	if !m.motion || m.fade.remaining <= 0 {
		return 1
	}
	t := float64(fadeFrames-m.fade.remaining) / fadeFrames
	eased := 1 - math.Pow(1-t, 3)
	return fadeFloor + (1-fadeFloor)*eased
}

// fadeRows draws lines [from, to) of content partway between the terminal
// background and their own colors. Every other line is returned byte for byte.
func (m reflectionModel) fadeRows(content string, from, to int) string {
	reveal := m.fadeReveal()
	if reveal >= 1 || m.canvasBackground == nil || m.canvasForeground == nil {
		return content
	}
	return fadeLines(content, from, to, reveal, m.canvasBackground, m.canvasForeground)
}

// fadeLines blends every cell of lines [from, to) toward background by
// 1-reveal. Cells are read back from the rendered line, so nested styles and
// wide characters keep their geometry; a cell in the terminal's default colors
// is blended from the colors the terminal reported.
func fadeLines(content string, from, to int, reveal float64, background, foreground color.Color) string {
	lines := strings.Split(content, "\n")
	for y := max(from, 0); y < min(to, len(lines)); y++ {
		width := lipgloss.Width(lines[y])
		if width == 0 {
			continue
		}
		canvas := lipgloss.NewCanvas(width, 1).Compose(lipgloss.NewLayer(lines[y]))
		for x := range width {
			cell := canvas.CellAt(x, 0)
			if cell == nil || cell.Width == 0 {
				continue
			}
			fg := cell.Style.Fg
			if fg == nil {
				fg = foreground
			}
			cell.Style.Fg = blend(background, fg, reveal)
			// A cell on the terminal's own background keeps it, so the fade
			// never paints a block where the terminal shows through.
			if cell.Style.Bg != nil {
				cell.Style.Bg = blend(background, cell.Style.Bg, reveal)
			}
		}
		lines[y] = canvas.Render()
	}
	return strings.Join(lines, "\n")
}

// blend mixes from toward to by t, per 8-bit channel.
func blend(from, to color.Color, t float64) color.Color {
	fr, fg, fb, _ := from.RGBA()
	tr, tg, tb, _ := to.RGBA()
	mix := func(a, b uint32) uint8 {
		return uint8(math.Round(float64(a>>8) + (float64(b>>8)-float64(a>>8))*t))
	}
	return color.RGBA{R: mix(fr, tr), G: mix(fg, tg), B: mix(fb, tb), A: 0xff}
}
