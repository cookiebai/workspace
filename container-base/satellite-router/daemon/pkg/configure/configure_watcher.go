package configure

import (
	"encoding/json"
	"github.com/sirupsen/logrus"
	"os"
	"satellite/data"
	"satellite/model"
	"time"
)

func parseConfigFile(path string) (model.TopoInfo, error) {
	var info model.TopoInfo
	content, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(content, &info)
	}
	return info, err
}

func InitConfigurationWatcher(path string) {
	go func() {
		var lastMod time.Time
		// File polling avoids broadcasting all 1200 file writes to every node.
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for ; ; <-ticker.C {
			stat, err := os.Stat(path)
			if err != nil || stat.ModTime().Equal(lastMod) {
				continue
			}
			info, err := parseConfigFile(path)
			if err != nil {
				logrus.WithError(err).Warn("Invalid topology update; retaining last valid configuration")
				continue
			}
			data.StoreTopoInfo(info)
			lastMod = stat.ModTime()
		}
	}()
}
