package store

import (
	"sync"
	"time"
)

type Database struct {
	Store map[string]*Key
	Mu    sync.RWMutex
	Mem   int
}

func NewDatabase() *Database {
	return &Database{
		Store: map[string]*Key{},
		Mu:    sync.RWMutex{},
	}
}

type Key struct {
	V   string
	Exp time.Time
}

func (k *Key) ApproxMemUsage(name string) int {
	// In Bytes this is..
	stringHeader := 16
	expHeader := 24
	mapEntrySize := 32
	return stringHeader + len(name) + stringHeader + len(k.V) + expHeader + mapEntrySize
}

var DB = NewDatabase()

// Helper
func Lookup(name string) (*Key, bool) {
	key, ok := DB.Store[name]
	if !ok {
		return nil, false
	}
	if !key.Exp.IsZero() && !time.Now().Before(key.Exp) {
		DB.Mem -= key.ApproxMemUsage(name)
		delete(DB.Store, name)
		return nil, false
	}
	return key, true
}
