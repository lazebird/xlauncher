//go:build !(linux && amd64) && !(windows && amd64)

package main

func init() {
	panic("xlauncher: embedded Node.js not available on this platform. " +
		"Supported: linux/amd64, windows/amd64. " +
		"Add a node_{os}_{arch}.go file with //go:embed <node-gz> var nodeBinaryData []byte")
}
