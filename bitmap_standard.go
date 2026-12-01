package main

const bitmapStandardDistrictID = "bitmap-districts-standard-v1"
const bitmapStandardParcelID = "bitmap-parcels-standard-v1"

// Each replay policy owns a distinct store. Existing v3 receipts keep their
// original identity and remain available for inspection without migration.
const bitmapReplayParcelLegacyID = "bitmap-parcels-standard-v1-replay"
const bitmapReplayParcelID = "bitmap-parcels-standard-v1-replay-v4"

// Product Standard V1 is separate from internal serialization/evaluator
// versions. Existing checkpoint schema 1 and blocator receipt schema 2 remain
// unchanged; this is the third local immutable profile generation.
const bitmapStandardProfileSchema = "gateway-bitmap-standard-profile-v3"
const bitmapReplayParcelProfileSchema = "gateway-bitmap-standard-profile-v4"

func bitmapBlocatorProfileSchema(schema string) bool {
	return schema == bitmapCanonicalProfileSchema || schema == bitmapStandardProfileSchema || schema == bitmapReplayParcelProfileSchema
}

func bitmapStandardProfile(kind string) bitmapDevelopmentProfile {
	p := bitmapCanonicalV2Profile(kind)
	p.ID = "gateway-bitmap-" + kind + "-standard-v1"
	p.FingerprintSchema = bitmapStandardProfileSchema
	p.ImplementationVersion = "gateway-bitmap-blocator-recognition-v2"
	p.ImplementationLimits[0] = "A fresh Bitmap Standard V1 index begins at the Bitmap origin, Bitcoin block 792435. Resume accepts only its own authenticated checkpoint identity. Previous generations remain inspection-only and are never migrated or resumed automatically."
	if kind == "parcel" {
		p.DistrictProfileHash = bitmapProfileHash(bitmapStandardProfile("district"))
	}
	return p
}

// This is the frozen v3 profile, including its original fingerprint schema.
// Display and execution availability may change; these authenticated bytes may not.
func bitmapReplayParcelV3Profile() bitmapDevelopmentProfile {
	p := bitmapStandardProfile("parcel")
	p.ID = "gateway-bitmap-parcel-standard-v1-replay"
	p.ImplementationVersion = "gateway-bitmap-parcel-replay-v1"
	p.ParentPolicy = "tag3-selected-district-replayed-satpoint-v3"
	p.ImplementationLimits = []string{
		"This replay generation starts at block 792435 and never resumes or reinterprets an older Parcel checkpoint.",
		"Candidate order follows reveal block height, Bitcoin transaction position and transaction-wide inscription index. Missing evidence never becomes a completed empty block.",
		"Current ownership, inscription numbering and chain records are separate from Parcel validity.",
	}
	p.ImplementationLimits = append(p.ImplementationLimits,
		"Accepted parent relationships replay selected-chain witness and transaction block evidence. A no-spend rejection uses an installation-authenticated local scan attestation; independent replay requires its retained Raw interval. Missing evidence remains unresolved.")
	return p
}

func bitmapReplayParcelV4Profile() (bitmapDevelopmentProfile, error) {
	policy, err := nativeOrdParentPipelinePolicyFingerprint080()
	if err != nil {
		return bitmapDevelopmentProfile{}, err
	}
	p := bitmapReplayParcelV3Profile()
	p.ID = "gateway-bitmap-parcel-standard-v1-replay-v4"
	p.FingerprintSchema = bitmapReplayParcelProfileSchema
	p.ImplementationVersion = "gateway-bitmap-parcel-replay-v4"
	p.ParentPolicy = "tag3-selected-district-ordinary-satpoint-v4:" + policy
	p.ImplementationLimits = []string{
		"This v4 replay generation starts at block 792435 in its own store. Earlier Parcel profiles and receipts remain inspection-only under their original identities; they are never migrated or resumed automatically.",
		"Candidate order follows reveal block height, Bitcoin transaction position and transaction-wide inscription index. Missing evidence never becomes a completed empty block.",
		"Current ownership, inscription numbering and chain records are separate from Parcel validity.",
		"Parent relationships bind the ordinary inventory, declaration, initial placement, fee-origin and cross-transaction replay programs, selected raw Bitcoin evidence and their versioned execution and lookup contracts.",
		"A no-spend rejection uses an installation-authenticated local scan attestation; independent replay requires its retained Raw interval. Missing evidence remains unresolved.",
	}
	return p, nil
}

// Compatibility for internal evaluator tests/helpers that mean the currently
// supported published rule set, rather than a frozen saved generation.
func bitmapCanonicalProfile(kind string) bitmapDevelopmentProfile {
	return bitmapStandardProfile(kind)
}
