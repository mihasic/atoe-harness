//go:build windows && bundled_runtime

package main

import _ "embed"

//go:embed runtime_windows_amd64.zip
var embeddedRuntimeZip []byte
