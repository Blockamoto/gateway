//go:build !windows

package main

func pickSetupFolder(string) (string, error) {
	return "", errSetupFolderUnsupported
}
