//go:build !gateway_portable

package main

// Keep the original recipe inputs available to the offline reference tools
// and their regression suite. The portable RC10 client is built without them.
import "embed"

const legacyRecipeAssets = true

//go:embed ui/shell/recipe-ai-tools.js ui/shell/recipe-document.js ui/shell/recipe-help*
var legacyRecipeShell embed.FS

//go:embed recipe_admission.go recipe_ai_context.go recipe_bitcoin_events.go recipe_bitcoin_primitives.go recipe_block_sources.go recipe_builtin_address_history.go recipe_builtin_address_state.go recipe_builtin_bitmap.go
//go:embed recipe_builtin_fee_prefix.go recipe_builtin_fees.go recipe_builtin_inscriptions.go recipe_builtin_locator.go recipe_builtin_output_facts.go recipe_builtin_parcel.go recipe_builtin_parcel_claims.go recipe_builtin_source_retention.go
//go:embed recipe_builtin_txio.go recipe_builtin_txio_links.go recipe_catalogue.go recipe_cbor.go recipe_chain_evidence.go recipe_chain_evidence_demand.go recipe_chain_evidence_import.go recipe_consumer.go
//go:embed recipe_core_fee_points.go recipe_dag.go recipe_dag_consumer.go recipe_dag_coverage.go recipe_dag_dispatch.go recipe_dag_execution.go recipe_dag_guard.go recipe_dag_inspect.go
//go:embed recipe_dag_order.go recipe_dag_planning.go recipe_dag_prefix.go recipe_dag_range_snapshot.go recipe_dag_reconcile.go recipe_dependency.go recipe_document.go recipe_durable_pinned.go
//go:embed recipe_encoding_primitives.go recipe_engine.go recipe_fields.go recipe_flow.go recipe_flow_program.go recipe_generation_rebuild.go recipe_guard.go recipe_input_value_points.go
//go:embed recipe_inscription.go recipe_inscription_identity_points.go recipe_inscription_parent_evidence.go recipe_inscription_parent_evidence_080.go recipe_inscription_parent_points.go recipe_inscription_parent_points_080.go recipe_json.go recipe_lineage.go
//go:embed recipe_lineage_token.go recipe_local_consumer.go recipe_metadata.go recipe_metadata_codec.go recipe_metadata_document.go recipe_metadata_inspect.go recipe_native_district_bitcoin.go recipe_native_inventory_bitcoin.go
//go:embed recipe_native_parcel_authority_080.go recipe_native_parcel_bitcoin.go recipe_native_sat.go recipe_native_utxo.go recipe_ord_fee_origin_bitcoin.go recipe_ord_parent_controller.go recipe_ord_parent_pipeline.go recipe_ord_placement.go
//go:embed recipe_ord_placement_bitcoin.go recipe_ord_properties.go recipe_ord_same_transaction.go recipe_ord_same_transaction_bitcoin.go recipe_ordered_capabilities.go recipe_ordered_consumer.go recipe_ordered_contract.go recipe_ordered_generation.go
//go:embed recipe_ordered_json.go recipe_ordered_list.go recipe_ordered_maintenance.go recipe_ordered_output.go recipe_ordered_plan.go recipe_ordered_program.go recipe_ordered_ranges.go recipe_ordered_rebuild.go
//go:embed recipe_ordered_resume.go recipe_ordered_script_stream.go recipe_ordered_source.go recipe_ordered_source_owned.go recipe_ordered_sparse.go recipe_ordered_state.go recipe_ordered_streaming.go recipe_ordered_text.go
//go:embed recipe_ordinal_copy.go recipe_output.go recipe_prefix_backend.go recipe_projection_consumer.go recipe_projection_contract.go recipe_projection_facts.go recipe_projection_generation.go
//go:embed bitcoin_bip30.go recipe_workbench_catalogue.go recipe_workbench_fetch.go recipe_workbench_registry.go
//go:embed recipe_line_compile.go recipe_line_diagnostic.go recipe_line_expr.go recipe_line_format.go recipe_line_projection.go recipe_shipped_lines.go recipe_workbench_native.go
//go:embed recipe_preview.go recipe_preview_input.go recipe_preview_schema.go
//go:embed recipe_projection_maintenance.go recipe_projection_materialize.go recipe_projection_output.go recipe_projection_parent.go recipe_projection_plan.go recipe_projection_rebuild.go recipe_protocol_primitives.go recipe_range_export.go
//go:embed recipe_range_export_http.go recipe_range_output.go recipe_range_snapshot.go recipe_reconcile.go recipe_reconcile_journal.go recipe_registry.go recipe_registry_compile_memo.go recipe_resolution.go
//go:embed recipe_reveal_tables.go recipe_row_stream.go recipe_run_target.go recipe_sat_contract.go recipe_sat_generation.go recipe_sat_output.go recipe_sat_store.go recipe_saved_inscription_ids.go
//go:embed recipe_secondary.go recipe_secondary_local.go recipe_source_blobs.go recipe_source_lookups.go recipe_source_projection.go recipe_sparse_json_stream.go recipe_sparse_output.go recipe_sparse_publish.go
//go:embed recipe_sparse_rebuild.go recipe_sparse_scan.go recipe_sparse_sort.go recipe_sparse_spool.go recipe_sparse_view.go recipe_state.go recipe_state_durable.go recipe_state_pagecache.go
//go:embed recipe_state_staging.go recipe_store.go recipe_table_dependencies.go recipe_table_imports.go recipe_table_point_lookups.go recipe_tables_contract.go recipe_tables_generation.go recipe_tables_maintenance.go
//go:embed recipe_tables_output.go recipe_tables_state.go recipe_transaction.go recipe_utxo_adapter.go ui/shell/recipe-editor.js ui/shell/recipe-ai-tools.js ui/shell/recipe-flow-editor.js ui/shell/recipe-flow-program-editor.js
//go:embed ui/shell/recipe-flow-program.js recipe_help.go ui/shell/recipe-help-content.js
//go:embed ui/shell/recipe-output.js ui/shell/recipe-wizard.js ui/shell/recipe-wizard.css
//go:embed ui/shell/recipe-output-values.js ui/shell/recipe-output-metadata.js ui/shell/recipe-output-metadata.css
//go:embed ui/shell/recipe-help.html ui/shell/recipe-help.js ui/shell/recipe-help.css ui/shell/recipe-help-host.js
var recipeAIReferenceSources embed.FS

