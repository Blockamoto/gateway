//go:build gateway_portable

package main

// Old codecs share some Go types with the current Table engine. They have
// no catalogue, editor sources or executable templates in a portable build.
import "embed"

const legacyRecipeAssets = false

var legacyRecipeShell embed.FS

var (
	recipeAIReferenceSources            embed.FS
	recipeAIExampleSources              embed.FS
	builtinAddressHistoryJSON           []byte
	builtinAddressHistoryLegacyJSON     []byte
	builtinAddressStateJSON             []byte
	builtinAddressStateLegacyJSON       []byte
	builtinBitmapDistrictJSON           []byte
	builtinFeePrefixJSON                []byte
	builtinFeesJSON                     []byte
	builtinInscriptionLeanJSON          []byte
	builtinInscriptionFullJSON          []byte
	builtinInscriptionIDsJSON           []byte
	builtinTransactionRecipeJSON        []byte
	builtinOutputValuesJSON             []byte
	builtinOutputScriptsJSON            []byte
	builtinOutputValuesScriptsJSON      []byte
	builtinParcelRawJSON                []byte
	builtinParcelLocatorJSON            []byte
	builtinParcelTXIOJSON               []byte
	builtinParcelClaimsJSON             []byte
	builtinHeaderJSON                   []byte
	builtinRawBlockJSON                 []byte
	builtinBlockHeightJSON              []byte
	builtinTXIOInputsJSON               []byte
	builtinTXIOLinksJSON                []byte
	nativeDistrictBitcoinJSON           []byte
	nativeInventoryBitcoinJSON          []byte
	nativeParcelBitcoinRawJSON          []byte
	nativeParcelBitcoinLocatorJSON      []byte
	nativeParcelBitcoinTXIOJSON         []byte
	builtinSatStateJSON                 []byte
	builtinSatRangesJSON                []byte
	builtinSatStateLines                string
	builtinSatRangesLines               string
	builtinUTXODefinitionJSON           []byte
	nativeOrdFeeOriginBitcoinJSON       []byte
	nativeOrdParentControllerJSON       []byte
	nativeOrdPlacementJSON              []byte
	nativeOrdPlacementBitcoinJSON       []byte
	nativeOrdSameTransactionJSON        []byte
	nativeOrdSameTransactionBitcoinJSON []byte
	builtinSavedInscriptionIDsJSON      []byte
	shippedRecipeLines                  embed.FS
)
