package main

import (
	"context"
	"fmt"
	"os"
	"testing"
)

func TestSetupRawTableSingleStore(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	target, err := a.blockHashTarget(1)
	if err != nil {
		t.Fatal(err)
	}
	post := func(epoch, hash string, code int) {
		w := indexInterfaceCall(h, "POST", "/api/v1/table/raw-track/retain", fmt.Sprintf(`{"height":1,"block_hash":%q,"epoch":%q}`, hash, epoch))
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	post("0", target.HashDisplay, 409)
	if err = a.saveSetupRetention(true, a.indexRunSnapshot().Revision); err != nil {
		t.Fatal(err)
	}
	epoch := rawTrackFor(a.indexRunSnapshot()).Epoch
	post(epoch, genesisHashDisplay, 409)
	post(epoch, target.HashDisplay, 200)
	size := func() int64 {
		rec, e := rawSegmentReceiptAt(context.Background(), a.dataDir, target)
		if e != nil || rec == nil {
			t.Fatal(e)
		}
		info, e := os.Stat(rawSegmentPath(a.dataDir, rec.Segment.File))
		if e != nil {
			t.Fatal(e)
		}
		return info.Size()
	}
	first := size()
	post(epoch, target.HashDisplay, 200)
	body, where, e := a.bRetainedBlock(context.Background(), target)
	if e != nil || where != "gateway-raw-segment-v3" {
		t.Fatal(where, e)
	}
	if ok, err := a.rawProducerReceiptContext(context.Background(), body); err != nil || !ok {
		t.Fatal(err)
	}
	if size() != first || first != rawSegmentFrameBytes+215 {
		t.Fatal("unexpected repeated raw payload", first, size())
	}
	if a.indexRunSnapshot().Run != nil {
		t.Fatal("manual request started background delivery")
	}
}
