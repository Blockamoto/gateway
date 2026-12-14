package main

// These two mainnet blocks repeated the coinbase of an earlier block.
// Height locates the candidate. The hash pins it to the right chain.
// See https://bips.dev/30/ and Bitcoin Core's IsBIP30Repeat.
func bitcoinBIP30Repeat(height int64, blockHash string) bool {
	return height == 91842 && blockHash == "00000000000a4d0a398161ffc163c503763b1f4360639393e0e4c8e300e0caec" ||
		height == 91880 && blockHash == "00000000000743f190a18c5577a3c2d2a1f610ae9601ac046a38084ccb7cd721"
}

func bip30ReplacementHeight(originHeight int64) (int64, bool) {
	switch originHeight {
	case 91722:
		return 91880, true
	case 91812:
		return 91842, true
	default:
		return 0, false
	}
}
