//go:build !windows || !amd64

package fieldhost

import (
	"context"
	"fmt"
)

const Supported = false

func Protect([]byte, string, bool) ([]byte, error) {
	return nil, fmt.Errorf("background Table calculations require the Windows x64 app")
}

func Run(context.Context, string) error {
	return fmt.Errorf("background Table calculations require the Windows x64 app")
}
