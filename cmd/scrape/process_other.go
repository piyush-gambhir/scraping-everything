//go:build !linux

package main

func protectMemory() {}

func runAsInit() (code int, done bool) { return 0, false }
