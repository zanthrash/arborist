package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func press(m Model, keys ...string) Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		nm, _ := m.Update(msg)
		m = nm.(Model)
	}
	return m
}

func TestKeys(t *testing.T) {
	m := New(FakeRows())
	if g := m.groups(); len(g) != 3 || g[0].name != "Ready to clean" {
		t.Fatalf("groups = %+v", g)
	}

	m = press(m, "j") // groups pane: next group
	if m.gcur != 1 || m.focus != paneGroups {
		t.Fatalf("j on groups: gcur=%d focus=%d", m.gcur, m.focus)
	}
	m = press(m, "j", "j", "j") // clamps at last group
	if m.gcur != 2 {
		t.Fatalf("clamp: gcur=%d", m.gcur)
	}
	m = press(m, "k", "k", "l", "j", "j", "j") // Ready to clean has 2 rows → clamp at 1
	if m.focus != paneItems || m.icur != 1 {
		t.Fatalf("items: focus=%d icur=%d", m.focus, m.icur)
	}
	m = press(m, "tab")
	if m.focus != paneGroups {
		t.Fatalf("tab: focus=%d", m.focus)
	}
	m = press(m, "h", "k")
	if m.gcur != 0 {
		t.Fatalf("k clamp: gcur=%d", m.gcur)
	}

	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}); cmd == nil {
		t.Fatal("q should quit")
	}
	if v := m.View(); !strings.Contains(v, "Details") || !strings.Contains(v, "feat/scan") {
		t.Fatalf("view missing panes:\n%s", v)
	}
	if v := New(nil).View(); !strings.Contains(v, "all clean") {
		t.Fatal("empty view")
	}
}
