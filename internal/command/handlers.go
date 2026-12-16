package command

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strconv"
	"time"

	"github.com/BABAR-TAHSEEN55/ralph/internal/config"
	"github.com/BABAR-TAHSEEN55/ralph/internal/persistence"
	"github.com/BABAR-TAHSEEN55/ralph/internal/policies"
	"github.com/BABAR-TAHSEEN55/ralph/internal/resp"
	"github.com/BABAR-TAHSEEN55/ralph/internal/store"
)

func get(_ *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	args := v.Array[1:]
	if len(args) != 1 {
		return &resp.Value{Type: resp.Error, Err: "ERR Invalid number of arguments for 'GET'"}
	}
	name := args[0].Bulk

	store.DB.Mu.Lock()
	defer store.DB.Mu.Unlock()
	val, ok := store.Lookup(name)

	if !ok {
		return &resp.Value{Type: resp.Null}
	}
	return &resp.Value{Type: resp.Bulk, Bulk: val.V}
}

func command(_ *Client, v *resp.Value, _ *GlobalAppState) *resp.Value {
	return &resp.Value{Type: resp.String, String: "OK"}
}

func del(_ *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	args := v.Array[1:]

	if len(args) < 1 {
		return &resp.Value{Type: resp.Error, Err: "ERR Invalid number of arguments for method 'DELETE'"}
	}
	store.DB.Mu.Lock()
	defer store.DB.Mu.Unlock()
	var n int

	for _, args := range args {
		key := args.Bulk
		if item, ok := store.DB.Store[key]; ok {
			store.DB.Mem -= item.ApproxMemUsage(key)
			delete(store.DB.Store, key)
			n++
		}

	}
	slog.Info("memory", "bytes", store.DB.Mem)
	return &resp.Value{Type: resp.Integer, Integer: n}

}
func set(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	args := v.Array[1:]
	// if len(args) > 2 {
	if len(args) != 2 {
		return &resp.Value{Type: resp.Error, Err: "ERR Invalid number of arguments for method 'SET'"}
	}

	key := args[0].Bulk
	val := args[1].Bulk

	store.DB.Mu.Lock()
	defer store.DB.Mu.Unlock()

	item := &store.Key{V: val}
	newMem := store.DB.Mem + item.ApproxMemUsage(key)
	if old, ok := store.DB.Store[key]; ok {
		newMem -= old.ApproxMemUsage(key)
	}

	// MaxMem 0 means no limit
	for state.config.MaxMem > 0 && newMem > state.config.MaxMem {
		// a value that can never fit must not empty the database
		if item.ApproxMemUsage(key) > state.config.MaxMem {
			return &resp.Value{Type: resp.Error, Err: "OOM command not allowed when used memory > 'maxmemory'"}
		}
		if err := EvictKeys(c, v, state, newMem-store.DB.Mem); err != nil {
			return &resp.Value{Type: resp.Error, Err: err.Error()}
		}
		// eviction changed Mem, and may have removed this key
		newMem = store.DB.Mem + item.ApproxMemUsage(key)
		if old, ok := store.DB.Store[key]; ok {
			newMem -= old.ApproxMemUsage(key)
		}
	}

	store.DB.Store[key] = item
	store.DB.Mem = newMem
	slog.Info("memory", "bytes", store.DB.Mem)

	// Written while DB.mu is held so the AOF keeps the same order as the DB updates
	if state.aof != nil && state.aof.W != nil {
		state.aof.W.Write(v)
		// Write no longer flushes, so push the buffered AOF entry to the file
		// if err := state.aof.w.Flush(); err != nil {
		// 	fmt.Println("AOF flush error:", err)
		// }
		if state.aof.Config.AOFSync == config.Always {
			if err := state.aof.W.Flush(); err != nil {
				fmt.Println("AOF flush error:", err)
			}

		}
	}

	if len(state.config.Rdb) > 0 {
		persistence.IncrRDBTrackers()
	}
	return &resp.Value{Type: resp.String, String: "OK"}
}

func ping(c *Client, v *resp.Value, _ *GlobalAppState) *resp.Value {
	// 	args := v.Array[1:]
	// 	fmt.Println("DEBUG", args)
	// 	if len(args) != 1 {
	// 		return &Value{Type: Error, err: "ERR Invalid number of arguments for method 'PING'"}
	// 	}
	//
	// 	name := args[0].bulk
	// 	_, _ = DB.store[name]
	return &resp.Value{Type: resp.String, String: "PONG"}
}

func echo(c *Client, v *resp.Value, _ *GlobalAppState) *resp.Value {
	args := v.Array[1:]
	fmt.Println(args)
	if len(args) != 1 {
		// return &Value{Type: Error, err: "ERR Invalid number of arguments for 'GET'"}
		return &resp.Value{Type: resp.Error, Err: "ERR Invalid number of arguments for 'ECHO'"}
	}
	name := args[0].Bulk

	store.DB.Mu.RLock()
	val, _ := store.DB.Store[name]
	store.DB.Mu.RUnlock()
	fmt.Println("Assigned Value: ", val)
	return &resp.Value{Type: resp.Bulk, Bulk: name}
}

