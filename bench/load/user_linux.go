package main

import (
	"os/exec"
	"syscall"
)

// as makes a command run as another user.
func as(cmd *exec.Cmd, user int) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(user), Gid: uint32(user)}}
	return nil
}
