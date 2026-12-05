package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
)

func TestAlchemyParserTrack(t *testing.T) {
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	ctx := context.Background()
	config := base64.RawURLEncoding.EncodeToString([]byte(`[{"name":"nonce_value","path":["nonce"],"type":"uint"}]`))
	recipe := "blocks\ningredient decoded_header\nparse json " + config + "\nfilter nonce_value eq 2083236893\ncollect header_record\nfield nonce_value\ncollect extracted"
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "alchemy-parse-test", Title: "Header parse", Recipe: recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := a.evaluateBTrack(ctx, e, blocks[0])
	if err != nil {
		t.Fatal(err)
	}
	var result bTrackResult
	if json.Unmarshal(payload, &result) != nil || len(result.Rows) != 2 || string(result.Rows[1].Fields["value"]) != "2083236893" {
		t.Fatalf("wrong parser projections: %s", payload)
	}
	var record string
	if json.Unmarshal(result.Rows[0].Fields["value"], &record) != nil || record != `{"_alchemy_reader":"json","nonce_value":2083236893}` {
		t.Fatalf("wrong parser record: %s", record)
	}
}
