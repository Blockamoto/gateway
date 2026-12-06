package main

// Explicit offline staging. Never construct an app on the old profile: even
// opening its header service can repair an append or create Genesis.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"./internal/updateapply"
)

const migration079Version = "gateway-079-stage-v3"
const migration079Recipe = `blocks
ingredient txid
collect transaction_ids
ingredient prev_txid
collect previous_ids
ingredient prev_vout
collect previous_outputs
ingredient value_sats
collect amounts
ingredient script_pubkey
collect locking_scripts`
const migration079Receipt = "verified-079.json"

type migration079Evidence struct {
	HeaderCount                             int64
	HeaderSHA256, TipHash                   string
	BodyCount, BodyBytes, Transactions      int64
	Inputs, SpendReferences, Outputs        int64
	OrderedIOSHA256                         string
	BodyRanges, BodyGaps                    []bTrackRange
	BodiesSHA256, OrderedTransactionsSHA256 string
}
type migration079Manifest struct {
	Format, Network, Genesis, SourceFormat, Source, Stage string
	Evidence                                              migration079Evidence
	InventoryOnly                                         []string
	Legacy                                                *migration079Inventory `json:",omitempty"`
	Projection                                            *bTrackEntry
	Checksum                                              string
}

func (m migration079Manifest) digest() string { m.Checksum = ""; return indexDigest(m) }
func migration079Path(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", fmt.Errorf("an explicit local path is required")
	}
	p, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if filepath.Dir(p) == p || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "\\\\") {
		return "", fmt.Errorf("choose a local folder below the filesystem root")
	}
	return p, updateapply.CheckPath(p)
}
func migration079Within(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func migration079Headers(root string) ([]byte, error) {
	file := filepath.Join(root, "headers", "headers.bin")
	if _, err := os.Lstat(headerAppendMarkerPath051(file)); !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("pending or inaccessible header append. Finish recovery in the original version")
	}
	data, err := recipeStoreReadBounded(file, 160<<20)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data)%80 != 0 || hex.EncodeToString(data[:80]) != genesisHeaderHex {
		return nil, fmt.Errorf("expected complete mainnet headers from Genesis")
	}
	read := func(h int64) ([]byte, error) {
		if h < 0 || h >= int64(len(data))/80 {
			return nil, fmt.Errorf("header out of range")
		}
		return data[80*h : 80*h+80], nil
	}
	for h := int64(0); h < int64(len(data))/80; h++ {
		header, _ := read(h)
		if err := verifyConnectedHeaderWithReader(read, h, header); err != nil {
			return nil, fmt.Errorf("header %d: %w", h, err)
		}
	}
	return data, nil
}
func migration079List(root string) ([]string, error) {
	dir := filepath.Join(root, "indexes")
	if err := updateapply.CheckPath(dir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var skipped []string
	for _, entry := range entries {
		if entry.Name() != "blocks" {
			skipped = append(skipped, filepath.Join("indexes", entry.Name()))
			continue
		}
		blocks := filepath.Join(dir, "blocks")
		if err := updateapply.CheckPath(blocks); err != nil {
			return nil, err
		}
		sub, err := os.ReadDir(blocks)
		if err != nil {
			return nil, err
		}
		for _, child := range sub {
			if child.Name() != "segments-v3" {
				skipped = append(skipped, filepath.Join("indexes", "blocks", child.Name()))
			}
		}
	}
	return skipped, nil
}

// Walk each fixed-width height shard, independent of the Timeline's bounded
// display inventory. Empty and logically pruned slots remain explicit gaps.
func migration079Scan(root string, headers []byte, visit func(blockView) error) (migration079Evidence, error) {
	var result migration079Evidence
	result.HeaderCount = int64(len(headers)) / 80
	result.HeaderSHA256 = recipeStoreHash(headers)
	tip := hash256(headers[len(headers)-80:])
	result.TipHash = reverseHex(tip[:])
	bodies, transactions, links := sha256.New(), sha256.New(), sha256.New()
	dir := rawSegmentDir(root)
	if err := updateapply.CheckPath(dir); err != nil {
		return result, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	ctx := context.Background()
	prunes, err := readRawSegmentPrunes(ctx, root)
	if err != nil {
		return result, err
	}
	pruned := map[rawSegmentLocation]bool{}
	for _, loc := range prunes.Locations {
		pruned[loc] = true
	}
	next := int64(0)
	for _, file := range entries {
		name := file.Name()
		if !strings.HasPrefix(name, "catalog") {
			continue
		}
		var shard uint32
		if _, err := fmt.Sscanf(name, "catalog%08d.dat", &shard); err != nil || name != fmt.Sprintf("catalog%08d.dat", shard) {
			return result, fmt.Errorf("unsupported raw catalogue %q", name)
		}
		data, err := recipeStoreReadBounded(filepath.Join(dir, name), rawSegmentMapRows*rawSegmentMapBytes)
		if err != nil || len(data)%rawSegmentMapBytes != 0 {
			return result, fmt.Errorf("unreadable or truncated catalogue %q", name)
		}
		for i := 0; i < len(data); i += rawSegmentMapBytes {
			raw := data[i : i+rawSegmentMapBytes]
			if bytes.Equal(raw, make([]byte, rawSegmentMapBytes)) {
				continue
			}
			row, ok := decodeRawBodyCatalog(raw)
			h := int64(shard)*rawSegmentMapRows + int64(i/rawSegmentMapBytes)
			if !ok || row.Height != h {
				return result, fmt.Errorf("invalid GWC3 catalogue slot %d", h)
			}
			if pruned[row.Location] {
				continue
			}
			if h >= result.HeaderCount {
				return result, fmt.Errorf("body %d has no local header", h)
			}
			header := headers[h*80 : h*80+80]
			hash := hash256(header)
			if row.Hash != reverseHex(hash[:]) {
				return result, fmt.Errorf("body %d is on another chain", h)
			}
			target := blockTarget{Height: h, HashDisplay: row.Hash, HashRaw: hash, ExpectedHeader: header, LocalHeader: true, ChainAuthority: "bod_headers"}
			receipt := &indexedRawBody{transactionCount: row.Count, Segment: &row.Location, Format: "gateway-segment-v3", SHA256: row.SHA256, Bytes: int(row.Bytes), Header: hex.EncodeToString(header)}
			_, block, err := readRawSegment(root, target, receipt)
			if err != nil || !integrityVerified(block) || !block.Verification.HeaderChainMatch {
				return result, fmt.Errorf("body %d failed verification: %v", h, err)
			}
			if visit != nil {
				if err := visit(block); err != nil {
					return result, fmt.Errorf("body %d: %w", h, err)
				}
			}
			fmt.Fprintf(bodies, "%d %s %s %d\n", h, row.Hash, row.SHA256, row.Count)
			for pos, tx := range block.Transactions {
				fmt.Fprintf(transactions, "%d %d %s\n", h, pos, tx.TxID)
				for n, in := range tx.Inputs {
					result.Inputs++
					if !in.Coinbase {
						result.SpendReferences++
					}
					id, vout := migration079Prev(in)
					fmt.Fprintf(links, "%d %d in %d %s %d\n", h, pos, n, id, vout)
				}
				for n, out := range tx.Outputs {
					result.Outputs++
					fmt.Fprintf(links, "%d %d out %d %d %s\n", h, pos, n, out.ValueSats, out.ScriptPubKey)
				}
			}
			result.BodyCount++
			result.BodyBytes += row.Bytes
			result.Transactions += int64(row.Count)
			if h > next {
				result.BodyGaps = append(result.BodyGaps, bTrackRange{Start: next, End: h - 1})
			}
			if h != next || len(result.BodyRanges) == 0 {
				result.BodyRanges = append(result.BodyRanges, bTrackRange{Start: h, End: h})
			} else {
				result.BodyRanges[len(result.BodyRanges)-1].End = h
			}
			next = h + 1
		}
	}
	if next < result.HeaderCount {
		result.BodyGaps = append(result.BodyGaps, bTrackRange{Start: next, End: result.HeaderCount - 1})
	}
	result.OrderedIOSHA256 = hex.EncodeToString(links.Sum(nil))
	result.BodiesSHA256 = hex.EncodeToString(bodies.Sum(nil))
	result.OrderedTransactionsSHA256 = hex.EncodeToString(transactions.Sum(nil))
	return result, nil
}

// The block view omits the special null prevout of a coinbase input.
// Store its exact wire values without treating it as a spend.
func migration079Prev(in inputView) (string, uint32) {
	if in.Coinbase {
		return strings.Repeat("0", 64), ^uint32(0)
	}
	return in.PrevTxID, in.PrevVout
}

func migration079CheckRows(e bTrackEntry, block blockView, result bTrackResult) error {
	fields, err := bTXIOSources(e)
	if err != nil {
		return err
	}
	txs, err := bTXIORows(context.Background(), result, fields)
	if err != nil {
		return err
	}
	if len(txs) != len(block.Transactions) {
		return fmt.Errorf("staged transaction count differs")
	}
	nrows := len(txs)
	for i, tx := range block.Transactions {
		saved := txs[i]
		if result.Transactions[i].ID != tx.TxID || len(saved.Inputs) != len(tx.Inputs) || len(saved.Outputs) != len(tx.Outputs) {
			return fmt.Errorf("staged transaction %d differs", i)
		}
		nrows += 2 * (len(tx.Inputs) + len(tx.Outputs))
		for n, in := range tx.Inputs {
			id, vout := migration079Prev(in)
			if v := saved.Inputs[n]; v.ID != id || v.N == nil || *v.N != vout {
				return fmt.Errorf("staged transaction %d input %d differs", i, n)
			}
		}
		for n, out := range tx.Outputs {
			if v := saved.Outputs[n]; v.Amount == nil || *v.Amount != out.ValueSats || v.Script == nil || *v.Script != out.ScriptPubKey {
				return fmt.Errorf("staged transaction %d output %d differs", i, n)
			}
		}
	}
	if len(result.Rows) != nrows {
		return fmt.Errorf("staged column row count differs")
	}
	ids := 0
	for _, row := range result.Rows {
		if string(row.Fields["bottle"]) != "\"transaction_ids\"" {
			continue
		}
		if ids >= len(txs) || row.Tx == nil || *row.Tx != ids || row.Input != nil || row.Output != nil || row.Item != nil ||
			string(row.Fields["height"]) != strconv.FormatInt(block.Height, 10) || string(row.Fields["from_height"]) != strconv.FormatInt(block.Height, 10) ||
			string(row.Fields["block_hash"]) != strconv.Quote(block.Hash) || string(row.Fields["tx_index"]) != strconv.Itoa(ids) ||
			string(row.Fields["txid"]) != strconv.Quote(block.Transactions[ids].TxID) || string(row.Fields["value"]) != strconv.Quote(block.Transactions[ids].TxID) {
			return fmt.Errorf("staged transaction ID %d differs", ids)
		}
		ids++
	}
	if ids != len(txs) {
		return fmt.Errorf("staged transaction IDs incomplete")
	}
	return nil
}

func migration079Check(stage string, m migration079Manifest) error {
	root := filepath.Join(stage, "profile")
	if err := updateapply.CheckPath(root); err != nil {
		return err
	}
	if _, err := os.Lstat(indexChoiceFile(root)); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("external index paths are prohibited in staging")
	}
	headers, err := migration079Headers(root)
	if err != nil {
		return err
	}
	var store *bTrackStore
	if m.Projection != nil {
		e, err := readBTrackFile(root, m.Projection.ID, "")
		if err != nil || !reflect.DeepEqual(e, *m.Projection) || e.Recipe != migration079Recipe {
			return fmt.Errorf("staged recipe differs from manifest")
		}
		store, err = openBTrackStore(root, e.ID, e.Revision)
		if err != nil {
			return err
		}
	}
	evidence, err := migration079Scan(root, headers, func(block blockView) error {
		if store == nil {
			return fmt.Errorf("missing transaction projection")
		}
		raw, _, found, err := store.Read(context.Background(), block.Height, block.Hash)
		var result bTrackResult
		if err != nil || !found || json.Unmarshal(raw, &result) != nil || result.Height != block.Height || result.Hash != block.Hash || result.Index != store.trackID || result.Revision != store.revision || !reflect.DeepEqual(result.Schema, m.Projection.Schema) {
			return fmt.Errorf("staged transaction projection is missing or damaged")
		}
		return migration079CheckRows(*m.Projection, block, result)
	})
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(evidence, m.Evidence) {
		return fmt.Errorf("staged bytes, coverage or ordered transactions differ from source")
	}
	return nil
}

func runMigration079(args []string, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("use migrate-079 inventory|stage|verify|compare|rollback")
	}
	flags := flag.NewFlagSet("migrate-079", flag.ContinueOnError)
	sourceArg := flags.String("source", "", "read-only 0.7.9 data directory")
	stageArg := flags.String("stage", "", "isolated migration directory")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	action := args[0]
	var source, stage string
	var err error
	switch action {
	case "inventory":
		if *stageArg != "" {
			return fmt.Errorf("inventory does not write a stage")
		}
	case "stage", "verify", "compare", "rollback":
		stage, err = migration079Path(*stageArg)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown migration action")
	}
	if action != "rollback" {
		source, err = migration079Path(*sourceArg)
		if err != nil {
			return err
		}
		if stage != "" && (migration079Within(source, stage) || migration079Within(stage, source)) {
			return fmt.Errorf("source and stage must be separate directories")
		}
	} else if *sourceArg != "" {
		return fmt.Errorf("rollback accepts only -stage")
	}
	manifestPath := filepath.Join(stage, migration079Receipt)
	var m migration079Manifest
	verifying := action == "verify" || action == "compare"
	if verifying || action == "rollback" {
		raw, err := recipeStoreReadBounded(manifestPath, 128<<20)
		if err != nil {
			return err
		}
		if json.Unmarshal(raw, &m) != nil {
			return fmt.Errorf("invalid staging receipt")
		}
		supported := m.Format == migration079Version && m.Legacy != nil || m.Format == "gateway-079-stage-v2" && m.Legacy == nil
		if !supported || m.Stage != stage || m.Network != "mainnet" || m.Genesis != genesisHashDisplay || m.Checksum != m.digest() {
			return fmt.Errorf("invalid staging receipt")
		}
		if action == "rollback" {
			// Only withdraw the verification receipt. Never move, delete or open a
			// profile, even if a previously staged copy was subsequently used.
			dest := filepath.Join(stage, "retired-079.json")
			if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("retirement receipt already exists or is inaccessible")
			}
			if err := os.Rename(manifestPath, dest); err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(map[string]string{"retired": dest, "profile": "unchanged"})
		}
		if m.Source != source {
			return fmt.Errorf("source differs from staged identity")
		}
	}
	headers, err := migration079Headers(source)
	if err != nil {
		return err
	}
	skipped, err := migration079List(source)
	if err != nil {
		return err
	}
	var legacy *migration079Inventory
	if !verifying || m.Legacy != nil {
		legacy, err = migration079Inspect(source, headers)
		if err != nil {
			return err
		}
	}
	if verifying {
		current, err := migration079Scan(source, headers, nil)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(m.Evidence, current) || !reflect.DeepEqual(m.InventoryOnly, skipped) || !reflect.DeepEqual(m.Legacy, legacy) {
			return fmt.Errorf("source differs from staged inventory")
		}
		if err := migration079Check(stage, m); err != nil {
			return err
		}
		if action == "compare" {
			report, err := migration079Compare(m, headers)
			if err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(report)
		}
		return json.NewEncoder(out).Encode(m)
	}
	m = migration079Manifest{Format: migration079Version, Network: "mainnet", Genesis: genesisHashDisplay, SourceFormat: "0.7.9 mainnet headers and GWRAW3/GWC3 height catalogue", Source: source, Stage: stage, InventoryOnly: skipped, Legacy: legacy}
	if action == "inventory" {
		m.Evidence, err = migration079Scan(source, headers, nil)
		if err != nil {
			return err
		}
		m.Checksum = m.digest()
		return json.NewEncoder(out).Encode(m)
	}
	if err = os.Mkdir(stage, 0700); err != nil {
		return fmt.Errorf("stage requires a new directory: %w", err)
	}
	root := filepath.Join(stage, "profile")
	if err = os.MkdirAll(filepath.Join(root, "headers"), 0700); err != nil {
		return err
	}
	headerFile := filepath.Join(root, "headers", "headers.bin")
	if err = atomicWriteBytes(headerFile, headers); err != nil {
		return err
	}
	a := &app{dataDir: root, headersPath: headerFile, settings: appSettings{NetworkDisabled: true, CoreDisabled: true, CoreMountDisabled: true}}
	ctx := context.Background()
	var store *bTrackStore
	var stop func()
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	m.Evidence, err = migration079Scan(source, headers, func(block blockView) error {
		if store == nil {
			stop = a.registerBRecipeRoutes(http.NewServeMux())
			entry, err := a.saveBTrack(ctx, bTrackEntry{ID: "imported-links-079", Title: "Imported transaction links and outputs", Recipe: migration079Recipe}, "")
			if err != nil {
				return err
			}
			m.Projection = &entry
			store, err = openBTrackStore(root, entry.ID, entry.Revision)
			if err != nil {
				return err
			}
		}
		if _, err := retainVerifiedRawBlock(ctx, root, block, nil); err != nil {
			return err
		}
		raw, err := a.evaluateBTrack(ctx, *m.Projection, block)
		if err != nil {
			return err
		}
		_, err = store.Publish(ctx, block.Height, block.Hash, raw, func(publish func() error) error {
			current, err := readHeaderAt(headerFile, block.Height)
			if err != nil {
				return err
			}
			hash := hash256(current)
			if reverseHex(hash[:]) != block.Hash {
				return fmt.Errorf("staged anchor changed")
			}
			return publish()
		})
		return err
	})
	if err != nil {
		return err
	}
	if stop != nil {
		stop()
		stop = nil
	}
	if err = migration079Check(stage, m); err != nil {
		return err
	}
	// Re-open the original after the last target read. No interrupted or
	// changing source receives a completed receipt.
	headers, err = migration079Headers(source)
	if err != nil {
		return err
	}
	again, err := migration079Scan(source, headers, nil)
	if err != nil {
		return err
	}
	againLegacy, err := migration079Inspect(source, headers)
	if err != nil {
		return err
	}
	againList, err := migration079List(source)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(m.Evidence, again) || !reflect.DeepEqual(againLegacy, m.Legacy) || !reflect.DeepEqual(againList, skipped) {
		return fmt.Errorf("source changed during import")
	}
	m.Checksum = m.digest()
	if err = atomicWriteJSON(manifestPath, m); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(m)
}
