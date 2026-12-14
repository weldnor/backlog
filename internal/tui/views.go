package tui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"gopkg.in/yaml.v3"

	"github.com/weldnor/backlog/internal/store"
)

// A saved view is a named filter query. Views belong to the person, not the
// project, so they live in the user's configuration directory and never in
// the repository: validate, StrayFiles and git never see them.
type savedView struct {
	Name  string `yaml:"name"`
	Query string `yaml:"query"`
}

type viewsFile struct {
	Views []savedView `yaml:"views"`
}

func (m *Model) configDir() string {
	if m.opts.ConfigDir != "" {
		return m.opts.ConfigDir
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return dir
}

func viewsPath(configDir string) string {
	return filepath.Join(configDir, "backlog", "views.yaml")
}

func loadViews(configDir string) ([]savedView, error) {
	if configDir == "" {
		return nil, errors.New("no user configuration directory")
	}
	data, err := os.ReadFile(viewsPath(configDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f viewsFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return f.Views, nil
}

func saveViews(configDir string, views []savedView) error {
	if configDir == "" {
		return errors.New("no user configuration directory to save views in")
	}
	path := viewsPath(configDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(viewsFile{Views: views})
	if err != nil {
		return err
	}
	return store.WriteFileAtomic(path, data)
}

func (m *Model) saveViewAction(act action) tea.Cmd {
	m.overlay = ""
	if act != actConfirm {
		return nil
	}
	name := strings.TrimSpace(m.input.Value())
	if name == "" {
		m.notify(toastErr, m.g.fail+" a view needs a name")
		return nil
	}
	views := append([]savedView{}, m.views...)
	replaced := false
	for i := range views {
		if views[i].Name == name {
			views[i].Query, replaced = m.query, true
		}
	}
	if !replaced {
		if len(views) >= 9 {
			m.notify(toastErr, m.g.fail+" nine views at most: v1 to v9")
			return nil
		}
		views = append(views, savedView{Name: name, Query: m.query})
	}
	if err := saveViews(m.configDir(), views); err != nil {
		m.notify(toastErr, m.g.fail+" "+err.Error())
		return nil
	}
	m.views = views
	n := 0
	for i, v := range views {
		if v.Name == name {
			n = i + 1
		}
	}
	m.notify(toastOK, m.g.ok+" saved view "+name+" as v"+strconv.Itoa(n))
	return nil
}

func (m *Model) viewPickAction(act action) tea.Cmd {
	m.overlay = ""
	n, err := strconv.Atoi(strings.TrimPrefix(string(act), "pick-"))
	if err != nil {
		return nil
	}
	if n < 1 || n > len(m.views) {
		m.notify(toastErr, "no saved view "+strconv.Itoa(n))
		return nil
	}
	v := m.views[n-1]
	m.setQuery(v.Query)
	m.notify(toastInfo, "view "+v.Name+": "+v.Query)
	return nil
}
