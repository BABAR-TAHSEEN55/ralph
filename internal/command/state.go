package command

import (
	"log/slog"
	"sync"
	"time"
	"github.com/BABAR-TAHSEEN55/ralph/internal/config"
	"github.com/BABAR-TAHSEEN55/ralph/internal/persistence"
	"github.com/BABAR-TAHSEEN55/ralph/internal/resp"
	"github.com/BABAR-TAHSEEN55/ralph/internal/store"
)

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
	aof             *persistence.Aof
	bgSaveRunning   bool
	dbCopy          map[string]string /// This is gonne behave like the child proces
	lastSaveTime    time.Time
	lastSavedStatus SaveStatus
	tx              *Transaction

	monMu    sync.Mutex
	monitors map[*Client]struct{} // Consumes 0 bytes and is easy to deal with map
}

func NewGlobalAppState(conf *config.Config) *GlobalAppState {
	state := GlobalAppState{
		config:   conf,
		monitors: make(map[*Client]struct{}),
	}
	if conf.AOFEnabled {
		state.aof = persistence.NewAOF(conf)
	}
	// }

	if len(conf.Rdb) > 0 {
		persistence.InitRDBTracking(conf.Rdb, func() { bgSave(nil, nil, &state) })

	}
	if conf.AOFEnabled && conf.AOFSync == config.Everysec {
		go func() {
			t := time.NewTicker(time.Second)
			defer t.Stop()
			for range t.C {
				store.DB.Mu.Lock()
				if err := state.aof.W.Flush(); err != nil {
					slog.Error("AOF flush failed", "error", err)
				}
				store.DB.Mu.Unlock()
			}
		}()

	}
	return &state
}

func (s *GlobalAppState) SyncAOF() error {
	blankState := &GlobalAppState{config: s.aof.Config} // aof nil, so replay doesn't re-append
	return s.aof.Sync(func(v *resp.Value) {
		if handler, ok := Handlers[v.Command()]; ok {
			handler(nil, v, blankState)
		}
	})
}

//TODO:  IMPELMENT Exists, KEYS commands
