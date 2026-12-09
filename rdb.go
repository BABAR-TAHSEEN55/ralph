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

func InitRDBTracking(conf *config.Config) {
	for _, rdb := range conf.Rdb {
		tracker := NewSnapShotTracker(&rdb)
		// We will have more than 2 tracking that's why global management
		trackers = append(trackers, tracker)

		go func() {
			defer tracker.timeLapsed.Stop()

			for range tracker.timeLapsed.C {
				slog.Info("RDB check", "keys_changed", tracker.keys, "keys_required", tracker.rdb.KeysChanged)
				if tracker.keys >= tracker.rdb.KeysChanged {
					SaveRDB(conf)
				}
				tracker.keys = 0
			}

		}()

	}
}

func IncrRDBTrackers() {
	for _, t := range trackers {
		t.keys++
	}
}

func SaveRDB(conf *config.Config) {
	fp := path.Join(conf.DirName, conf.RdbFileName)
	f, err := os.OpenFile(fp, os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		slog.Error("Error while opening RDB file", "error", err)
		return
	}
	defer f.Close()

	err = gob.NewEncoder(f).Encode(DB)
	if err != nil {
		slog.Error("Error while converting to GOB Binary Format", "error", err)
		return
	}
	slog.Info("Saved RDB file ")

}
func SyncRDB(conf *config.Config) error {
	fp := path.Join(conf.DirName, conf.RdbFileName)
	f, err := os.Open(fp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // first run
		}
		return err
	}
	defer f.Close()

	dbMU.Lock()
	defer dbMU.Unlock()
	if err := gob.NewDecoder(f).Decode(&DB); err != nil && err != io.EOF {
		return err
	}
	return nil
}
