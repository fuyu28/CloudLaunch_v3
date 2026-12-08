//go:build !e2e

// 製品のビルドでは、e2e.go の e2e purge を、コンパイラが分岐ごと消すようにする。
package main

const e2eBuild = false
