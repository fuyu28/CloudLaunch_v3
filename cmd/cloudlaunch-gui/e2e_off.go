//go:build !e2e

// 製品のビルドでは、e2e.go のデバッグポートの処理を、コンパイラが分岐ごと消すようにする。
package main

const e2eBuild = false
