package main

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/BABAR-TAHSEEN55/ralph/config"
)

func handle(conn net.Conn, state *GlobalAppState) {

	defer conn.Close()

	r := bufio.NewReader(conn)
	for {
		// Cuz array is what the client would be sending
		v := Value{Type: Array}
		if err := v.ReadArray(r); err != nil {
			if err != io.EOF {
				fmt.Println("client error:", err)
			}
			return
		}
		// helpers.Handle(conn, &v)
		Handle(conn, &v, state)

		// if _, err := conn.Write([]byte(v.Reply(v.Array))); err != nil {
		// 	return
		// }
	}
}

func main() {
	slog.Info("Reading Conf file...")

	conf := config.ReadConf("./redis.conf")
	state := NewGlobalAppState(conf)

	if conf.AOFEnabled {
		slog.Info("Syncing AOF records...")
		state.aof.Sync()

	}
	if len(conf.Rdb) > 0 {

		slog.Info("Syncing RDB...")
		SyncRDB(conf)
	}

	l, err := net.Listen("tcp", ":6379")
	slog.Info("listening on :6379")
	if err != nil {
		slog.Error("failed to listen", "error", err)
		return
	}
	defer l.Close()

	for {
		conn, err := l.Accept()
		if err != nil {
			panic(err)
		}
		go handle(conn, state)
	}
}

type SaveStatus int

const (
	SaveNever SaveStatus = iota
	SaveOK
	SaveFailed
)

func (s SaveStatus) String() string {
	switch s {
	case SaveOK:
		return "ok"
	case SaveFailed:
		return "err"
	default:
		return "never"
	}
}

type GlobalAppState struct {
	config          *config.Config
	aof             *Aof
	bgSaveRunning   bool
	dbCopy          map[string]string /// This is gonne behave like the child proces
	lastSaveTime    time.Time
	lastSavedStatus SaveStatus
	tx              *Transaction
}

func NewGlobalAppState(conf *config.Config) *GlobalAppState {
	state := GlobalAppState{
		config: conf,
	}
	if conf.AOFEnabled {
		state.aof = NewAOF(conf)
	}
	// }

	if len(conf.Rdb) > 0 {
		InitRDBTracking(&state)

	}
	if conf.AOFEnabled && conf.AOFSync == config.Everysec {
		go func() {
			t := time.NewTicker(time.Second)
			defer t.Stop()
			for range t.C {
				DB.mu.Lock()
				if err := state.aof.w.Flush(); err != nil {
					slog.Error("AOF flush failed", "error", err)
				}
				DB.mu.Unlock()
			}
		}()

	}
	return &state
}

//TODO:  IMPELMENT Exists, KEYS commands
