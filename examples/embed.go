// Package examples contains the first-run configuration shipped in the binary.
package examples

import _ "embed"

//go:embed config.example.yml
var ConfigYAML string
