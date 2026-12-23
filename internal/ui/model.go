package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/DragonSecurity/ssh-sync-go/internal/hosts"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
)

type item struct {
	title, desc string
	kind        string
} // kind: host|key

func (i item) Title() string       { return i.title }
func (i item) Description() string { return i.desc }
func (i item) FilterValue() string { return i.title + " " + i.desc }

type model struct {
	tab    int // 0 hosts, 1 keys, 2 help
	lHosts list.Model
	lKeys  list.Model
	status string
	styles styles
}

type styles struct {
	tabActive   lipgloss.Style
	tabInactive lipgloss.Style
	help        lipgloss.Style
	status      lipgloss.Style
}

func Run() error {
	_, err := tea.NewProgram(newModel()).Run()
	return err
}

func newModel() model {
	hItems := []list.Item{}
	kItems := []list.Item{}

	// load hosts
	hlist, _ := hosts.Load(store.ManagedConfigPath())
	for _, h := range hlist {
		desc := fmt.Sprintf("%s  user=%s  port=%s  id=%s", h.HostName, h.User, h.Port, shortPath(h.IdentityFile))
		hItems = append(hItems, item{title: h.Name, desc: desc, kind: "host"})
	}

	// load keys
	keys, _ := store.ListPrivateKeys()
	for _, k := range keys {
		kItems = append(kItems, item{title: k, desc: filepath.Join(store.SSHDir(), k), kind: "key"})
	}

	lh := list.New(hItems, list.NewDefaultDelegate(), 0, 0)
	lh.Title = "Hosts (Enter = open in editor)"
	lk := list.New(kItems, list.NewDefaultDelegate(), 0, 0)
	lk.Title = "Keys (Enter = open .pub, E = open private)"

	return model{
		tab:    0,
		lHosts: lh,
		lKeys:  lk,
		styles: styles{
			tabActive:   lipgloss.NewStyle().Bold(true),
			tabInactive: lipgloss.NewStyle().Foreground(lipgloss.Color("#777")),
			help:        lipgloss.NewStyle().Foreground(lipgloss.Color("#888")),
			status:      lipgloss.NewStyle().Foreground(lipgloss.Color("#0b0")),
		},
	}
}

// Init asks for the background color, because the list styles are made for
// either a dark or a light terminal.
func (m model) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		switch v.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "tab":
			m.tab = (m.tab + 1) % 3
		case "shift+tab":
			m.tab = (m.tab + 2) % 3
		case "enter":
			if m.tab == 0 { // open managed conf for host editing
				path := store.ManagedConfigPath()
				m.status = openInEditor(path)
			} else if m.tab == 1 { // open .pub for selected key
				if it, ok := m.lKeys.SelectedItem().(item); ok {
					m.status = openInEditor(it.desc + ".pub")
				}
			}
		case "e":
			if m.tab == 1 { // open private key carefully
				if it, ok := m.lKeys.SelectedItem().(item); ok {
					m.status = openInEditor(it.desc)
				}
			}
		}
	case tea.BackgroundColorMsg:
		delegate := list.NewDefaultDelegate()
		delegate.Styles = list.NewDefaultItemStyles(v.IsDark())
		for _, l := range []*list.Model{&m.lHosts, &m.lKeys} {
			l.Styles = list.DefaultStyles(v.IsDark())
			l.SetDelegate(delegate)
			// These copied the dark styles when the list was created.
			l.Help.Styles = help.DefaultStyles(v.IsDark())
			l.FilterInput.SetStyles(l.Styles.Filter)
			l.Paginator.ActiveDot = l.Styles.ActivePaginationDot.String()
			l.Paginator.InactiveDot = l.Styles.InactivePaginationDot.String()
		}
	case tea.WindowSizeMsg:
		h := v.Height - 4
		w := v.Width
		m.lHosts.SetSize(w, h)
		m.lKeys.SetSize(w, h)
	}
	switch m.tab {
	case 0:
		m.lHosts, _ = m.lHosts.Update(msg)
	case 1:
		m.lKeys, _ = m.lKeys.Update(msg)
	}
	return m, nil
}

func (m model) View() tea.View {
	tabs := []string{
		m.styles.tabActive.Render("[Hosts]"),
		m.styles.tabInactive.Render(" Keys "),
		m.styles.tabInactive.Render(" Help "),
	}
	if m.tab == 1 {
		tabs[0], tabs[1] = tabs[1], tabs[0]
	} else if m.tab == 2 {
		tabs[0] = m.styles.tabInactive.Render(" Hosts ")
		tabs[1] = m.styles.tabInactive.Render(" Keys ")
		tabs[2] = m.styles.tabActive.Render("[Help]")
	}
	var body string
	switch m.tab {
	case 0:
		body = m.lHosts.View()
	case 1:
		body = m.lKeys.View()
	case 2:
		body = m.styles.help.Render(
			"q: quit   tab/shift+tab: switch   enter: open   e: open private key (Keys tab)\n" +
				"Hosts are managed in ~/.ssh/ssh_sync.conf (auto-included in ~/.ssh/config).",
		)
	}
	status := m.styles.status.Render(m.status)
	v := tea.NewView(fmt.Sprintf("%s  %s  %s\n\n%s\n\n%s",
		tabs[0], tabs[1], tabs[2], body, status))
	v.AltScreen = true
	return v
}

func openInEditor(path string) string {
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	editor := store.DefaultEditor()
	args := strings.Split(editor, " ")
	cmd := exec.Command(args[0], append(args[1:], path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return "open failed: " + err.Error()
	}
	return "opened: " + path
}

func shortPath(p string) string {
	home, _ := os.UserHomeDir()
	return strings.Replace(p, home, "~", 1)
}
