//go:build !windows

package planner

import "os"

func enableConsole(*os.File) (func(), error) { return func() {}, nil }
