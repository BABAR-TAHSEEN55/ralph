package main

import (
	"encoding/gob"
	"io"
	"log/slog"
	"os"
	"path"
	"time"

	"github.com/BABAR-TAHSEEN55/ralph/config"
)

type SnapShotTracker struct {
	keys       int
	timeLapsed *time.Ticker
	rdb        *config.RDBSnapshot
}

func NewSnapShotTracker(rdb *config.RDBSnapshot) *SnapShotTracker {
	return &SnapShotTracker{
		keys:       0,
		timeLapsed: time.NewTicker(time.Duration(rdb.Sec) * time.Second),
		rdb:        rdb,
	}

}

var trackers = []*SnapShotTracker{}

func InitRDBTracking(state *GlobalAppState) {
	for _, rdb := range state.config.Rdb {
		tracker := NewSnapShotTracker(&rdb)
		// We will have more than 2 tracking that's why global management
		trackers = append(trackers, tracker)

		go func() {
			defer tracker.timeLapsed.Stop()

			for range tracker.timeLapsed.C {
				// keys is incremented by set() under DB.mu, so read/reset it under DB.mu too
				DB.mu.Lock()
				changed := tracker.keys
				tracker.keys = 0
				DB.mu.Unlock()

				slog.Info("RDB check", "keys_changed", changed, "keys_required", tracker.rdb.KeysChanged)
				if changed >= tracker.rdb.KeysChanged {
					bgSave(nil, state)
				}
			}

		}()

	}
}

func IncrRDBTrackers() {
	for _, t := range trackers {
		t.keys++
	}
}

// SaveRDB writes data to the RDB file. The caller decides what data is
// (live DB under a lock for SAVE, or a snapshot for BGSAVE).
// It writes to a temp file and renames it, so a crash mid-write keeps the old snapshot.
func SaveRDB(state *GlobalAppState, data map[string]*Key) error {
	fp := path.Join(state.config.DirName, state.config.RdbFileName)
	tmp := fp + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		slog.Error("Error while opening RDB file", "error", err)
		return err
	}

	slog.Info("Saving file to RDB file...")
	if err := gob.NewEncoder(f).Encode(data); err != nil {
		f.Close()
		slog.Error("Error while converting to GOB Binary Format", "error", err)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, fp); err != nil {
		return err
	}
	slog.Info("Saved RDB file")
	return nil
}

func SyncRDB(conf *config.Config) error {
	fp := path.Join(conf.DirName, conf.RdbFileName)
	f, err := os.Open(fp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	DB.mu.Lock()
	defer DB.mu.Unlock()
	if err := gob.NewDecoder(f).Decode(&DB.store); err != nil && err != io.EOF {
		return err
	}
	// Decode wrote straight into the map, so count the total again
	DB.mem = 0
	for name, key := range DB.store {
		DB.mem += key.approxMemUsage(name)
	}
	slog.Info("memory", "bytes", DB.mem)
	return nil
}
