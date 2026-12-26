//go:build !windows

package main

// takeOver has nothing to do where there is no Windows Installer: a
// package manager replaces the file and the desktop starts the agent.
func takeOver() bool { return true }
