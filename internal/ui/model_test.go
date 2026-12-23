package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func testModel(t *testing.T) tea.Model {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	ssh := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(ssh, 0o700); err != nil {
		t.Fatal(err)
	}
	conf := "Host keycloak\n  HostName 192.0.2.10\n  User dragon\n"
	if err := os.WriteFile(filepath.Join(ssh, "ssh_sync.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	m, _ := newModel().Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

func content(m tea.Model) string { return m.(model).View().Content }

func TestViewListsHostsOnTheAlternateScreen(t *testing.T) {
	m := testModel(t)
	if !m.(model).View().AltScreen {
		t.Error("the UI must use the alternate screen")
	}
	if got := content(m); !strings.Contains(got, "keycloak") || !strings.Contains(got, "192.0.2.10") {
		t.Errorf("host missing from view:\n%s", got)
	}
}

func TestTabKeysSwitchTabs(t *testing.T) {
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	backtab := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	m := testModel(t)
	for i, step := range []struct {
		key  tea.KeyPressMsg
		want string
	}{{tab, "Keys (Enter"}, {tab, "q: quit   tab/shift+tab"}, {tab, "Hosts (Enter"}, {backtab, "q: quit   tab/shift+tab"}} {
		m, _ = m.Update(step.key)
		if got := content(m); !strings.Contains(got, step.want) {
			t.Fatalf("step %d: %q missing from view:\n%s", i, step.want, got)
		}
	}
}

func TestQuitKeys(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: 'c', Mod: tea.ModCtrl}} {
		_, cmd := testModel(t).Update(key)
		if cmd == nil {
			t.Fatalf("%s did not quit", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s did not quit", key)
		}
	}
}

func TestStylesFollowTheTerminalBackground(t *testing.T) {
	m := testModel(t)
	dark, _ := m.Update(tea.BackgroundColorMsg{Color: color.Black})
	light, _ := m.Update(tea.BackgroundColorMsg{Color: color.White})
	if content(dark) == content(light) {
		t.Error("light and dark terminals get the same styles")
	}
}
