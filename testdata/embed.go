// Package fixtures provides the local examples for the interactive planners.
package fixtures

import "embed"

//go:embed *.json system-prompt-base.txt
var Files embed.FS
