package ifconfig

import (
	"fmt"
	"ground/data"
	"ground/model"
	"hash/fnv"
	"os"
	"sort"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/vishvananda/netlink"
)

type readyLink struct {
	index   int
	address string
}
type reconciler struct {
	links       map[string]netlink.Link
	ready       map[string]readyLink
	setIP       func(string, string) error
	applyRoutes func([]*model.LinkInfo) error
}

func (r *reconciler) reconcile(info model.TopoInfo) error {
	names := make([]string, 0, len(info.LinkInfos))
	for name := range info.LinkInfos {
		names = append(names, name)
	}
	sort.Strings(names)
	complete := true
	var firstError error
	routes := make([]*model.LinkInfo, 0, len(names))
	for _, name := range names {
		desired := info.LinkInfos[name]
		if desired == nil {
			continue
		}
		link := r.links[name]
		if link == nil {
			delete(r.ready, name)
			complete = false
			continue
		}
		state := readyLink{link.Attrs().Index, desired.V4Addr}
		if r.ready[name] != state {
			if err := r.setIP(name, desired.V4Addr); err != nil {
				if firstError == nil {
					firstError = fmt.Errorf("configure %s: %w", name, err)
				}
				complete = false
				continue
			}
			r.ready[name] = state
			logrus.Infof("Configured interface %s with %s", name, desired.V4Addr)
		}
		if end := info.EndInfos[name]; end != nil && end.Type == "Satellite" {
			routes = append(routes, desired)
		}
	}
	// Publish one complete node configuration after all expected interfaces exist.
	if complete && firstError == nil {
		return r.applyRoutes(routes)
	}
	return firstError
}

func InitInterfaceWatcher() { go InterfaceWatcher() }

func InterfaceWatcher() {
	setIP := func(name, address string) error {
		if err := SetInterfaceIP(name, address); err != nil {
			return err
		}
		link, err := netlink.LinkByName(name)
		if err != nil {
			return err
		}
		return ReplaceDefaultRoute(link.Attrs().Index, address)
	}
	r := &reconciler{links: make(map[string]netlink.Link), ready: make(map[string]readyLink), setIP: setIP, applyRoutes: func([]*model.LinkInfo) error { return nil }}
	runWatcher(nil, r)
}

func runWatcher(done <-chan struct{}, r *reconciler) {
	hash := fnv.New32a()
	host, _ := os.Hostname()
	_, _ = hash.Write([]byte(host))
	// Stagger slow reconciliation across nodes; events handle normal changes.
	periodic := time.NewTicker(60*time.Second + time.Duration(hash.Sum32()%15000)*time.Millisecond)
	defer periodic.Stop()
	timer := time.NewTimer(0)
	defer timer.Stop()
	var updates chan netlink.LinkUpdate
	var subscriptionDone chan struct{}
	failures := make(chan error, 1)
	subscribed := false
	rescan := true
	dirty := true
	backoff := time.Second
	retrying := false
	schedule := func(delay time.Duration) {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(delay)
	}
	cancelSubscription := func() {
		if subscriptionDone != nil {
			close(subscriptionDone)
			subscriptionDone = nil
		}
		updates = nil
		subscribed = false
	}
	defer cancelSubscription()
	for {
		select {
		case <-done:
			return
		case update, ok := <-updates:
			if !ok {
				cancelSubscription()
				rescan = true
				dirty = true
				if !retrying {
					schedule(backoff)
					retrying = true
				}
				continue
			}
			name := update.Link.Attrs().Name
			if update.Header.Type == syscall.RTM_DELLINK {
				delete(r.links, name)
				delete(r.ready, name)
			} else {
				r.links[name] = update.Link
			}
			if !dirty && !retrying {
				schedule(150 * time.Millisecond)
			}
			dirty = true
		case <-data.Changes:
			if !dirty && !retrying {
				schedule(150 * time.Millisecond)
			}
			dirty = true
		case err := <-failures:
			logrus.WithError(err).Warn("Interface subscription lost; reconnecting with backoff")
			cancelSubscription()
			rescan = true
			dirty = true
			if !retrying {
				schedule(backoff)
				retrying = true
			}
		case <-periodic.C:
			rescan = true
			if !dirty && !retrying {
				schedule(0)
			}
			dirty = true
		case <-timer.C:
			var err error
			if !subscribed {
				updates = make(chan netlink.LinkUpdate, 128)
				subscriptionDone = make(chan struct{})
				err = netlink.LinkSubscribeWithOptions(updates, subscriptionDone, netlink.LinkSubscribeOptions{ErrorCallback: func(err error) {
					select {
					case failures <- err:
					default:
					}
				}})
				if err != nil {
					cancelSubscription()
				} else {
					subscribed = true
					rescan = true
				}
			}
			if err == nil && rescan {
				var handle *netlink.Handle
				handle, err = netlink.NewHandle(syscall.NETLINK_ROUTE)
				if err == nil {
					err = handle.SetSocketTimeout(3 * time.Second)
					if err == nil {
						var links []netlink.Link
						links, err = handle.LinkList()
						if err == nil {
							r.links = make(map[string]netlink.Link, len(links))
							for _, link := range links {
								r.links[link.Attrs().Name] = link
							}
							rescan = false
						}
					}
					handle.Delete()
				}
			}
			if err == nil {
				err = r.reconcile(data.Snapshot())
			}
			if err != nil {
				logrus.WithError(err).Warn("Interface reconciliation failed; backing off")
				schedule(backoff)
				retrying = true
				if backoff < 30*time.Second {
					backoff *= 2
					if backoff > 30*time.Second {
						backoff = 30 * time.Second
					}
				}
			} else {
				dirty = false
				retrying = false
				backoff = time.Second
			}
		}
	}
}
