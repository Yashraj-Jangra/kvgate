//go:build teams

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/Yashraj-Jangra/kvgate/internal/planner"
	"github.com/Yashraj-Jangra/kvgate/internal/team"
)

func teamHandler(s *planner.Session, u *url.URL, db, file string, stderr io.Writer) (http.Handler, func(), error) {
	a, err := team.Load(file)
	if err != nil {
		return nil, nil, err
	}
	store, err := team.Open(db)
	if err != nil {
		return nil, nil, err
	}
	stop, err := store.StartRetention(a.Days, func() { fmt.Fprintln(stderr, "kvgate: team retention failed") })
	if err != nil {
		store.Close()
		return nil, nil, err
	}
	return store.Handler(u, s, a), func() { stop(); store.Close() }, nil
}

func runTeam(args []string, out, stderr io.Writer) int {
	const usage = "usage: kvgate team init ACCESS.json | key | backup DB NEW_FILE | restore BACKUP NEW_DB | rollback DB | migrate DB"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		return exitPass
	}
	var err error
	switch {
	case len(args) == 1 && args[0] == "key", len(args) == 2 && args[0] == "init":
		var raw, digest string
		raw, digest, err = team.Key()
		if err == nil && args[0] == "init" {
			a := team.Access{Days: 30, Members: []team.Member{{ID: "admin", Role: "admin", SHA: digest}}}
			err = saveObservation(args[1], a)
		}
		if err == nil {
			err = json.NewEncoder(out).Encode(map[string]string{"key": raw, "sha256": digest})
		}
	case len(args) == 3 && (args[0] == "backup" || args[0] == "restore"):
		err = team.Snapshot(args[1], args[2])
	case len(args) == 2 && args[0] == "rollback":
		err = team.Migrate(args[1], 1)
	case len(args) == 2 && args[0] == "migrate":
		err = team.Migrate(args[1], 2)
	default:
		fmt.Fprintln(stderr, usage)
		return exitError
	}
	if err != nil {
		fmt.Fprintln(stderr, "kvgate team:", err)
		return exitError
	}
	return exitPass
}
