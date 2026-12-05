package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

func navigationPeer(t *testing.T) (*app, []byte, <-chan error) {
	t.Helper()
	a, session, peer := sessionRepairRaw(t)
	one := mainnetBlockOne(t)
	hashOnlyWorkbench(t, a, testGenesisBlockPayload(t), one)
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	if err := peer.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() {
		msg, err := readMessage(peer)
		if err == nil && (msg.command != "getdata" || !bytes.Equal(msg.payload, sessionRepairBlockRequest(one))) {
			err = fmt.Errorf("unexpected network request %s %x", msg.command, msg.payload)
		}
		if err == nil {
			err = writeMessage(peer, "block", one)
		}
		served <- err
	}()
	return a, one, served
}

func TestTimelineRawNavigationWithShippedHashesOnly(t *testing.T) {
	a, one, served := navigationPeer(t)
	if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err != nil {
		t.Fatal(err)
	}
	response := indexInterfaceCall(http.HandlerFunc(a.handleNavigate), "POST", "/api/v1/navigate", `{"address":"1.bitcoin"}`)
	if response.Code != 200 {
		t.Fatalf("%d %s", response.Code, response.Body)
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	var result struct{ Resource searchResponse }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	block := result.Resource.Block
	if block == nil || block.Height != 1 || block.VerificationState != shippedHashAuthority || block.Verification.HeaderChainMatch || block.Verification.ConsensusValidated {
		t.Fatalf("unexpected navigation evidence: %s", response.Body)
	}
	target, err := a.blockHashTarget(1)
	if err != nil {
		t.Fatal(err)
	}
	retained, storage, err := a.bRetainedBlock(context.Background(), target)
	if err != nil || storage != "gateway-raw-segment-v3" || !bytes.Equal(retained.verifiedRaw, one) {
		t.Fatalf("missing sparse Raw body: %s %v", storage, err)
	}
	// The viewport follows navigation with a hash lookup. It must be able to
	// reopen the verified segment even if the peer has already disconnected.
	a.settingsMu.Lock()
	a.settings.NetworkDisabled = true
	a.settingsMu.Unlock()
	response = indexInterfaceCall(http.HandlerFunc(a.handleIndexBlockMap), "GET", "/api/v1/index/block-map?block="+block.Hash, "")
	var viewport blockMapView
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &viewport) != nil || viewport.Height != 1 || viewport.Hash != block.Hash || viewport.Total != 1 || viewport.VerificationState != shippedHashAuthority || viewport.Verification.HeaderChainMatch {
		t.Fatalf("reopening Raw for viewport: %d %s", response.Code, response.Body)
	}
	if _, err := os.Stat(a.headersPath); !os.IsNotExist(err) {
		t.Fatal("navigation installed headers", err)
	}
}

func TestTemporaryBaseRequiresExactTargetAndReceipt(t *testing.T) {
	a := independentTestApp(t)
	raw := testGenesisBlockPayload(t)
	target, err := a.localBlockTarget(0)
	if err != nil {
		t.Fatal(err)
	}
	v, err := parseBlockAtTarget(target, raw, "test peer", false)
	if err != nil {
		t.Fatal(err)
	}
	a.tableBlockCache.remember(workbenchSourceBlock{view: v})
	if _, ok := a.tableBlockCache.temporaryBase(target); !ok {
		t.Fatal("verified body was not reusable")
	}
	wrongHeight, wrongHash, wrongHeader := target, target, target
	wrongHeight.Height++
	wrongHash.HashDisplay = reverseHex(make([]byte, 32))
	wrongHeader.ExpectedHeader = make([]byte, 80)
	for _, other := range []blockTarget{wrongHeight, wrongHash, wrongHeader} {
		if _, ok := a.tableBlockCache.temporaryBase(other); ok {
			t.Fatal("mismatched target accepted", other)
		}
	}
	v.verifiedRaw[len(v.verifiedRaw)-1] ^= 1
	if _, ok := a.tableBlockCache.temporaryBase(target); ok {
		t.Fatal("damaged receipt accepted")
	}
}

func TestTemporaryTableNavigationOffline(t *testing.T) {
	for _, first := range []string{"table", "explorer"} {
		t.Run(first, func(t *testing.T) {
			a, one, served := navigationPeer(t)
			target, err := a.blockHashTarget(1)
			if err != nil {
				t.Fatal(err)
			}
			nav := http.HandlerFunc(a.handleNavigate)
			table := http.HandlerFunc(a.handleTableBlock)
			if first == "table" {
				res := indexInterfaceCall(table, "POST", "/api/v1/table/block/fetch", `{"height":1}`)
				if res.Code != 200 {
					t.Fatal(res.Code, res.Body)
				}
			} else {
				res := indexInterfaceCall(nav, "POST", "/api/v1/navigate", `{"address":"1.bitcoin"}`)
				if res.Code != 200 {
					t.Fatal(res.Code, res.Body)
				}
			}
			if err := <-served; err != nil {
				t.Fatal(err)
			}
			a.settingsMu.Lock()
			a.settings.NetworkDisabled = true
			a.settingsMu.Unlock()
			res := indexInterfaceCall(table, "GET", "/api/v1/table/block?height=1&block_hash="+target.HashDisplay+"&view=outputs&tx_index=0", "")
			var page struct {
				State, Storage string
				Total          int
			}
			if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &page) != nil || page.State != "ready" || page.Storage != "temporary" || page.Total != 1 {
				t.Fatal(res.Code, res.Body)
			}
			res = indexInterfaceCall(nav, "POST", "/api/v1/navigate", `{"address":"0.1"}`)
			var result struct{ Resource searchResponse }
			if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &result) != nil || result.Resource.Tx == nil || result.Resource.Tx.BlockHash != target.HashDisplay || !result.Resource.Tx.TransactionVerified {
				t.Fatal(res.Code, res.Body)
			}
			res = indexInterfaceCall(nav, "POST", "/api/v1/navigate", `{"address":"1.bitcoin"}`)
			if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &result) != nil || result.Resource.Block == nil || result.Resource.Block.Hash != target.HashDisplay || result.Resource.Block.VerificationState != shippedHashAuthority {
				t.Fatal(res.Code, res.Body)
			}
			if _, storage, err := a.bRetainedBlock(context.Background(), target); storage != "" || err != nil {
				t.Fatal("unexpected retention with Raw off", storage, err)
			}
			if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err != nil {
				t.Fatal(err)
			}
			res = indexInterfaceCall(nav, "POST", "/api/v1/navigate", `{"address":"1.bitcoin"}`)
			v, storage, err := a.bRetainedBlock(context.Background(), target)
			if res.Code != 200 || err != nil || storage != "gateway-raw-segment-v3" || !bytes.Equal(v.verifiedRaw, one) {
				t.Fatal("offline Raw promotion", res.Code, storage, err)
			}
		})
	}
}
