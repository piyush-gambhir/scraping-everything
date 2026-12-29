package browser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStaleFolders(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	dead, owner, err := makeFolder("chromium")
	if err != nil {
		t.Fatal(err)
	}
	owner.Close() // as the system does when the process ends
	os.MkdirAll(filepath.Join(dead, "Default", "Cache"), 0o700)
	live, owner, err := makeFolder("chromium")
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()

	// These look like ours, and nothing proves that they are.
	older := filepath.Join(temp, "scrape-chromium-1")
	os.Mkdir(older, 0o700)
	elsewhere := filepath.Join(temp, "photos")
	os.Mkdir(elsewhere, 0o700)
	os.WriteFile(filepath.Join(elsewhere, ownerFile), nil, 0o600)
	os.Symlink(elsewhere, filepath.Join(temp, "scrape-chromium-2"))
	linked := filepath.Join(temp, "scrape-chromium-3")
	os.Mkdir(linked, 0o700)
	os.Symlink(filepath.Join(elsewhere, ownerFile), filepath.Join(linked, ownerFile))

	removeStaleFolders()
	if _, err := os.Stat(dead); !os.IsNotExist(err) {
		t.Error("the folder of a dead process is still there")
	}
	for _, dir := range []string{live, older, elsewhere, linked} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s was removed", filepath.Base(dir))
		}
	}
}
