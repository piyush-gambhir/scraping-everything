package pdf

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPreparedParser(t *testing.T) {
	folder := t.TempDir()
	start := time.Now()
	if err := Prepare(folder); err != nil {
		t.Fatal(err)
	}
	making := time.Since(start)
	ready := func() time.Duration {
		start := time.Now()
		pool, err := load(folder)
		if err != nil {
			t.Fatal(err)
		}
		pool.Close()
		return time.Since(start)
	}
	if took := ready(); took > making/3 {
		t.Errorf("loading it took %v, and making it %v", took, making)
	}
	// Another version, or another kind of processor, finds nothing that fits. In an image it cannot write either.
	files, _ := filepath.Glob(filepath.Join(folder, "*", "*"))
	if len(files) != 1 {
		t.Fatalf("got %v", files)
	}
	if err := os.Remove(files[0]); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Dir(files[0])
	if err := os.Chmod(inner, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(inner, 0o700) })
	ready()
	if os.Getuid() != 0 && Prepare(folder) == nil {
		t.Error("nobody said that nothing was written")
	}
}
