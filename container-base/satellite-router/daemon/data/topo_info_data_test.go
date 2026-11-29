package data

import (
	"satellite/model"
	"sync"
	"testing"
)

func TestPublicationCopiesInputAndConcurrentSnapshots(t *testing.T) {
	info := model.TopoInfo{LinkInfos: map[string]*model.LinkInfo{"a": {V4Addr: "10.0.0.1/30"}}}
	StoreTopoInfo(info)
	info.LinkInfos["a"].V4Addr = "changed"
	if Snapshot().LinkInfos["a"].V4Addr != "10.0.0.1/30" {
		t.Fatal("published map aliases input")
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				StoreTopoInfo(info)
				_ = Snapshot().LinkInfos["a"].V4Addr
			}
		}()
	}
	wg.Wait()
}
