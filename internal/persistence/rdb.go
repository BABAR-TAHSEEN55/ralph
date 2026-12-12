package persistence

import (
	"encoding/gob"
	"io"
	"log/slog"
	"os"
	"path"
	"time"

	"github.com/BABAR-TAHSEEN55/ralph/internal/config"
	"github.com/BABAR-TAHSEEN55/ralph/internal/store"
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

func InitRDBTracking(rules []config.RDBSnapshot, onDue func()) {
	for _, rdb := range rules {
		tracker := NewSnapShotTracker(&rdb)
		// We will have more than 2 tracking that's why global management
		trackers = append(trackers, tracker)

		go func() {
			defer tracker.timeLapsed.Stop()

			for range tracker.timeLapsed.C {
				// keys is incremented by set() under DB.mu, so read/reset it under DB.mu too
				store.DB.Mu.Lock()
				changed := tracker.keys
				tracker.keys = 0
				store.DB.Mu.Unlock()

				slog.Info("RDB check", "keys_changed", changed, "keys_required", tracker.rdb.KeysChanged)
				if changed >= tracker.rdb.KeysChanged {
					onDue()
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
func SaveRDB(dir, name string, data map[string]*store.Key) error {
	fp := path.Join(dir, name)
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

	store.DB.Mu.Lock()
	defer store.DB.Mu.Unlock()
	if err := gob.NewDecoder(f).Decode(&store.DB.Store); err != nil && err != io.EOF {
		return err
	}
	// Decode wrote straight into the map, so count the total again
	store.DB.Mem = 0
	for name, key := range store.DB.Store {
		store.DB.Mem += key.ApproxMemUsage(name)
	}
	slog.Info("memory", "bytes", store.DB.Mem)
	return nil
}
