package main

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"sync"

	"github.com/BABAR-TAHSEEN55/ralph/config"
)

type Aof struct {
	w      *Writer
	f      *os.File
	config *config.Config
	mu     sync.Mutex
}

// Gonna read the redis.conf file

func NewAOF(conf *config.Config) *Aof {
	aof := Aof{config: conf}
	fj := path.Join(aof.config.DirName, aof.config.AOFFileName)
	f, err := os.OpenFile(fj, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0644)
	if err != nil {
		fmt.Printf("Unable to save contents due to %s", err)
		return &aof
	}
	aof.w = NewWriter(f)
	aof.f = f
	return &aof
}
func (aof *Aof) Sync() error {
	r := bufio.NewReader(aof.f)
	blankState := &GlobalAppState{config: aof.config} // aof nil, so replay doesn't re-append
	for {
		v := Value{Type: Array}
		err := v.ReadArray(r)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			slog.Error("reading AOF records", "error", err)
			return err
		}
		if handler, ok := Handlers[v.Command()]; ok {
			handler(&v, blankState)
		}
	}
}
