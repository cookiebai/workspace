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
	"router isis OPENSN\n    is-type level-2-only\n    metric-style wide\n    spf-interval level-2 2\n    redistribute ipv6 connected level-2 route-map OPENSN_CONNECTED\n"
var CommandBatchPath = "/etc/frr/batch.txt"
var batchMu sync.Mutex
var lastNetworks []string
var batchApplied bool
var lastInterfaces []string
var writeConfig = WriteISISConfig

// Staged mode is opt-in: prepare addresses and IS-IS configuration without enabling adjacencies.
var ActivationMarker = "/share/isis-active"
var ReadyDirectory = "/share/isis-ready"

// NET contains the unique 32-bit instance ID in a six-byte IS-IS system ID.
func networkEntityTitle() string {
	v, err := strconv.ParseUint(config.HostName, 16, 32)
	if err != nil {
		h := fnv.New32a()
		_, _ = h.Write([]byte(config.HostName))
		v = uint64(h.Sum32())
		if v == 0 {
			v = 1
		}
	}
	return fmt.Sprintf("49.0001.0001.%04x.%04x.00", v>>16, v&65535)
}
func stagedPassive() bool {
	if os.Getenv("OPENSN_ISIS_STAGED_START") != "1" {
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
	fmt.Fprintf(&batch, "    net %s\nexit\n", networkEntityTitle())
	for _, old := range lastInterfaces {
		if _, ok := unique[old]; !ok {
			fmt.Fprintf(&batch, "interface %s\n    no ipv6 router isis OPENSN\nexit\n", old)
		}
	}
	for _, name := range interfaces {
		fmt.Fprintf(&batch, "interface %s\n", name)
		if passive {
			// Do not attach an IS-IS circuit before the controller installs every
			// temporary FIB gate. This is stronger than attaching then making passive.
			batch.WriteString("    no ipv6 router isis OPENSN\n")
		} else {
			batch.WriteString("    ipv6 router isis OPENSN\n    isis circuit-type level-2-only\n    isis network point-to-point\n    no isis passive\n")
		}
		batch.WriteString("exit\n")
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
	if os.Getenv("OPENSN_ISIS_STAGED_START") == "1" {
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
	logrus.Infof("Applied complete IS-IS configuration: %d prefixes, staged passive=%t", len(networks), passive)
	lastNetworks = networks
	lastInterfaces = interfaces
	batchApplied = true
	return nil
}
