//go:build !linux

package main

import (
	"errors"
	"os/exec"
)

func as(*exec.Cmd, int) error { return errors.New("this works on Linux only") }