// SAVE: blocks writers while the live DB is written to disk
func save(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	store.DB.Mu.RLock()
	err := persistence.SaveRDB(state.config.DirName, state.config.RdbFileName, store.DB.Store)
	store.DB.Mu.RUnlock()
	if err != nil {
		return &resp.Value{Type: resp.Error, Err: "ERR " + err.Error()}
	}
	return &resp.Value{Type: resp.String, String: "OK"}
}

//TODO: Use channels and make your redis actually single threaded a setting or something that does this would be cool

func bgSave(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	store.DB.Mu.Lock()
	if state.bgSaveRunning {
		store.DB.Mu.Unlock()
		return &resp.Value{Type: resp.Error, Err: "ERR Background save already in progress"}
	}
	state.bgSaveRunning = true
	snapshot := maps.Clone(store.DB.Store)
	slog.Info("Cloning is successful", "keys", len(snapshot))
	store.DB.Mu.Unlock()

	go func() {
		if err := persistence.SaveRDB(state.config.DirName, state.config.RdbFileName, snapshot); err != nil {
			slog.Error("BGSAVE failed", "error", err)
		}
		store.DB.Mu.Lock()
		state.bgSaveRunning = false
		// state.dbCopy = nil
		snapshot = nil
		store.DB.Mu.Unlock()
	}()

	return &resp.Value{Type: resp.String, String: "Background saving started"}
}

func dbsize(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	if len(v.Array) != 1 {
		return &resp.Value{Type: resp.Error, Err: "ERR wrong number of arguments for 'DBSIZE'"}
	}
	store.DB.Mu.RLock()
	size := len(store.DB.Store)
	defer store.DB.Mu.RUnlock()

	slog.Info("dbsize", "keys", size)
	return &resp.Value{Type: resp.Integer, Integer: size}
}

func FlushDB(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	store.DB.Mu.Lock()
	defer store.DB.Mu.Unlock()
	store.DB.Store = map[string]*store.Key{}
	store.DB.Mem = 0
	return &resp.Value{Type: resp.String, String: "OK"}
}

func expire(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	args := v.Array[1:]
	if len(args) != 2 {
		return &resp.Value{Type: resp.Error, Err: "ERR wrong number of arguments for 'EXPIRE'"}
	}
	k := args[0].Bulk

	expSecs, err := strconv.Atoi(args[1].Bulk)
	if err != nil {
		return &resp.Value{Type: resp.Error, Err: "ERR value is not an integer or out of range"}
	}

	store.DB.Mu.Lock()
	defer store.DB.Mu.Unlock()
	item, ok := store.Lookup(k)
	if !ok {
		return &resp.Value{Type: resp.Integer, Integer: 0}
	}

	item.Exp = time.Now().Add(time.Second * time.Duration(expSecs))

	return &resp.Value{Type: resp.Integer, Integer: 1}
}

func ttl(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	args := v.Array[1:]
	if len(args) != 1 {
		return &resp.Value{Type: resp.Error, Err: "ERR wrong number of arguments for 'TTL'"}
	}

	store.DB.Mu.Lock()
	defer store.DB.Mu.Unlock()
	key, ok := store.Lookup(args[0].Bulk)
	if !ok {
		return &resp.Value{Type: resp.Integer, Integer: -2}
	}
	if key.Exp.IsZero() {
		return &resp.Value{Type: resp.Integer, Integer: -1}
	}

	remaining := int(time.Until(key.Exp).Round(time.Second) / time.Second)

	return &resp.Value{Type: resp.Integer, Integer: remaining}
}
func bgrewriteAOF(_ *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	//background work
	go func() {
		slog.Info("AOF rewrite started!")
		store.DB.Mu.Lock()

		cp := make(map[string]*store.Key)
		cp = maps.Clone(store.DB.Store)
		err := state.aof.Rewrite(cp)
		if err != nil {
			state.lastSavedStatus = SaveFailed
		} else {

			state.lastSavedStatus = SaveOK
		}
		state.lastSaveTime = time.Now()
		defer store.DB.Mu.Unlock()

	}()
	return &resp.Value{Type: resp.String, String: "Background compaction started!"}
}

// TODO: Write eviction policies

func EvictKeys(c *Client, v *resp.Value, state *GlobalAppState, requireMem int) error {
	switch state.config.Eviction {
	case config.AllKeysRandom:
		return policies.AllRandomEvict(state.config, requireMem)
	case config.AllKeysLFU:
		return policies.AllKeysLFU(state.config, requireMem)
	case config.AllKeysLRU:
		return policies.AllKeysLRU(state.config, requireMem)
	default:
		return errors.New("OOM command not allowed when used memory > 'maxmemory'")
	}
}

//TODO: Check the Data race condition
