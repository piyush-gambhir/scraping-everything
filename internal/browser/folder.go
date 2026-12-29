package browser

import (
	"os"
	"path/filepath"
	"syscall"
)

// ownerFile is locked for as long as the process that made the folder lives. The system lets go of
// the lock when that process ends, however it ends.
const ownerFile = "scrape-owner"

// makeFolder makes a folder for one browser. Close owner after the folder is gone.
func makeFolder(engine string) (dir string, owner *os.File, err error) {
	dir, err = os.MkdirTemp("", "scrape-"+engine+"-")
	if err != nil {
		return "", nil, err
	}
	// The file gets its name when it is locked, so that nobody finds it unlocked.
	unnamed := filepath.Join(dir, ownerFile+".new")
	owner, err = os.OpenFile(unnamed, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err == nil {
		if err = syscall.Flock(int(owner.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			err = os.Rename(unnamed, filepath.Join(dir, ownerFile))
		}
	}
	if err != nil {
		owner.Close()
		os.RemoveAll(dir)
		return "", nil, err
	}
	return dir, owner, nil
}

// removeStaleFolders removes what a killed process left behind. It only touches folders that have
// our name and our owner file, belong to our user, and whose owner is dead.
func removeStaleFolders() {
	found, _ := filepath.Glob(filepath.Join(os.TempDir(), "scrape-*", ownerFile))
	for _, name := range found {
		removeIfStale(name)
	}
}

func removeIfStale(ownerName string) {
	dir := filepath.Dir(ownerName)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return // a link could lead anywhere
	}
	if s, ok := info.Sys().(*syscall.Stat_t); !ok || int(s.Uid) != os.Getuid() {
		return
	}
	owner, err := os.OpenFile(ownerName, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	defer owner.Close()
	if syscall.Flock(int(owner.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
		os.RemoveAll(dir)
	}
}
