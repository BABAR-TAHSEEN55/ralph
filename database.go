package main

import (
	"sync"
	"time"
)

type Database struct {
	store map[string]*Key
	mu    sync.RWMutex
	mem   int
}

func NewDatabase() *Database {
	return &Database{
		store: map[string]*Key{},
		mu:    sync.RWMutex{},
	}
}

type Key struct {
	V   string
	Exp time.Time
}
type Transaction struct {
	cmds []*TxCommands
}

type TxCommands struct {
	V       *Value
	handler Handler
}

// INFO :Why not pointer here we'll be appending?
func NewTrasaction() *Transaction {
	return &Transaction{}
}

func (k *Key) approxMemUsage(name string) int {
	// In Bytes this is..
	stringHeader := 16
	expHeader := 24
	mapEntrySize := 32
	return stringHeader + len(name) + stringHeader + len(k.V) + expHeader + mapEntrySize
}

var DB = NewDatabase()
