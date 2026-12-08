package main

import (
	"context"
	"encoding/json"
	"os/exec"
	"time"
)

const spotifyControl = "/data/station1-spotify/control.sh"

type spotifyStatus struct {
	Session bool   `json:"session"`
	Package string `json:"package"`
	State   int    `json:"state"`
	Title   string `json:"title"`
	Artist  string `json:"artist"`
}

func spotifyCommand(action string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(
		context.Background(), 4*time.Second,
	)
	defer cancel()

	return exec.CommandContext(
		ctx,
		"/system/bin/sh",
		spotifyControl,
		action,
	).Output()
}

func getSpotifyStatus() (spotifyStatus, error) {
	var status spotifyStatus

	output, err := spotifyCommand("status")
	if err != nil {
		return status, err
	}

	err = json.Unmarshal(output, &status)
	return status, err
}

func pauseSpotifyForAnswer() func() {
	noop := func() {}

	status, err := getSpotifyStatus()
	if err != nil {
		logf("Spotify status failed: %v", err)
		return noop
	}

	if !status.Session ||
		status.Package != "com.spotify.tv.android" ||
		status.State != 3 {
		return noop
	}

	if _, err := spotifyCommand("pause"); err != nil {
		logf("Spotify pause failed: %v", err)
		return noop
	}

	logf("Spotify paused: %s - %s",
		status.Artist, status.Title)

	return func() {
		current, err := getSpotifyStatus()
		if err != nil {
			logf("Spotify restore status failed: %v", err)
			return
		}

		if !current.Session ||
			current.Package != status.Package ||
			current.State != 2 ||
			current.Title != status.Title ||
			current.Artist != status.Artist {
			logf("Spotify state changed; resume skipped")
			return
		}

		if _, err := spotifyCommand("resume"); err != nil {
			logf("Spotify resume failed: %v", err)
			return
		}

		logf("Spotify resumed")
	}
}
