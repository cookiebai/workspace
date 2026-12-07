package frr

import (
	"encoding/json"
	"fmt"
	"github.com/sirupsen/logrus"
	"hash/fnv"
	"os"
	"path/filepath"
	"satellite/config"
	"satellite/model"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var CommandBatch = "ipv6 prefix-list OPENSN_CONNECTED seq 10 permit fd10::/16 le 128\n" +
	"ipv6 prefix-list OPENSN_CONNECTED seq 20 permit fd30::/16 le 128\n" +
	"route-map OPENSN_CONNECTED permit 10\n    match ipv6 address prefix-list OPENSN_CONNECTED\nexit\n" +
	"router ospf6\n    redistribute connected route-map OPENSN_CONNECTED\n    timers throttle spf 1000 2000 10000\n"
var CommandBatchPath = "/etc/frr/batch.txt"
var batchMu sync.Mutex
var lastNetworks []string
var batchApplied bool
var lastInterfaces []string
var writeConfig = WriteOspfConfig

// Staged mode is opt-in: prepare addresses and OSPF networks without adjacency churn.
var ActivationMarker = "/share/ospf-active"
var ReadyDirectory = "/share/ospf-ready"

// Router IDs are OSPF protocol identifiers, not business addresses.
func routerID() string {
	v, err := strconv.ParseUint(config.HostName, 16, 32)
	if err != nil || v == 0 {
		h := fnv.New32a()
		_, _ = h.Write([]byte(config.HostName))
		v = uint64(h.Sum32())
		if v == 0 {
			v = 1
		}
	}
	return fmt.Sprintf("%d.%d.%d.%d", v>>24, (v>>16)&255, (v>>8)&255, v&255)
}
func stagedPassive() bool {
	if os.Getenv("OPENSN_OSPF_STAGED_START") != "1" {
		return false
	}
	_, err := os.Stat(ActivationMarker)
	return err != nil
}

func InitConfigBatch(links []*model.LinkInfo) error {
	batchMu.Lock()
	defer batchMu.Unlock()
	unique := make(map[string]string)
	for _, link := range links {
		if link != nil {
			unique[link.Interface] = link.V6Addr
		}
	}
	interfaces := make([]string, 0, len(unique))
	networks := make([]string, 0, len(unique))
	for name, addr := range unique {
		interfaces = append(interfaces, name)
		networks = append(networks, addr)
	}
	sort.Strings(interfaces)
	sort.Strings(networks)
	if batchApplied && strings.Join(networks, "\n") == strings.Join(lastNetworks, "\n") && strings.Join(interfaces, "\n") == strings.Join(lastInterfaces, "\n") {
		return nil
	}
	passive := stagedPassive()
	var batch strings.Builder
	batch.WriteString(CommandBatch)
	fmt.Fprintf(&batch, "    ospf6 router-id %s\nexit\n", routerID())
	for _, old := range lastInterfaces {
		if _, ok := unique[old]; !ok {
			fmt.Fprintf(&batch, "interface %s\n    no ipv6 ospf6 area 0.0.0.0\nexit\n", old)
		}
	}
	for _, name := range interfaces {
		fmt.Fprintf(&batch, "interface %s\n    ipv6 ospf6 network point-to-point\n", name)
		if passive {
			batch.WriteString("    ipv6 ospf6 passive\n")
		} else {
			batch.WriteString("    no ipv6 ospf6 passive\n")
		}
		batch.WriteString("    ipv6 ospf6 area 0.0.0.0\nexit\n")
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
	lastInterfaces = interfaces
	batchApplied = true
	return nil
}
