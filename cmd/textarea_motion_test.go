package cmd

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func motionModel(t *testing.T) reflectionModel {
	t.Helper()
	m := newReflectionModel(reflectionTUIConfig{
		questions: []string{"First question?", "Second question?", "Third question?"},
		date:      "2026-11-05",
		motion:    true,
	}, true)
	m = sized(m, 80, 24)
	return send(m,
		tea.BackgroundColorMsg{Color: color.RGBA{R: 0x10, G: 0x10, B: 0x10, A: 0xff}},
		tea.ForegroundColorMsg{Color: color.RGBA{R: 0xf0, G: 0xf0, B: 0xf0, A: 0xff}},
	)
}

// Finish every pending frame of the fade the model is drawing.
func settleFade(m reflectionModel) reflectionModel {
	for m.fade.remaining > 0 {
		m = send(m, fadeTickMsg{seq: m.fade.seq})
	}
	return m
}

func viewLines(m reflectionModel) []string {
	return strings.Split(m.View().Content, "\n")
}

// Tab eases the next question in: its title and field draw fainter at first,
// while the header, the step dots, and the footer change at once, and no frame
// changes a character.
func TestTabFadesTheNextQuestionIn(t *testing.T) {
	t.Parallel()

	m := send(motionModel(t), key("tab"))
	if m.fade.remaining != fadeFrames {
		t.Fatal("Tab started no fade")
	}
	fading := viewLines(m)
	settled := viewLines(settleFade(m))
	if len(fading) != len(settled) {
		t.Fatalf("the fade changed the layout: %d lines, want %d", len(fading), len(settled))
	}
	const fadeFrom = 4 // header, blank, step dots, blank
	changed := false
	for i := range fading {
		if ansi.Strip(fading[i]) != ansi.Strip(settled[i]) {
			t.Fatalf("line %d changed text while fading", i)
		}
		fixed := i < fadeFrom || i == len(fading)-1
		if fixed && fading[i] != settled[i] {
			t.Fatalf("line %d (header, steps, or footer) faded", i)
		}
		changed = changed || (!fixed && fading[i] != settled[i])
	}
	if !changed {
		t.Fatal("the question did not fade")
	}
}

// Reaching the review screen fades it in too; the next key finishes a fade at
// once, and typing inside a field is not a switch.
func TestReviewFadesAndTheNextKeyFinishes(t *testing.T) {
	t.Parallel()

	m := typeInto(motionModel(t), "words")
	if m.fade.remaining != 0 {
		t.Fatal("typing started a fade")
	}
	m = send(m, key("ctrl+s"))
	if m.phase != phaseReviewing || m.fade.remaining != fadeFrames {
		t.Fatal("the review screen did not fade in")
	}
	m = send(m, key("j"))
	if m.fade.remaining != 0 {
		t.Fatal("a key left the fade running")
	}
}

// Without motion, or before the terminal has said what colors it draws with,
// nothing fades.
func TestNoFadeWithoutMotionOrTerminalColors(t *testing.T) {
	t.Parallel()

	still := sized(newReflectionModel(reflectionTUIConfig{questions: []string{"A?", "B?"}}, true), 80, 24)
	if still = send(still, key("tab")); still.fade.remaining != 0 {
		t.Fatal("a form without motion started a fade")
	}

	unanswered := sized(newReflectionModel(reflectionTUIConfig{questions: []string{"A?", "B?"}, motion: true}, true), 80, 24)
	unanswered = send(unanswered, key("tab"))
	if got, want := unanswered.View().Content, settleFade(unanswered).View().Content; got != want {
		t.Fatal("faded toward colors the terminal never reported")
	}
}

func TestMotionConfigDefaultsOn(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	if on, err := loadMotion(home); err != nil || !on {
		t.Fatalf("no config: motion %v, err %v; want on", on, err)
	}
	writeConfigFile(t, home, "[seneca]\nmotion = false\n")
	if on, err := loadMotion(home); err != nil || on {
		t.Fatalf("motion = false: motion %v, err %v; want off", on, err)
	}
}
