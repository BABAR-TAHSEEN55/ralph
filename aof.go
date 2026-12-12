package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"sync"
	"time"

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
func (aof *Aof) rewrite(cp map[string]*Key) error {
	var buffer bytes.Buffer

	aof.w = NewWriter(&buffer)

	if err := aof.f.Truncate(0); err != nil {
		return nil
	}
	if _, err := aof.f.Seek(0, 0); err != nil {
		return nil
	}

	fwriter := NewWriter(aof.f)
	for k, v := range cp {
		cmdVal := Value{Type: Bulk, bulk: "SET"}
		keyVal := Value{Type: Bulk, bulk: k}
		valVal := Value{Type: Bulk, bulk: v.V}

		arr := Value{Type: Array, Array: []Value{cmdVal, keyVal, valVal}}
		fwriter.Write(&arr)
	}
	// time.Sleep(5 * time.Second) // Stimultin delay to check if the temp buffer writes back
	if err := fwriter.Flush(); err != nil {
		return err
	}
	if _, err := buffer.WriteTo(aof.f); err != nil { // buffer -> file
		slog.Error("appending buffered commands after compaction", "error", err)
		return err
	}
	// Future AOF appends will be now again redirected to the correct file instead of the buffer
	aof.w = NewWriter(aof.f)
	return nil
}

// TODO: Appending in defer so that it only happens at last
//TODO :Bug here cuz the entires arrived in the meantime are still kept in buffer
