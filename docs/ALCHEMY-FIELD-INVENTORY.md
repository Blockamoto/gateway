# Alchemy field and preset inventory

Captured from the experimental editor in an isolated browser using the field definitions, menu builder, preset parser and vial classifier. This lists potential actions by input type. It does not claim every descriptor can be reached directly from Extract. Contextual actions such as filtering, branching, byte inspection, memory and editing downstream rules depend on the selected path. No network requests or saved profile were needed.

## 46 library recipes

Operations are listed once, in order of first appearance. Open the recipe to inspect its branching and arguments. A direct recipe has no processing step.

| Group | Recipe | Collected results | Operations |
| --- | --- | --- | --- |
| Blocks | Block headers | decoded_header (Records) | Direct |
| Blocks | Raw blocks | raw_block (Records) | Direct |
| Blocks | Block height and hash | height (Records), block_hash (Records) | Direct |
| Blocks | Fields | decoded_header (Records), transaction_count (Records), decoded_tx (Records) | Direct |
| Transactions | Transaction locator | txid (Records) | Direct |
| Transactions | Output spender links | prev_txid (Records), prev_vout (Records) | Direct |
| Transactions | Output values | value_sats (Records) | Direct |
| Transactions | Output scripts | script_pubkey (Records) | Direct |
| Transactions | UTXO set | utxo (State) | outputs, remove_spent |
| Transactions | Historical outputs | outputs (Records) | outputs |
| Transactions | Spends | spends (Records) | inputs |
| Addresses | Address UTXOs | addresses (State) | outputs, derive_address, remove_spent |
| Addresses | Address history | address_history (Records) | outputs, derive_address |
| Sats | Sat ranges | sat_ranges (State) | outputs, assign_ranges, remove_spent |
| Sats | Historical sat ranges | historical_sat_ranges (Records) | outputs, assign_ranges |
| Sats | Satline | satline (Records) | outputs, assign_ranges, movements |
| Inscriptions & Bitmap | Inscriptions | inscriptions (Records) | structure, since |
| Inscriptions & Bitmap | Bitmap districts | districts (Records) | structure, first |
| Inscriptions & Bitmap | Bitmap parcel candidates | parcel_candidates (Records) | structure, since |
| Inscriptions & Bitmap | Bitmap district chain | district_chain (Records) | structure, first, commit |
| Inscriptions & Bitmap | Inscription positions | inscription_positions (Records) | structure, since, field |
| Inscriptions & Bitmap | Bitmap parcel claims | parcel_checks (Records), parcels (Records) | number_positions, link_claims, filter |
| Protocols | SRC-20 messages | src20_messages (Records) | resolve stamps, filter, field, parse |
| Protocols | BRC-420 deployments | brc420_deployments (Records) | structure, since, field, parse, filter |
| Protocols | BRC 2.0 messages | brc2_messages (Records) | structure, since, field, parse, filter |
| Protocols | BRC 2.0 withdrawals | brc2_withdrawals (Records) | structure, since, field, parse, filter |
| Inscriptions & Bitmap | BRC-20 messages | brc20_messages (Records) | structure, since, field, parse, filter |
| Inscriptions & Bitmap | Inscription metadata (CBOR) | inscription_metadata (Records) | structure, since, field, parse |
| Protocols | Counterparty | counterparty (Records) | resolve counterparty |
| Protocols | Bitcoin Stamps | stamps (Records) | resolve stamps |
| Protocols | Runes | runes (Records) | resolve runes |
| Protocols | Omni Layer | omni (Records) | resolve omni |
| Protocols | BRC-420 mint candidates | references (Records) | structure |
| Inscriptions & Bitmap | Inscription numbers | inscriptions (Records) | number_positions |
| Transactions | Previous output lookup | prevouts (Records) | track prevouts |
| Protocols | BRC-20 activity | brc20_events (Records) | track brc20_events |
| Protocols | BRC-20 balance changes | brc20_balances (State) | track brc20_balances |
| Inscriptions & Bitmap | Jubilee split | before_jubilee (Records), from_jubilee (Records) | number_positions, between |
| Transactions | Counter ranges | genesis_only (Records), after_genesis (Records) | between, sequence |
| Sats | Mark an output | marked_output (Records) | mark |
| Sats | Coloured coins | coloured_coins (Records) | mark, propagate |
| Examples | Distribute a count | distribution (Records) | allocate |
| Sats | Custom coloured coins | custom_colours (Records) | mark, propagate |
| Protocols | BRC-20 index | brc20_messages (Records), brc20_events (Records), brc20_balances (State) | structure, since, field, parse, filter, track brc20_events, track brc20_balances |
| Protocols | BRC-420 index | brc420_deployments (Records), references (Records) | structure, since, field, parse, filter |
| Protocols | BRC 2.0 index | brc2_messages (Records), brc2_withdrawals (Records) | structure, since, field, parse, filter |

