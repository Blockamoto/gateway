package main

// Checked on-demand Bitcoin knowledge preserves the browse path's existing
// sources without implying a retained raw or locator prefix. Persistent negative
// evidence still requires the independent owned scan/attestation contract.
func recipeChainEvidenceCheckedDemandBinding080() recipeSourceLookup {
	d := recipeSourceLookup{Name: "chain_evidence", Source: recipeChainEvidenceSource, Provider: "checked-demand", Key: "chain_evidence_key", Type: "chain_evidence"}
	d.Revision = indexDigest(struct{ Profile, Source, Provider, Key, Type string }{recipeChainEvidenceProfile, d.Source, d.Provider, d.Key, d.Type})
	d.SemanticHash = indexDigest(struct {
		Revision, Network, Authority string
		Verifier                     int
	}{d.Revision, "bitcoin-mainnet", "owned-selected-demand-paged-transaction-spend-knowledge-v1", blockVerifierVersion})
	return d
}
