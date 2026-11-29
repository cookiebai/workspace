package handler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeProgressKeepsActualCountsAndSampleTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	if readRuntimeProgress(path) != nil {
		t.Fatal("missing sample must be unknown")
	}
	for _, invalid := range []string{`{`, `{}`, `{"time":0}`} {
		os.WriteFile(path, []byte(invalid), 0600)
		if readRuntimeProgress(path) != nil {
			t.Fatal("invalid sample must not claim zero running nodes")
		}
	}
	os.WriteFile(path, []byte(`{"time":1234,"created":3,"running_satellites":1,"running_grounds":0,"nodes":[{"state":"created"}]}`), 0600)
	p := readRuntimeProgress(path)
	if p == nil || p.Time != 1234 || p.Created != 3 || p.RunningSatellites != 1 || p.RunningGrounds != 0 {
		t.Fatalf("incorrect actual sample: %+v", p)
	}
}
