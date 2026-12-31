package main

// Both editions use the same engine. Only the profile preset changes for
// the isolated rebuild exercise. A test binary can override the preset.
var gatewayCandidate = "RC13"

func candidateStartsBlank() bool {
	switch gatewayCandidate {
	case "RC12":
		return false
	case "RC13":
		return true
	default:
		panic("unknown Gateway profile preset")
	}
}
