package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// usage follows what the containers of one tool take, as the kernel counts it for each of them. For this our
// own container sees the control groups of the machine, read-only.
type usage struct {
	folders []string
	begun   float64

	mu   sync.Mutex
	peak int64 // since the last look
	most int64
}

// spent is what one read took.
type spent struct {
	took   time.Duration
	cpu    float64 // seconds
	memory int64   // the most at one time, all containers together
}

// watch follows containers by their full ids. It returns nil if there are none, as for a hosted service.
func watch(ids []string) *usage {
	u := &usage{}
	for _, id := range ids {
		for _, place := range []string{"/sys/fs/cgroup/docker/" + id, "/sys/fs/cgroup/system.slice/docker-" + id + ".scope"} {
			if _, err := os.Stat(filepath.Join(place, "cpu.stat")); err == nil {
				u.folders = append(u.folders, place)
			}
		}
	}
	if len(u.folders) == 0 || len(u.folders) != len(ids) {
		return nil
	}
	u.begun = u.cpu()
	go func() {
		for {
			now := u.memory()
			u.mu.Lock()
			u.peak, u.most = max(u.peak, now), max(u.most, now)
			u.mu.Unlock()
			time.Sleep(200 * time.Millisecond)
		}
	}()
	return u
}

// field reads one number of a control group's file: the line with that name, or the whole file.
func field(file, name string) int64 {
	raw, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	if name == "" {
		n, _ := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
		return n
	}
	for s := bufio.NewScanner(bytes.NewReader(raw)); s.Scan(); {
		if key, value, _ := strings.Cut(s.Text(), " "); key == name {
			n, _ := strconv.ParseInt(value, 10, 64)
			return n
		}
	}
	return 0
}

func (u *usage) cpu() (seconds float64) {
	for _, folder := range u.folders {
		seconds += float64(field(filepath.Join(folder, "cpu.stat"), "usage_usec")) / 1e6
	}
	return seconds
}

// memory is counted as "docker stats" does: without files that the system may drop at any time.
func (u *usage) memory() (bytes int64) {
	for _, folder := range u.folders {
		bytes += field(filepath.Join(folder, "memory.current"), "") - field(filepath.Join(folder, "memory.stat"), "inactive_file")
	}
	return bytes
}

// killed is how many processes the system ended because a container was at its memory limit.
func (u *usage) killed() (n int64) {
	for _, folder := range u.folders {
		n += field(filepath.Join(folder, "memory.events"), "oom_kill")
	}
	return n
}

// start begins to measure one read. What a tool does for it after its answer is not in here, but in the total.
func (u *usage) start() (stop func() spent) {
	begun := time.Now()
	if u == nil {
		return func() spent { return spent{took: time.Since(begun)} }
	}
	before, now := u.cpu(), u.memory()
	u.mu.Lock()
	u.peak = now
	u.mu.Unlock()
	return func() spent {
		s := spent{took: time.Since(begun), cpu: u.cpu() - before}
		now := u.memory()
		u.mu.Lock()
		defer u.mu.Unlock()
		s.memory = max(u.peak, now)
		return s
	}
}
