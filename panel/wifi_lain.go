//go:build !linux

package main

import "errors"

func wifiRoot(folder, kata string) error {
	return errors.New("WiFi hanya bisa diatur di Linux")
}
