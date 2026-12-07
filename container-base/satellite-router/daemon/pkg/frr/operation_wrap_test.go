package frr

import (
	"errors"
	"os"
	"path/filepath"
	"satellite/model"
	"strings"
	"testing"
)

func TestBatchDeduplicatesSkipsRemovesAndRetries(t *testing.T) {
	t.Setenv("OPENSN_ISIS_STAGED_START", "0")
	oldPath, oldWrite, oldNetworks, oldApplied := CommandBatchPath, writeConfig, lastNetworks, batchApplied
	defer func() {
		CommandBatchPath = oldPath
		writeConfig = oldWrite
		lastNetworks = oldNetworks
		batchApplied = oldApplied
	}()
	CommandBatchPath = filepath.Join(t.TempDir(), "batch.txt")
	lastNetworks = nil
	batchApplied = false
	calls := 0
	fail := false
	writeConfig = func(string) error {
		calls++
		if fail {
			return errors.New("vtysh failure")
		}
		return nil
	}
	a := &model.LinkInfo{Interface: "a", V6Addr: "fd10:1::1/64"}
	b := &model.LinkInfo{Interface: "b", V6Addr: "fd10:2::1/64"}
	if err := InitConfigBatch([]*model.LinkInfo{b, a, a}); err != nil {
		t.Fatal(err)
	}
	if err := InitConfigBatch([]*model.LinkInfo{a, b}); err != nil || calls != 1 {
		t.Fatal("unchanged full batch not skipped", err, calls)
	}
	content, _ := os.ReadFile(CommandBatchPath)
	if strings.Count(string(content), "    ipv6 router isis OPENSN") != 2 {
		t.Fatal("not a complete deduplicated batch", string(content))
	}
	fail = true
	if InitConfigBatch([]*model.LinkInfo{b}) == nil {
		t.Fatal("failure swallowed")
	}
	fail = false
	if err := InitConfigBatch([]*model.LinkInfo{b}); err != nil || calls != 3 {
		t.Fatal("failed config not retried", err, calls)
	}
	content, _ = os.ReadFile(CommandBatchPath)
	if !strings.Contains(string(content), "no ipv6 router isis OPENSN") {
		t.Fatal("removed prefix retained", string(content))
	}
}

func TestStagedStartKeepsNetworksPassiveUntilActivation(t *testing.T) {
	oldPath, oldWrite, oldNetworks, oldApplied := CommandBatchPath, writeConfig, lastNetworks, batchApplied
	oldMarker, oldReady := ActivationMarker, ReadyDirectory
	defer func() {
		CommandBatchPath = oldPath
		writeConfig = oldWrite
		lastNetworks = oldNetworks
		batchApplied = oldApplied
		ActivationMarker = oldMarker
		ReadyDirectory = oldReady
	}()
	t.Setenv("OPENSN_ISIS_STAGED_START", "1")
	directory := t.TempDir()
	CommandBatchPath = filepath.Join(directory, "batch.txt")
	ActivationMarker = filepath.Join(directory, "active")
	ReadyDirectory = filepath.Join(directory, "ready")
	writeConfig = func(string) error { return nil }
	lastNetworks = nil
	batchApplied = false
	links := []*model.LinkInfo{{Interface: "a", V6Addr: "fd10:1::1/64"}}
	if err := InitConfigBatch(links); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(CommandBatchPath)
	if !strings.Contains(string(content), "    no ipv6 router isis OPENSN\n") || strings.Contains(string(content), "\n    ipv6 router isis OPENSN\n") {
		t.Fatal("staged config dropped networks or activated early", string(content))
	}
	entries, err := os.ReadDir(ReadyDirectory)
	if err != nil || len(entries) != 1 {
		t.Fatal("missing readiness acknowledgement", err)
	}
	if err := os.WriteFile(ActivationMarker, []byte("active"), 0644); err != nil {
		t.Fatal(err)
	}
	// A later configuration update must retain the controller's activated mode.
	if err := InitConfigBatch([]*model.LinkInfo{{Interface: "b", V6Addr: "fd10:2::1/64"}}); err != nil {
		t.Fatal(err)
	}
	content, _ = os.ReadFile(CommandBatchPath)
	if !strings.Contains(string(content), "    ipv6 router isis OPENSN\n") {
		t.Fatal("configuration update restored passive mode", string(content))
	}
}
