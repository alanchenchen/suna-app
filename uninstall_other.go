//go:build !darwin && !windows

package main

import "github.com/egoist/mygo"

func runInstallerCommand([]string) (int, bool)      { return 0, false }
func macUninstall(*mygo.Window, func() bool) func() { return nil }
