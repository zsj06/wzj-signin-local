//go:build !windows || !desktop

package main

const desktop = false

func prepareRuntime() (func(), error) { return func() {}, nil }
func openBrowser(string)              {}
