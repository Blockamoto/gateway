package main

func (a *app) bSavedFieldChainMatches(from int64, hashes []string) bool {
	if err := a.lockSelectedHeaders051(); err != nil {
		return false
	}
	defer a.headerChainMu.RUnlock()
	view, err := a.openBlockHashesLocked()
	if err != nil {
		return false
	}
	defer view.close()
	for i, hash := range hashes {
		selected, err := view.at(from + int64(i))
		if err != nil || selected.HashDisplay != hash {
			return false
		}
	}
	return true
}