## 107 field descriptors

These are the category menus for each descriptor considered on its own. A calculated field can itself supply the input to another calculation.

| Source | Label | Field | Type | Category menus |
| --- | --- | --- | --- | --- |
| Block | Block hash | block_hash | hex | calculate — Count up, Count down<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8 |
| Block | Transaction count | transaction_count | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Size in bytes | block_size | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Block weight | block_weight | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Block offset | block_offset | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Count offset | count_offset | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Count length | count_length | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Raw bytes | raw_block | hex | hash — Block hash, Double SHA-256<br>measure — Size in bytes, Block weight, Byte length<br>calculate — Block height, Difficulty period, Halving era, Subsidy, Count up, Count down<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Block | Decoded block (legacy) | decoded_block | text | calculate — Count up, Count down<br>encode — UTF-8<br>decode — Hex, Base64, Parse JSON |
| Block | Fields | stored_block | text | hash — Block hash<br>measure — Size in bytes, Block weight<br>calculate — Block height, Difficulty period, Halving era, Subsidy, Count up, Count down<br>decode — Parse JSON |
| Block | Derived fields | derived_block | text | hash — Block hash<br>measure — Size in bytes, Block weight<br>calculate — Block height, Difficulty period, Halving era, Subsidy, Count up, Count down<br>decode — Parse JSON |
| Header | Header | decoded_header | text | hash — Block hash<br>calculate — Block height, Difficulty period, Halving era, Subsidy, Count up, Count down<br>decode — Parse JSON |
| Header | Version | header_version | number | calculate — Count up, Count down, Sum |
| Header | Previous hash | previous_hash | hex | calculate — Count up, Count down<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8 |
| Header | Merkle root | merkle_root | hex | calculate — Count up, Count down<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8 |
| Header | Timestamp | timestamp | number | calculate — Count up, Count down, Sum, Distribute |
| Header | Target bits | bits | number | calculate — Count up, Count down, Sum, Distribute |
| Header | Nonce | nonce | number | calculate — Count up, Count down, Sum, Distribute |
| Header | Header offset | header_offset | number | calculate — Count up, Count down, Sum, Distribute |
| Header | Header length | header_length | number | calculate — Count up, Count down, Sum, Distribute |
| Header | Header bytes | header_bytes | hex | calculate — Count up, Count down<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Block | Block height | height | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Difficulty period | difficulty_period | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Halving era | halving_era | number | calculate — Count up, Count down, Sum, Distribute |
| Block | Subsidy | subsidy_sats | sats | calculate — Count up, Count down, Sum, Distribute, To BTC |
| Transaction | Transactions | decoded_tx | text | hash — Transaction ID, Witness transaction ID<br>calculate — Transaction number, Count up, Count down, Count<br>check — Coinbase, Has witness<br>measure — Transaction length, Stripped size, Weight<br>encode — Bytes without witness<br>track — Mark an output, Previous output lookup, Number marked positions, Read outputs, Resolve spent outputs<br>decode — Parse JSON |
| Transaction | Transaction ID | txid | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8 |
| Transaction | Transaction number | tx_index | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Witness transaction ID | wtxid | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8 |
| Transaction | Version | tx_version | number | calculate — Count up, Count down, Sum, Count, Minimum, Maximum |
| Transaction | Coinbase | coinbase | bool | calculate — Count up, Count down, Count |
| Transaction | Input count | input_count | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Output count | output_count | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Has witness | has_witness | bool | calculate — Count up, Count down, Count |
| Transaction | SegWit marker | marker | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | SegWit flag | flag | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Lock time | locktime | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Transaction offset | tx_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Transaction length | tx_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Stripped size | stripped_size | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Weight | tx_weight | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Transaction | Transaction bytes | tx_bytes | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Transaction | Bytes without witness | tx_stripped_bytes | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Input | Inputs | decoded_input | text | calculate — Input number, Count up, Count down, Count<br>track — Resolve spent outputs<br>decode — Parse JSON |
| Input | Input number | input_index | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input | Previous transaction ID | prev_txid | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8 |
| Input | Previous output number | prev_vout | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input | Unlocking script | script_sig | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Input | Sequence | sequence | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input | Input offset | input_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input | Input length | input_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input | Script offset | input_script_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input | Script length | input_script_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input | Input bytes | input_bytes | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Input | Witness item count | witness_count | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input | Encoded witness stack | witness_stack | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Output | Outputs | decoded_output | text | calculate — Output number, Count up, Count down, Count<br>track — Mark an output, Read outputs<br>decode — Parse JSON |
| Output | Amount | value_sats | sats | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum, To BTC |
| Output | Locking script | script_pubkey | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Output | Output number | output_index | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output | Output offset | output_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output | Output length | output_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output | Script offset | output_script_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output | Script length | output_script_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output | Output bytes | output_bytes | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Witness | Witness items | decoded_witness | text | calculate — Item number, Count up, Count down, Count<br>check — Taproot script candidate<br>decode — Parse JSON |
| Witness | Item bytes | witness_item | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Witness | Item number | witness_index | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness | Item offset | witness_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness | Encoded item length | witness_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness | Data offset | witness_data_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness | Data length | witness_data_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness | Length and data | witness_encoded | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Witness | Taproot script candidate | script_candidate | bool | calculate — Count up, Count down, Count |
| Input script | Input script instructions | decoded_input_script | text | check — Pushes data, Malformed push<br>calculate — Token number, Count up, Count down, Count<br>decode — Parse JSON |
| Input script | Opcode | input_opcode | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input script | Pushed data | input_push | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Input script | Push length | input_push_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input script | Length prefix bytes | input_push_prefix | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Input script | Pushes data | input_is_push | bool | calculate — Count up, Count down, Count |
| Input script | Token number | input_token_index | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input script | Token offset | input_token_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input script | Token length | input_token_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Input script | Token bytes | input_token_bytes | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Input script | Malformed push | input_token_error | bool | calculate — Count up, Count down, Count |
| Output script | Output script instructions | decoded_output_script | text | check — Pushes data, Malformed push<br>calculate — Token number, Count up, Count down, Count<br>decode — Parse JSON |
| Output script | Opcode | output_opcode | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output script | Pushed data | output_push | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Output script | Push length | output_push_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output script | Length prefix bytes | output_push_prefix | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Output script | Pushes data | output_is_push | bool | calculate — Count up, Count down, Count |
| Output script | Token number | output_token_index | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output script | Token offset | output_token_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output script | Token length | output_token_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Output script | Token bytes | output_token_bytes | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Output script | Malformed push | output_token_error | bool | calculate — Count up, Count down, Count |
| Witness script candidate | Witness script candidate instructions | decoded_witness_script | text | check — Pushes data, Malformed push<br>calculate — Token number, Count up, Count down, Count<br>decode — Read structure, Parse JSON |
| Witness script candidate | Opcode | witness_opcode | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness script candidate | Pushed data | witness_push | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Witness script candidate | Push length | witness_push_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness script candidate | Length prefix bytes | witness_push_prefix | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Witness script candidate | Pushes data | witness_is_push | bool | calculate — Count up, Count down, Count |
| Witness script candidate | Token number | witness_token_index | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness script candidate | Token offset | witness_token_offset | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness script candidate | Token length | witness_token_length | number | calculate — Count up, Count down, Sum, Distribute, Count, Minimum, Maximum |
| Witness script candidate | Token bytes | witness_token_bytes | hex | calculate — Count up, Count down, Count<br>measure — Byte length<br>hash — Double SHA-256<br>encode — Hex, Base64<br>decode — UTF-8, Parse JSON, Parse CBOR |
| Witness script candidate | Malformed push | witness_token_error | bool | calculate — Count up, Count down, Count |

