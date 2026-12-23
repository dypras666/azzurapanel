//go:build !linux

package main

// Hanya supaya panel bisa dibangun dan diuji di PC. Di STB dipakai firewall_linux.go.
func semuaPendengar() []pendengar     { return nil }
func programSoket() map[string]string { return nil }
func namaUID(string) string           { return "" }
func portSSHJalan() []int             { return nil }
