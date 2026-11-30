package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// startWatcher watches a config file in a temp dir and returns the watcher,
// the file's path and the channel that receives a value for each reload.
func startWatcher(t *testing.T) (*ConfigFileWatcher, string, chan struct{}) {
	t.Helper()
	// Resolve symlinks (/var -> /private/var) so the path matches what the watcher reports.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "finicky.js")
	if err := os.WriteFile(path, []byte("export default {}"), 0644); err != nil {
		t.Fatal(err)
	}

	changed := make(chan struct{}, 1)
	cfw, err := NewConfigFileWatcher(path, "test", changed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cfw.TearDown)

	waitForWatch(t, cfw, path)
	return cfw, path, changed
}

// waitForWatch blocks until the watcher is watching path. fsnotify drops its
// watch on a removed file before reporting the removal, so after a reload this
// only returns once the watcher has caught up.
func waitForWatch(t *testing.T, cfw *ConfigFileWatcher, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(cfw.watcher.WatchList(), path) {
		if time.Now().After(deadline) {
			t.Fatalf("%s was never watched", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitForReload(t *testing.T, changed chan struct{}, what string) {
	t.Helper()
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatalf("no reload after %s", what)
	}
}

// Many editors save by writing a temp file and renaming it over the original.
func TestWatcherReloadsAfterEachReplace(t *testing.T) {
	cfw, path, changed := startWatcher(t)

	for _, what := range []string{"first replace", "second replace", "third replace"} {
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, []byte("export default {} // "+what), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, path); err != nil {
			t.Fatal(err)
		}
		waitForReload(t, changed, what)
		waitForWatch(t, cfw, path)
	}
}

func TestWatcherReloadsAfterDeleteAndRecreate(t *testing.T) {
	cfw, path, changed := startWatcher(t)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	waitForReload(t, changed, "delete")

	// The watcher falls back to watching the folder.
	waitForWatch(t, cfw, filepath.Dir(path))
	if err := os.WriteFile(path, []byte("export default {}"), 0644); err != nil {
		t.Fatal(err)
	}
	waitForReload(t, changed, "recreate")
	waitForWatch(t, cfw, path)

	if err := os.WriteFile(path, []byte("export default {} // edited"), 0644); err != nil {
		t.Fatal(err)
	}
	waitForReload(t, changed, "write after recreate")
}