## 92 hidden helpers

These internal fields support offsets, lengths and other data access. They are separate from user-facing menu choices.

- `source_bytes_bits`
- `source_offset_bits`
- `source_bytes_decoded_header`
- `source_offset_decoded_header`
- `source_bytes_decoded_input`
- `source_offset_decoded_input`
- `source_bytes_decoded_input_script`
- `source_offset_decoded_input_script`
- `source_bytes_decoded_output`
- `source_offset_decoded_output`
- `source_bytes_decoded_output_script`
- `source_offset_decoded_output_script`
- `source_bytes_decoded_tx`
- `source_offset_decoded_tx`
- `source_bytes_decoded_witness`
- `source_offset_decoded_witness`
- `source_bytes_decoded_witness_script`
- `source_offset_decoded_witness_script`
- `source_bytes_flag`
- `source_offset_flag`
- `source_bytes_header_version`
- `source_offset_header_version`
- `source_bytes_input_count`
- `source_offset_input_count`
- `source_bytes_input_opcode`
- `source_offset_input_opcode`
- `source_bytes_input_push`
- `source_offset_input_push`
- `source_bytes_input_push_length`
- `source_offset_input_push_length`
- `source_bytes_input_push_prefix`
- `source_offset_input_push_prefix`
- `source_bytes_input_script_length`
- `source_offset_input_script_length`
- `source_bytes_locktime`
- `source_offset_locktime`
- `source_bytes_marker`
- `source_offset_marker`
- `source_bytes_merkle_root`
- `source_offset_merkle_root`
- `source_bytes_nonce`
- `source_offset_nonce`
- `source_bytes_output_count`
- `source_offset_output_count`
- `source_bytes_output_opcode`
- `source_offset_output_opcode`
- `source_bytes_output_push`
- `source_offset_output_push`
- `source_bytes_output_push_length`
- `source_offset_output_push_length`
- `source_bytes_output_push_prefix`
- `source_offset_output_push_prefix`
- `source_bytes_output_script_length`
- `source_offset_output_script_length`
- `source_bytes_prev_txid`
- `source_offset_prev_txid`
- `source_bytes_prev_vout`
- `source_offset_prev_vout`
- `source_bytes_previous_hash`
- `source_offset_previous_hash`
- `source_bytes_script_pubkey`
- `source_offset_script_pubkey`
- `source_bytes_script_sig`
- `source_offset_script_sig`
- `source_bytes_sequence`
- `source_offset_sequence`
- `source_bytes_stored_block`
- `source_offset_stored_block`
- `source_bytes_timestamp`
- `source_offset_timestamp`
- `source_bytes_transaction_count`
- `source_offset_transaction_count`
- `source_bytes_tx_version`
- `source_offset_tx_version`
- `source_bytes_value_sats`
- `source_offset_value_sats`
- `source_bytes_witness_count`
- `source_offset_witness_count`
- `source_bytes_witness_data_length`
- `source_offset_witness_data_length`
- `source_bytes_witness_item`
- `source_offset_witness_item`
- `source_bytes_witness_opcode`
- `source_offset_witness_opcode`
- `source_bytes_witness_push`
- `source_offset_witness_push`
- `source_bytes_witness_push_length`
- `source_offset_witness_push_length`
- `source_bytes_witness_push_prefix`
- `source_offset_witness_push_prefix`
- `source_bytes_witness_stack`
- `source_offset_witness_stack`
