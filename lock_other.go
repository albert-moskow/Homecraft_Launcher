//go:build !windows && !darwin

package main

func lockRoot(string) (func(), error) { return func() {}, nil }
