package main

import "strings"

// Historical identities are fixtures only. Production never executes them.
func bTrackInterpreter() string { return singleVialInterpreter }

// Archived projections remain inspectable. Their original interpreters
// could also execute specialised steps which the current engine omits.
// Match whole operation names, never names supplied to collect or branch.
func (e bTrackEntry) retiredStep() string {
	if e.Kind != "alchemy" {
		return ""
	}
	for _, line := range strings.FieldsFunc(e.Recipe, func(r rune) bool {
		switch r {
		case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			return true
		}
		return false
	}) {
		if words := strings.Fields(line); len(words) > 0 {
			switch words[0] {
			case "inputs", "outputs", "creation_status", "derive_address", "assign_ranges", "remove_spent", "movements", "ledger", "track", "resolve", "mark", "propagate", "number_positions", "link_claims", "commit":
				return words[0]
			}
		}
	}
	return ""
}

const rawAlchemyInterpreter = "60eac37acd808109be2b6b310701fd6f79d1f6326008256577b59ce60405527e"

// Require the original script hierarchy when projecting saved values.
const scriptParentInterpreter = "bd067b50843d2c5de56b15f4f24eb57b27c7351dcedaaad32f5c3d67b5ee2121"

// Field projections add occurrence coordinates while preserving legacy recipes.
const singleVialInterpreter = "74886c8ac89a726cd840ebf92f0a8d5bbfecc5b4cdd5a93a82b0236c4cdc276a"

// Saved field evaluation keeps the live recipe and checkpoint formats unchanged.
const directFieldInterpreter = "57cd45d7f9d2b8e99514cb48bb4df7d52ae0df201806d99d4a44553c6820a187"
const savedFieldInterpreter = "3265e5fe5037223fbafb2632febd81077635cc8639a35d7a6589fa224f3b25e0"

// Keyed recipe memory and opt-in parent verification preserve prior recipe defaults.
const memoryInterpreter = "25dba36ff3f121cc17d67721a6b07be6b34d71348ff6f4c10758ec308632c896"

// Compatible key aliases and a separate claimed parent ID for registration checks.
const registrationInterpreter = "97b5146988903a619c960e8c4c74dddb5036ee5a5baefa88bcc5375a6648c0c9"

// Typed child-claim validation is opt-in and leaves earlier operation semantics intact.
const linkedClaimsInterpreter = "c3b90a5f393dcec2c1254af63cab50a4736a523386444107d1fb1758cd76905e"

// Explicit output operations share the existing checkpoint and legacy row formats.
const outputStepsInterpreter = "fd8ed9d780fa18c7a73c0e26d8ff33fec9508d6e0b3ba40d6b850c247f434e75"

// Tracking directly from complete inputs and outputs leaves earlier operations unchanged.
const directOutputsInterpreter = "37293d86b3925f223943aa22c3879db87ac9a48809883fe09f36695f8304144d"

// Git stores the same Python sources with LF endings in a fresh checkout.
const portableCounterInterpreter = "d4c110873a6bd57873fb22463c8ece58dbb9ebd85e20cb7815f5e8ea9af63008"

// Manual starts retain the consumed-count checkpoint representation.
const counterInterpreter = "656831079e83613789ea5d0c038863d6f82474713751784cc8d6223efad10ca5"

// Configurable position numbering and first-seen checks add new recipe steps.
const positionInterpreter = "bf67af2b0a106889eec8d581c689fd5938e8378987040c8d088d1a9919dbd3b5"

// Directional allocation is opt-in. Prior recipes retain their range layout.
const allocationInterpreter = "4ae8c40832060818840474cc53e919129b5323a3a650bfe41923bd6cec84062e"

// Mark and propagate are opt-in steps on complete transaction streams.
const colourInterpreter = "5a7ee0c4e39fc7f011aee7d0a07f491b979214fe778318394898872dccfc1698"

// Explicit height gates and counters leave earlier recipes unchanged.
const rangeInterpreter = "6ece13c07827f34bd5e4daf5fee847a6e0b5768545919030052f2c6eb6c07306"

// New codecs, keyed tallies and transaction readers require explicit steps.
const operationInterpreter = "4e9b92c2ae0575a19219e0d2e89b5c8c1a5b7709a47bf2ab1b64a2194d74b64a"

// Opcode sets apply only to explicit new steps and preserve original instruction rows.
const opcodeSetInterpreter = "9520251230b82ba469431da32d7ceb9817846b9d900164fc50f80b57305fc00d"

// Reuse an unfiltered script vector within a block. Row semantics are unchanged.
const sharedScriptInterpreter = "007e6d000e78065585fe98e16cd068fd4249651cc550be6be26c4f38b49a00cc"

// The instruction step projects one field from already filtered script rows.
// Existing recipes keep the same direct projections and byte spans.
const instructionFieldInterpreter = "898d835d8e914efc94c7738dd1b1c2e6022fbef926494c2f39dc58e046828535"

// Opcode comparisons and push-length projections are opt-in. Existing
// instruction rows keep their JSON representation and original coordinates.
const instructionInterpreter = "2c588612a40f48aa85d298634c51af85e596151d3594da31a82af6f3f939ecf6"

// Original byte and offset projections have new ingredient IDs. Existing
// recipes keep their values and source coordinates.
const sourceSpanInterpreter = "7cee75f1b8f5deaf5da06d30cbc37d60f9e21eb9ef77194845d12a9b7402d2c2"

// Compared with the parser release, only optional test progress frames and
// line endings changed. The internal track operation produces the same rows.
const progressInterpreter = "5e2db5200841684b3f84213174d9c245f403a05e6de5f6dbfeee57349a26c91b"

// Parsing, record predicates and concatenated tags require explicit new instructions.
const parseInterpreter = "1573accf1d8735bd372ee8a7c5981c98c802f6dfc5809b0af5e77e1f2ff4d5a9"

const ledgerInterpreter = "16fbaac956a451f5a3d4eca559519420bcbe8edb8d2cce092fa71b1244df8dd1"

// Structure readers only consume explicit new instructions. Existing projections are unchanged.
const structureInterpreter = "11b6d489f508dafe77d61f7ebc98f54da951bb798f820ebdb1e14fd5e25aef2b"

// Whole field groups and byte slices leave the existing decoded_block projection intact.
const bottleInterpreter = "4bf8f2352846f6f1137097a52cf9b74701ca03ce533f5d6342f832754f6a4a33"

// Decoded blocks and signed totals extend the previous Alchemy instruction set.
const extendedAlchemyInterpreter = "15694c538c846a30f351d32f97818e9013c00e056e5e3614dd6ce7e67db492e1"

// Alchemy introduces new instructions without changing earlier recipe results.
const alchemyInterpreter = "7428d532132fa2c4d94a1a0de2e493d9bbbfc7060bdb30f675e09ecd09839082"

// The block_fields command is additive. Existing instructions, and the
// serialized format selected by each older revision, are unchanged.
const blockFieldsInterpreter = "67c5dc9a55d51e013843b9d272ad4d4f22cff15208e0e2578c949a561f20b4ad"

// Old revisions
// retain their serialized inventory and omit the new witness-item coordinate.
const priorTableInterpreter = "4f49c2798dc0d182349cd1cea1b5931e8f30f85992083e43d49b3679f9e7f122"
const sparseTableInterpreter = "fa88484d1f4cd22eb30a92fc62edb3b398efaec8e116ce3a81c3d07922e20e9c"
