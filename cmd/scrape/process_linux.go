package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// ourselves is the path of this program, to start it again. This one leads to the running version, also
// after an update has replaced or removed the file.
func ourselves() (string, error) {
	const self = "/proc/self/exe"
	if _, err := os.Stat(self); err != nil {
		return os.Executable()
	}
	return self, nil
}

// protectMemory keeps other processes of the same user, such as a browser that a page has broken
// into, from reading our memory and environment, where the keys are.
func protectMemory() {
	const prSetDumpable = 4
	syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0)
}

// runAsInit does the work of the first process in a container, if that is what we are: it runs the
// program as a child, passes signals on and clears away the remains of dead browsers. A separate
// init such as docker's would hold the keys in an environment that a browser can read.
func runAsInit() (code int, done bool) {
	if os.Getpid() != 1 {
		return 0, false
	}
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT)
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "scrape:", err)
		return 1, true
	}
	child, err := os.StartProcess(self, os.Args, &os.ProcAttr{Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
	if err != nil {
		fmt.Fprintln(os.Stderr, "scrape:", err)
		return 1, true
	}
	protectMemory()
	go func() {
		for s := range signals {
			child.Signal(s)
		}
	}()
	for {
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &status, 0, nil)
		switch {
		case err == syscall.EINTR:
		case err != nil:
			return 1, true
		case pid == child.Pid && status.Signaled():
			return 128 + int(status.Signal()), true
		case pid == child.Pid:
			return status.ExitStatus(), true
		}
	}
}
