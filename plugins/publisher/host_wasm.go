//go:build wasip1 && wasm

package main

import (
	"fmt"
	"runtime"
)

//go:wasmimport arcmd call
//go:noescape
func arcmdCall(ptr *byte, n uint32) uint32

//go:wasmimport arcmd read_result
//go:noescape
func arcmdReadResult(ptr *byte, n uint32) uint32
func exchangeHostFrame(b []byte) ([]byte, error) {
	n := arcmdCall(&b[0], uint32(len(b)))
	runtime.KeepAlive(b)
	if n == 0 || n > 64<<20 {
		return nil, fmt.Errorf("invalid host result size")
	}
	out := make([]byte, n)
	got := arcmdReadResult(&out[0], n)
	runtime.KeepAlive(out)
	if got != n {
		return nil, fmt.Errorf("short host result")
	}
	return out, nil
}
