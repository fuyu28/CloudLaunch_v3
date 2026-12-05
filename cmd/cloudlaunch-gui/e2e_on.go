//go:build e2e

// e2e のタグを付けたビルドであることを、e2e.go に伝える。処理は、リントが解析するタグなしの e2e.go に置く。
package main

const e2eBuild = true
