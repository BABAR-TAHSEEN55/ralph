package persistence

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"sync"

	"github.com/BABAR-TAHSEEN55/ralph/internal/config"
	"github.com/BABAR-TAHSEEN55/ralph/internal/resp"
	"github.com/BABAR-TAHSEEN55/ralph/internal/store"
)

type Aof struct {
	W      *resp.Writer
	f      *os.File
	Config *config.Config
	mu     sync.Mutex
}

// Gonna read the redis.conf file

func NewAOF(conf *config.Config) *Aof {
	aof := Aof{Config: conf}
	fj := path.Join(aof.Config.DirName, aof.Config.AOFFileName)
	f, err := os.OpenFile(fj, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0644)
	if err != nil {
		fmt.Printf("Unable to save contents due to %s", err)
		return &aof
	}
	aof.W = resp.NewWriter(f)
	aof.f = f
	return &aof
}

func (aof *Aof) Sync(apply func(*resp.Value)) error {
	r := bufio.NewReader(aof.f)
	for {
		v := resp.Value{Type: resp.Array}
		err := v.ReadArray(r)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			slog.Error("reading AOF records", "error", err)
			return err
		}
		apply(&v)
	}
}

func (aof *Aof) Rewrite(cp map[string]*store.Key) error {
	var buffer bytes.Buffer

	aof.W = resp.NewWriter(&buffer)

	if err := aof.f.Truncate(0); err != nil {
		return nil
	}
	if _, err := aof.f.Seek(0, 0); err != nil {
		return nil
	}

	fwriter := resp.NewWriter(aof.f)
	for k, v := range cp {
		cmdVal := resp.Value{Type: resp.Bulk, Bulk: "SET"}
		keyVal := resp.Value{Type: resp.Bulk, Bulk: k}
		valVal := resp.Value{Type: resp.Bulk, Bulk: v.V}

		arr := resp.Value{Type: resp.Array, Array: []resp.Value{cmdVal, keyVal, valVal}}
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
	aof.W = resp.NewWriter(aof.f)
	return nil
}

// TODO: Appending in defer so that it only happens at last
//TODO :Bug here cuz the entires arrived in the meantime are still kept in buffer
