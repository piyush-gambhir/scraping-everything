//go:build !linux

package main

import "os"

// ourselves is the path of this program, to start it again.
func ourselves() (string, error) { return os.Executable() }

func protectMemory() {}

func runAsInit() (code int, done bool) { return 0, false }
