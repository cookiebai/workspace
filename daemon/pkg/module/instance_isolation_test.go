package module

import (
	"NodeDaemon/config"
	"NodeDaemon/model"
	"fmt"
	"testing"
)

func TestManagementNetworkShardsAndLegacyDefault(t *testing.T) {
	old := config.GlobalConfig.App
	defer func() { config.GlobalConfig.App = old }()
	config.GlobalConfig.App.ContainerNetworks = nil
	if containerNetwork(&model.Instance{}) != "bridge" {
		t.Fatal("legacy default changed")
	}
	config.GlobalConfig.App.ContainerNetworks = []string{"a", "b", "c", "d"}
	counts := map[string]int{}
	for orbit := 0; orbit < 40; orbit++ {
		for sat := 0; sat < 30; sat++ {
			i := &model.Instance{Extra: map[string]string{"OrbitIndex": fmt.Sprint(orbit)}}
			counts[string(containerNetwork(i))]++
		}
	}
	for _, network := range config.GlobalConfig.App.ContainerNetworks {
		if counts[network] != 300 {
			t.Fatal(counts)
		}
	}
}
