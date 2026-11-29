package frr

import (
	"encoding/json"
	"fmt"
	"github.com/sirupsen/logrus"
	"os"
	"path/filepath"
	"satellite/config"
	"satellite/model"
	"sort"
	"strings"
	"sync"
	"time"
)

var CommandBatch = "router ospf\n    redistribute connected\n"
var CommandBatchPath = "/etc/frr/batch.txt"
var batchMu sync.Mutex
var lastNetworks []string
var batchApplied bool
var writeConfig = WriteOspfConfig

// Staged mode is opt-in: prepare addresses and OSPF networks without adjacency churn.
var ActivationMarker = "/share/ospf-active"
var ReadyDirectory = "/share/ospf-ready"

func stagedHeader() (string, bool) {
	if os.Getenv("OPENSN_OSPF_STAGED_START") != "1" {
		return CommandBatch, false
	}
	if _, err := os.Stat(ActivationMarker); err == nil {
		return CommandBatch + "    no passive-interface default\n", false
	}
	return CommandBatch + "    passive-interface default\n", true
}

func InitConfigBatch(links []*model.LinkInfo) error {
	batchMu.Lock()
	defer batchMu.Unlock()
	unique := make(map[string]bool)
	for _, link := range links {
		if link != nil {
			unique[link.V4Addr] = true
		}
	}
	networks := make([]string, 0, len(unique))
	for network := range unique {
		networks = append(networks, network)
	}
	sort.Strings(networks)
	if batchApplied && strings.Join(networks, "\n") == strings.Join(lastNetworks, "\n") {
		return nil
	}
	var batch strings.Builder
	header, passive := stagedHeader()
	batch.WriteString(header)
	for _, old := range lastNetworks {
		if !unique[old] {
			fmt.Fprintf(&batch, "    no network %s area 0.0.0.0\n", old)
		}
	}
	for _, network := range networks {
		fmt.Fprintf(&batch, "    network %s area 0.0.0.0\n", network)
	}
	file, err := os.CreateTemp(filepath.Dir(CommandBatchPath), ".opensn-batch-*")
	// Use the configured directory too, to support isolated tests and atomic rename.
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err = file.WriteString(batch.String()); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = os.Rename(path, CommandBatchPath); err != nil {
		return err
	}
	if err = writeConfig(CommandBatchPath); err != nil {
		return err
	}
	if os.Getenv("OPENSN_OSPF_STAGED_START") == "1" {
		ready, err := json.Marshal(struct {
			Node     string   `json:"node"`
			Networks []string `json:"networks"`
			Passive  bool     `json:"passive"`
			Time     int64    `json:"time"`
		}{config.HostName, networks, passive, time.Now().Unix()})
		if err != nil {
			return err
		}
		if err = os.MkdirAll(ReadyDirectory, 0755); err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(ReadyDirectory, config.HostName+".json"), ready, 0644); err != nil {
			return err
		}
	}
	logrus.Infof("Applied complete OSPF configuration: %d prefixes, staged passive=%t", len(networks), passive)
	lastNetworks = networks
	batchApplied = true
	return nil
}
