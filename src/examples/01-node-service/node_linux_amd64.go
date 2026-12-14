//go:build linux && amd64

package main

import _ "embed"

//go:embed node-linux-x64.gz
var nodeBinaryData []byte
