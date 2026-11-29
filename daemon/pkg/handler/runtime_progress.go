package handler

import (
	"encoding/json"
	"os"
)

// Runtime progress is sampled once by the deployment worker. Serving the normal
// overview page must not inspect all 1200 Docker containers on every request.
type runtimeProgress struct {
	Time              float64 `json:"time"`
	Created           int     `json:"created"`
	RunningSatellites int     `json:"running_satellites"`
	RunningGrounds    int     `json:"running_grounds"`
}

func readRuntimeProgress(path string) *runtimeProgress {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var progress runtimeProgress
	if json.Unmarshal(data, &progress) != nil || progress.Time <= 0 {
		return nil
	}
	return &progress
}
