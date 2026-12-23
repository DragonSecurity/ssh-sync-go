package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
)

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

func testModel(t *testing.T) tea.Model {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	ssh := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(ssh, 0o700); err != nil {
		t.Fatal(err)
	}
	conf := "Host keycloak\n  HostName 192.0.2.10\n  User dragon\nHost sqldb\n  HostName 192.0.2.20\n"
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

func press(t *testing.T, m tea.Model, keys ...tea.KeyPressMsg) tea.Model {
	t.Helper()
	for _, k := range keys {
		var cmd tea.Cmd
		m, cmd = m.Update(k)
		m = deliver(t, m, cmd)
	}
	return m
}

// deliver runs a command the way the program would. Quitting fails the test;
// timers (the cursor blink) are not waited for.
func deliver(t *testing.T, m tea.Model, cmd tea.Cmd) tea.Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		switch msg := msg.(type) {
		case tea.QuitMsg:
			t.Fatal("the UI quit")
		case tea.BatchMsg:
			for _, c := range msg {
				m = deliver(t, m, c)
			}
		case nil:
		default:
			m, _ = m.Update(msg)
		}
	case <-time.After(200 * time.Millisecond):
	}
	return m
}

func typed(s string) (keys []tea.KeyPressMsg) {
	for _, r := range s {
		keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return keys
}

func TestActiveTabIsMarked(t *testing.T) {
	m := testModel(t)
	for _, want := range []string{"[Hosts]   Keys    Help ", " Hosts   [Keys]   Help ", " Hosts    Keys   [Help]"} {
		if got := strings.SplitN(ansi.ReplaceAllString(content(m), ""), "\n", 2)[0]; got != want {
			t.Errorf("tab bar = %q, want %q", got, want)
		}
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
}

func TestFilterNarrowsTheListAndTakesCommandLetters(t *testing.T) {
	m := testModel(t)
	// "q" quits outside a filter; here it is part of the search text.
	m = press(t, m, typed("/sql")...)
	got := ansi.ReplaceAllString(content(m), "")
	if !strings.Contains(got, "192.0.2.20") || strings.Contains(got, "192.0.2.10") {
		t.Errorf("filter \"sql\" should leave only the sql host:\n%s", got)
	}
	// Esc clears the filter, and a second one does not quit.
	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	m = press(t, m, esc, esc)
	if got := content(m); !strings.Contains(got, "192.0.2.10") {
		t.Errorf("clearing the filter should show all hosts:\n%s", got)
	}
}

func TestHostsAreReloadedAfterEditing(t *testing.T) {
	m := testModel(t)
	path := store.ManagedConfigPath()
	if err := os.WriteFile(path, []byte("Host added\n  HostName 192.0.2.30\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, _ = m.Update(editorClosed{path: path})
	if got := content(m); !strings.Contains(got, "192.0.2.30") || !strings.Contains(got, "opened: ") {
		t.Errorf("edited hosts missing from view:\n%s", got)
	}
}
