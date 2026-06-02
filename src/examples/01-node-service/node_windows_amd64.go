//go:build windows && amd64

package main

import _ "embed"

//go:embed node-win-x64.exe.gz
var nodeBinaryData []byte
