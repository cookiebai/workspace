package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreatedDirectoryCanContainFiles(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "runtime")
	if err := CreateDirNX(directory); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "ack.json"), []byte("{}"), 0600); err != nil {
		t.Fatal("created directory cannot be traversed", err)
	}
	if err := CreateDirNX(directory); err != nil {
		t.Fatal("existing directory rejected", err)
	}
}
