//go:build !android

package main

import _ "modernc.org/sqlite"

const (
	sqliteDriver  = "sqlite"
	sqliteOptions = "_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate"
)