//go:embed recipes/builtins/output-values.json recipes/core/bitcoin-input-state.json recipes/core/bitcoin-witnesses.json
var recipeAIExampleSources embed.FS

//go:embed recipes/builtins/address-history.json
var builtinAddressHistoryJSON []byte

//go:embed recipes/builtins/address-history-payment-legacy.json
var builtinAddressHistoryLegacyJSON []byte

//go:embed recipes/builtins/address-state.json
var builtinAddressStateJSON []byte

//go:embed recipes/builtins/address-state-payment-legacy.json
var builtinAddressStateLegacyJSON []byte

//go:embed recipes/builtins/bitmap-districts-standard-v1.json
var builtinBitmapDistrictJSON []byte

//go:embed recipes/builtins/checked-fee-prefix.json
var builtinFeePrefixJSON []byte

//go:embed recipes/builtins/transaction-fees.json
var builtinFeesJSON []byte

//go:embed recipes/builtins/inscriptions-lean.json
var builtinInscriptionLeanJSON []byte

//go:embed recipes/builtins/inscriptions-full.json
var builtinInscriptionFullJSON []byte

//go:embed recipes/builtins/inscriptions-conventional-ids.json
var builtinInscriptionIDsJSON []byte

//go:embed recipes/builtins/tx-locator.json
var builtinTransactionRecipeJSON []byte

//go:embed recipes/builtins/output-values.json
var builtinOutputValuesJSON []byte

//go:embed recipes/builtins/output-scripts.json
var builtinOutputScriptsJSON []byte

//go:embed recipes/builtins/output-values-scripts.json
var builtinOutputValuesScriptsJSON []byte

//go:embed recipes/builtins/bitmap-parcels-standard-v1-retained-raw.json
var builtinParcelRawJSON []byte

//go:embed recipes/builtins/bitmap-parcels-standard-v1-tx-locators.json
var builtinParcelLocatorJSON []byte

//go:embed recipes/builtins/bitmap-parcels-standard-v1-txio-links.json
var builtinParcelTXIOJSON []byte

//go:embed recipes/builtins/bitmap-parcel-claims-standard-v1.json
var builtinParcelClaimsJSON []byte

//go:embed recipes/builtins/headers.json
var builtinHeaderJSON []byte

//go:embed recipes/builtins/raw-blocks.json
var builtinRawBlockJSON []byte

//go:embed recipes/builtins/block-height.json
var builtinBlockHeightJSON []byte

//go:embed recipes/builtins/txio-inputs.json
var builtinTXIOInputsJSON []byte

//go:embed recipes/builtins/txio-links.json
var builtinTXIOLinksJSON []byte

//go:embed recipes/protocols/bitmap-districts-from-bitcoin-v2.json
var nativeDistrictBitcoinJSON []byte

//go:embed recipes/protocols/ord-inventory-from-bitcoin.json
var nativeInventoryBitcoinJSON []byte

//go:embed recipes/protocols/bitmap-parcels-from-bitcoin-v4-retained-raw.json
var nativeParcelBitcoinRawJSON []byte

//go:embed recipes/protocols/bitmap-parcels-from-bitcoin-v4-tx-locators.json
var nativeParcelBitcoinLocatorJSON []byte

//go:embed recipes/protocols/bitmap-parcels-from-bitcoin-v4-txio-links.json
var nativeParcelBitcoinTXIOJSON []byte

//go:embed recipes/builtins/sat-state.json
var builtinSatStateJSON []byte

//go:embed recipes/builtins/sat-ranges.json
var builtinSatRangesJSON []byte

//go:embed recipes/lines/sat-state.recipe
var builtinSatStateLines string

//go:embed recipes/lines/sat-ranges.recipe
var builtinSatRangesLines string

//go:embed recipes/builtins/utxo-state.json
var builtinUTXODefinitionJSON []byte

//go:embed recipes/protocols/ord-initial-fee-origin-from-bitcoin.json
var nativeOrdFeeOriginBitcoinJSON []byte

//go:embed recipes/protocols/ord-parent-satpoint-replay-from-bitcoin.json
var nativeOrdParentControllerJSON []byte

//go:embed recipes/candidates/ord-provenance-placement.json
var nativeOrdPlacementJSON []byte

//go:embed recipes/protocols/ord-provenance-placement-from-bitcoin.json
var nativeOrdPlacementBitcoinJSON []byte

//go:embed recipes/candidates/ord-same-transaction-policy.json
var nativeOrdSameTransactionJSON []byte

//go:embed recipes/protocols/ord-same-transaction-from-bitcoin.json
var nativeOrdSameTransactionBitcoinJSON []byte

//go:embed recipes/builtins/inscriptions-saved-conventional-ids.json
var builtinSavedInscriptionIDsJSON []byte

//go:embed recipes/lines/*.recipe
var shippedRecipeLines embed.FS
