package main

import (
	"fmt"
	"net/http"
)

// Built-in timeline features are independent of saved profiles and user settings.
func releaseFeatureAvailable(id string) bool {
	return id == "headers" || id == "blocks" || id == blockHeightIndex
}

func releaseIndexExecutionAvailable(id string) bool {
	return releaseFeatureAvailable(id)
}

func requireReleaseIndexExecution(id string) error {
	if !releaseIndexExecutionAvailable(id) {
		return fmt.Errorf("%s", releaseLockReason(id))
	}
	return nil
}

// Related inscription transaction locators ship with the transaction stage,
// including their optional scan and retroactive enrichment controls.
func releaseInscriptionLocatorsAvailable() bool {
	return releaseFeatureAvailable("tx-locator")
}

func releaseAvailability() map[string]bool {
	available := map[string]bool{"gateway-peerhood": false}
	for _, d := range indexDefinitions() {
		available[d.ID] = releaseIndexExecutionAvailable(d.ID)
	}
	return available
}

func releaseLockReason(id string) string {
	return fmt.Sprintf("%s is unavailable in the Block Hashes, Headers and Raw Blocks catalogue.", id)
}

func requireReleaseFeature(id string) error {
	if !releaseFeatureAvailable(id) {
		return fmt.Errorf("%s", releaseLockReason(id))
	}
	return nil
}

func requireReleaseIndexRequest(req indexBuildRequest) error {
	if req.RetainOutputValues != nil && *req.RetainOutputValues || req.RetainOutputScripts != nil && *req.RetainOutputScripts {
		return requireReleaseFeature("txo-spender")
	}
	if req.ConventionalIDs != nil && *req.ConventionalIDs {
		return requireReleaseFeature("tx-locator")
	}
	if req.RetainSatHistory {
		return requireReleaseFeature("sat-state")
	}
	for _, id := range append([]string{req.Index}, req.Outputs...) {
		if err := requireReleaseIndexExecution(id); err != nil {
			return err
		}
	}
	return nil
}

func releaseHTTPFeature(w http.ResponseWriter, id string) bool {
	if err := requireReleaseFeature(id); err != nil {
		jsonError(w, http.StatusForbidden, err)
		return false
	}
	return true
}
