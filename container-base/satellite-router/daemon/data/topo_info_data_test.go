package data

import (
	"satellite/model"
	"sync"
	"testing"
)

func TestPublicationCopiesInputAndConcurrentSnapshots(t *testing.T) {
	info := model.TopoInfo{LinkInfos: map[string]*model.LinkInfo{"a": {V6Addr: "fd10:1::1/64"}}}
	StoreTopoInfo(info)
	info.LinkInfos["a"].V6Addr = "changed"
	if Snapshot().LinkInfos["a"].V6Addr != "fd10:1::1/64" {
		t.Fatal("published map aliases input")
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				StoreTopoInfo(info)
				_ = Snapshot().LinkInfos["a"].V6Addr
			}
		}()
	}
	wg.Wait()
}
