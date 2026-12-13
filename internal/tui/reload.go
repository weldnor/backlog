package tui

import (
	"os"
	"path/filepath"
	"time"

	"github.com/weldnor/backlog/internal/store"
)

// fingerprint is what one look at the task folders saw: every file's name,
// size and modification time. Polling it once a second is how the TUI notices
// changes made by the CLI, an agent or the web UI; backlogs are small enough
// that a walk costs well under a millisecond, and polling behaves the same on
// every platform, renames on Windows included.
type fingerprint map[string]fileStamp

type fileStamp struct {
	size  int64
	mtime time.Time
}

func (f fingerprint) equal(o fingerprint) bool {
	if len(f) != len(o) {
		return false
	}
	for k, v := range f {
		w, ok := o[k]
		if !ok || w.size != v.size || !w.mtime.Equal(v.mtime) {
			return false
		}
	}
	return true
}

// fingerprintOf looks at .backlog/tasks/ and each folder directly under it;
// files directly in tasks/ are the old flat layout, still read.
func fingerprintOf(st *store.Store) (fingerprint, error) {
	root := st.TasksPath()
	fp := fingerprint{}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			stamp(fp, e.Name(), e)
			continue
		}
		sub, err := os.ReadDir(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		for _, f := range sub {
			if !f.IsDir() {
				stamp(fp, e.Name()+"/"+f.Name(), f)
			}
		}
	}
	return fp, nil
}

func stamp(fp fingerprint, key string, e os.DirEntry) {
	info, err := e.Info()
	if err != nil {
		return
	}
	fp[key] = fileStamp{size: info.Size(), mtime: info.ModTime()}
}
