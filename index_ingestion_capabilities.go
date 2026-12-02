package main

func resolvedIngestionCapabilities(d indexRunDocument) []indexBrowsePolicy {
	req := indexRunEffectiveRequest(d)
	raw, _ := runSelection(req, "blocks")
	return []indexBrowsePolicy{
		{Index: "headers", Available: true, Capability: "chain_authority", Reason: "Selected headers are maintained by header synchronization."},
		{Index: blockHeightIndex, Available: true, Enabled: true, Capability: "ordered_block_hashes", Reason: "The list position supplies the block height. Shipped hashes and selected local headers report their provenance separately."},
		{Index: "blocks", Enabled: d.Configured && raw.Armed, Available: true, Capability: "sparse", Reason: "Retain verified bodies when Raw Blocks is armed."},
	}
}
