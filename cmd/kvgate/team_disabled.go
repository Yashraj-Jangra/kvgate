//go:build !teams

package main

import (
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/planner"
	"io"
	"net/http"
	"net/url"
)

const teamBuild = "team support requires go build -tags teams or the official Docker image"

func teamHandler(*planner.Session, *url.URL, string, string, io.Writer) (http.Handler, func(), error) {
	return nil, nil, fmt.Errorf("%s", teamBuild)
}
func runTeam(_ []string, _, stderr io.Writer) int {
	fmt.Fprintln(stderr, teamBuild)
	return exitError
}
