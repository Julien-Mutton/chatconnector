package main

import _ "github.com/mattn/go-sqlite3"

// The library of the other systems makes system calls for which Android ends a program.
const (
	sqliteDriver  = "sqlite3"
	sqliteOptions = "_busy_timeout=10000&_journal_mode=WAL&_foreign_keys=1&_txlock=immediate"
)
