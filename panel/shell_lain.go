//go:build !linux

package main

import (
	"context"
	"errors"
)

func bukaShell(context.Context, int, int) (Shell, error) {
	return nil, errors.New("terminal hanya ada di Linux")
}

func jalankanShell() error { return errors.New("terminal hanya ada di Linux") }
