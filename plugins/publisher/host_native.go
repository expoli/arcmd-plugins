//go:build !(wasip1 && wasm)

package main

import "fmt"

var nativeBridge func([]byte) ([]byte, error)

func exchangeHostFrame(b []byte) ([]byte, error) {
	if nativeBridge == nil {
		return nil, fmt.Errorf("host bridge not attached")
	}
	return nativeBridge(b)
}
