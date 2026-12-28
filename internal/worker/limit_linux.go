package worker

import (
	"os"
	"syscall"
)

// limitMemory makes the system hold the limit too, with some room for the runtime. If the machine
// or the container runs out, this process is the one to go, and not the program that started it.
func limitMemory() {
	const limit = 2 * maxMemory
	syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: limit, Max: limit})
	os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)
}
