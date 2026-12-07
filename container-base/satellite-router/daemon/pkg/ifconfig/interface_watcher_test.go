package ifconfig

import (
	"errors"
	"github.com/vishvananda/netlink"
	"satellite/model"
	"testing"
)

func TestReconcileMissingThenCompleteAndRecreated(t *testing.T) {
	addresses := 0
	batches := 0
	batchSize := 0
	r := &reconciler{links: map[string]netlink.Link{}, ready: map[string]readyLink{}, setIP: func(string, string) error { addresses++; return nil }, applyRoutes: func(links []*model.LinkInfo) error { batches++; batchSize = len(links); return nil }}
	info := model.TopoInfo{LinkInfos: map[string]*model.LinkInfo{"a": {V6Addr: "fd10:1::1/64"}, "b": {V6Addr: "fd10:2::1/64"}}, EndInfos: map[string]*model.EndInfo{"a": {Type: "Satellite"}, "b": {Type: "Satellite"}}}
	r.links["a"] = &netlink.Dummy{LinkAttrs: netlink.LinkAttrs{Name: "a", Index: 1}}
	if err := r.reconcile(info); err != nil {
		t.Fatal(err)
	}
	if addresses != 1 || batches != 0 {
		t.Fatal("partial configuration was published", addresses, batches)
	}
	r.links["b"] = &netlink.Dummy{LinkAttrs: netlink.LinkAttrs{Name: "b", Index: 2}}
	if err := r.reconcile(info); err != nil {
		t.Fatal(err)
	}
	if addresses != 2 || batches != 1 || batchSize != 2 {
		t.Fatal("expected one full batch", addresses, batches, batchSize)
	}
	if err := r.reconcile(info); err != nil {
		t.Fatal(err)
	}
	if addresses != 2 {
		t.Fatal("unchanged interfaces reconfigured")
	}
	r.links["a"] = &netlink.Dummy{LinkAttrs: netlink.LinkAttrs{Name: "a", Index: 3}}
	if err := r.reconcile(info); err != nil {
		t.Fatal(err)
	}
	if addresses != 3 {
		t.Fatal("recreated interface not configured")
	}
}
func TestReconcilePropagatesFailuresAndRetries(t *testing.T) {
	fail := true
	batches := 0
	failRoute := true
	r := &reconciler{links: map[string]netlink.Link{"a": &netlink.Dummy{LinkAttrs: netlink.LinkAttrs{Name: "a", Index: 1}}}, ready: map[string]readyLink{}, setIP: func(string, string) error {
		if fail {
			return errors.New("address failed")
		}
		return nil
	}, applyRoutes: func([]*model.LinkInfo) error {
		batches++
		if failRoute {
			return errors.New("route failed")
		}
		return nil
	}}
	info := model.TopoInfo{LinkInfos: map[string]*model.LinkInfo{"a": {V6Addr: "fd10:1::1/64"}}, EndInfos: map[string]*model.EndInfo{"a": {Type: "Satellite"}}}
	if r.reconcile(info) == nil || len(r.ready) != 0 || batches != 0 {
		t.Fatal("address failure swallowed")
	}
	fail = false
	if r.reconcile(info) == nil || batches != 1 {
		t.Fatal("route failure swallowed")
	}
	failRoute = false
	if err := r.reconcile(info); err != nil || batches != 2 {
		t.Fatal("route retry failed", err)
	}
}
