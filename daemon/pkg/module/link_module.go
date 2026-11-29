package module

import (
	"NodeDaemon/config"
	"NodeDaemon/model"
	"NodeDaemon/pkg/link"
	"NodeDaemon/share/key"
	"NodeDaemon/share/signal"
	"NodeDaemon/utils"
	"context"
	"fmt"

	"sync"
	"time"

	"github.com/sirupsen/logrus"
	clientv3 "go.etcd.io/etcd/client/v3"
)

var LinkParallelLimitChan chan uint8
var linkCreateMu sync.Mutex
var lastLinkCreate time.Time
var linkEnableMu sync.Mutex
var lastLinkEnable time.Time

func paceLinkEnable() {
	interval := time.Duration(config.GlobalConfig.App.LinkCreateIntervalMS) * time.Millisecond
	if interval <= 0 {
		return
	}
	linkEnableMu.Lock()
	defer linkEnableMu.Unlock()
	if wait := time.Until(lastLinkEnable.Add(interval)); wait > 0 {
		time.Sleep(wait)
	}
	lastLinkEnable = time.Now()
}

func createLinkBounded(link model.Link) error {
	interval := time.Duration(config.GlobalConfig.App.LinkCreateIntervalMS) * time.Millisecond
	if interval <= 0 {
		return link.Create()
	}
	linkCreateMu.Lock()
	defer linkCreateMu.Unlock()
	if wait := time.Until(lastLinkCreate.Add(interval)); wait > 0 {
		time.Sleep(wait)
	}
	lastLinkCreate = time.Now()
	return link.Create()
}

func UpdateLinkState(newLink model.Link, oldLink model.Link) error {

	var err error
	isEnable := oldLink.IsEnabled() || newLink.IsEnabled()
	isCreated := oldLink.IsCreated() || newLink.IsCreated()

	shouldEnable := newLink.GetLinkBasePtr().Enable
	shouldCreate := newLink.GetLinkID() != ""

	if isCreated != shouldCreate {
		if shouldCreate {
			err = createLinkBounded(newLink)
		} else {
			LinkParallelLimitChan <- 1
			defer func() {
				<-LinkParallelLimitChan
			}()
			err = oldLink.Disable()
			if err != nil {
				logrus.Errorf("update create state error: disable link error:%s", err.Error())
			}
			err = oldLink.Destroy()
			if err != nil {
				return fmt.Errorf("update create state error: %s", err.Error())
			}
			return nil
		}
	}

	if err != nil {
		return fmt.Errorf("update create state error: %s", err.Error())
	}

	if shouldEnable != isEnable {
		if shouldEnable {
			LinkParallelLimitChan <- 1
			paceLinkEnable()
			err = newLink.Enable()
			<-LinkParallelLimitChan
		} else {
			err = newLink.Disable()
		}
	}
	if err != nil {
		return fmt.Errorf("update running state error: %s", err.Error())
	}
	return nil

}

type LinkModule struct {
	Base
}

func linkDaemonFunc(sigChan chan int, errChan chan error) {

	ctx, cancel := context.WithCancel(context.Background())
	watchChan := utils.EtcdClient.Watch(
		ctx,
		key.NodeLinkListKeySelf,
		clientv3.WithPrefix(),
		clientv3.WithPrevKV(),
	)
	for {

		select {
		case sig := <-sigChan:
			if sig == signal.STOP_SIGNAL {
				cancel()
				return
			}
		case res := <-watchChan:
			for _, v := range res.Events {
				go func(v *clientv3.Event) {
					etcdKey := ""
					oldLink, _ := link.ParseLinkFromBase(model.LinkBase{})
					newLink, _ := link.ParseLinkFromBase(model.LinkBase{})
					var err error
					if v.PrevKv != nil && len(v.PrevKv.Value) > 0 {
						etcdKey = string(v.PrevKv.Key)
						oldLink, err = link.ParseLinkFromBytes(v.PrevKv.Value)
						if err != nil {
							errMsg := fmt.Sprintf("Parse Link Info From %s Error: %s", string(v.Kv.Key), err.Error())
							logrus.Error(errMsg)
							return
						}
					}
					if v.Kv != nil && len(v.Kv.Value) > 0 {
						etcdKey = string(v.Kv.Key)
						newLink, err = link.ParseLinkFromBytes(v.Kv.Value)
						if err != nil {
							errMsg := fmt.Sprintf("Parse Link Info From %s Error: %s", string(v.Kv.Key), err.Error())
							logrus.Error(errMsg)
							return
						}
					}

					err = UpdateLinkState(newLink, oldLink)
					if err != nil {
						errMsg := fmt.Sprintf("Do Link State Change of %s Error: %s", etcdKey, err.Error())
						logrus.Error(errMsg)
					} else {
						logrus.Infof("Do Link State Change of %s Success", etcdKey)
					}
				}(v)

			}
		}
	}
}

func CreateLinkManagerModule() *LinkModule {
	parallel := config.GlobalConfig.App.LinkParallelNum
	if parallel <= 0 {
		parallel = config.GlobalConfig.App.ParallelNum * 8
	}
	if parallel < 1 {
		parallel = 1
	}
	LinkParallelLimitChan = make(chan uint8, parallel)
	return &LinkModule{
		Base{
			sigChan:    make(chan int),
			errChan:    make(chan error),
			running:    false,
			daemonFunc: linkDaemonFunc,
			wg:         new(sync.WaitGroup),
			ModuleName: "Link Manager Module",
		},
	}
}
