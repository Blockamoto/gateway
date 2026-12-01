# Retained sources

The selected-header snapshot records mainnet heights 0, 1 and 908657. The 80-byte excerpts were read at byte offsets `height * 80` from Gateway's independent 974,556-header R9 archive. At extraction the complete archive's size and SHA-256 matched the preserved `validated-header-receipt.json`. The receipt describes Gateway's selected header chain as of 2026-11-04. The provider verifies the pinned manifest, original receipt, header hash, raw file SHA-256 and byte count for each height. Bitcoin framing separately verifies the block's local commitments. Pasted bytes have only a content digest and byte count.

The retained genesis body came from `docs/bitmap-evidence/parcel-0-0/0-000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f.raw`. The block 1 body came from the `00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048.block` file in `build/recipe-help-r24/real-block-one-c3/offline-block-one-profile/indexes/sources`. Block 908657 contains third-party on-chain content and is kept outside Git. Its pinned digest and size are present in the manifest. A fresh checkout has bodies for heights 0 and 1.

Run these commands from `experiment-b` with paths to an existing read-only Gateway evidence directory. The importer copies only block 908657 into this directory after checking its exact length, SHA-256 and header. The archive check streams the fixed snapshot length and reproduces all three excerpts.

```powershell
python sources.py import-raw C:/path/to/build/flow-mainnet-r9-evidence/reference-908657.raw
python sources.py verify-snapshot C:/path/to/build/flow-mainnet-r9-evidence/profile/headers/headers.bin
```

The header archive stays in its original location. The verifier accepts the independently retained snapshot as the chain authority. This prototype does not execute scripts or check UTXOs.
