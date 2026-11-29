package data

import (
	"encoding/json"
	"github.com/sirupsen/logrus"
	"os"
	"satellite/config"
	"satellite/model"
	"sync"
	"time"
)

var topoMu sync.RWMutex
var topoInfo model.TopoInfo

// Changes coalesces notifications. Snapshots are immutable after publication.
var Changes = make(chan struct{}, 1)

func StoreTopoInfo(info model.TopoInfo) {
	copyInfo := model.TopoInfo{InstanceID: info.InstanceID, LinkInfos: make(map[string]*model.LinkInfo), EndInfos: make(map[string]*model.EndInfo)}
	for name, link := range info.LinkInfos {
		if link != nil {
			v := *link
			copyInfo.LinkInfos[name] = &v
		}
	}
	for name, end := range info.EndInfos {
		if end != nil {
			v := *end
			copyInfo.EndInfos[name] = &v
		}
	}
	topoMu.Lock()
	topoInfo = copyInfo
	topoMu.Unlock()
	select {
	case Changes <- struct{}{}:
	default:
	}
}

// Snapshot must not be modified by the caller.
func Snapshot() model.TopoInfo { topoMu.RLock(); defer topoMu.RUnlock(); return topoInfo }

func InitTopoInfoData() {
	delay := time.Second
	for {
		content, err := os.ReadFile(config.TopoInfoPath)
		var info model.TopoInfo
		if err == nil {
			err = json.Unmarshal(content, &info)
		}
		if err == nil {
			StoreTopoInfo(info)
			return
		}
		logrus.WithError(err).Warn("Waiting for valid topology configuration")
		time.Sleep(delay)
		if delay < 8*time.Second {
			delay *= 2
		}
	}
}
