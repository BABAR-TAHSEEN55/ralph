package main

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"time"

	"net"
	"strconv"
	"strings"

	"github.com/BABAR-TAHSEEN55/ralph/config"
)

type ValueType string

// Formats
const (
	Array   ValueType = "*"
	Bulk    ValueType = "$"
	String  ValueType = "+"
	Integer ValueType = ":"
	Error   ValueType = "-"
	Null    ValueType = "_"
)

type Value struct {
	Type    ValueType
	bulk    string
	integer int
	string  string
	Array   []Value
	err     string
}

func readLength(r *bufio.Reader, prefix ValueType) (int, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return 0, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if !strings.HasPrefix(line, string(prefix)) {
		return 0, fmt.Errorf("expected %q, got %q", prefix, line)
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, fmt.Errorf("negative length %d", n)
	}
	return n, nil
}

func (v *Value) ReadArray(r *bufio.Reader) error {
	arrlen, err := readLength(r, Array)
	if err != nil {
		return err
	}
	for range arrlen {
		bulk, err := v.readBulk(r)
		if err != nil {
			return err
		}
		v.Array = append(v.Array, bulk)
	}
	fmt.Println(v.Array)
	return nil
}

func (v *Value) readBulk(r *bufio.Reader) (Value, error) {
	n, err := readLength(r, Bulk)
	if err != nil {
		return Value{}, err
	}
	bulkBuff := make([]byte, n+2)
	if _, err := io.ReadFull(r, bulkBuff); err != nil {
		return Value{}, err
	}

	return Value{Type: Bulk, bulk: string(bulkBuff[:n])}, nil
}

// func (v *Value) Reply(args []Value) string {
// 	if len(args) == 0 {
// 		return "-ERR no arguments provided\r\n"
// 	}
// 	switch strings.ToLower(args[0].bulk) {
// 	case "ping":
// 		return "+PONG\r\n"
// 	case "echo":
// 		if len(args) < 2 {
// 			return "-ERR wrong number of arguments for 'echo'\r\n"
// 		}
// 		msg := args[1].bulk
// 		return "+" + msg + "\r\n"
// 	default:
// 		return "-ERR unknown command\r\n"
// 	}
// }

// Command returns the upper-cased command name, e.g. "SET".
func (v *Value) Command() string {
	if len(v.Array) == 0 {
		return ""
	}
	return strings.ToUpper(v.Array[0].bulk)
}

type Handler func(*Value, *GlobalAppState) *Value

var Handlers = map[string]Handler{
	"GET":          get,
	"COMMAND":      command,
	"SET":          set,
	"PING":         ping,
	"ECHO":         echo,
	"DEL":          del,
	"SAVE":         save,
	"BGSAVE":       bgSave,
	"DBSIZE":       dbsize,
	"FLUSHDB":      FlushDB,
	"TTL":          ttl,
	"EXPIRE":       expire,
	"BGREWRITEAOF": bgrewriteAOF,

	"MULTI":   mutli,
	"EXEC":    _exec,
	"DISCARD": discard,
}

func Handle(conn net.Conn, v *Value, state *GlobalAppState) *Value {
	if v == nil || len(v.Array) == 0 {
		errReply := &Value{Type: Error, err: "ERR Invalid arguments"}
		w := NewWriter(conn)
		w.Write(errReply)
		_ = w.Flush()
		return errReply
	}
	cmd := v.Command()
	handler, ok := Handlers[cmd]
	if !ok {
		fmt.Println("Invalid command ", cmd)
		// NewWriter(conn).Write(&Value{Type: Error, err: "ERR unknown command '" + cmd + "'"})
		w := NewWriter(conn)
		w.Write(&Value{Type: Error, err: "ERR unknown command " + cmd})
		_ = w.Flush()
		return &Value{Type: Error, err: "ERR Invalid arguments"}
	}
	// Inside MULTI, commands are only stored. EXEC runs them later.
	if state.tx != nil && cmd != "MULTI" && cmd != "EXEC" && cmd != "DISCARD" {
		state.tx.cmds = append(state.tx.cmds, &TxCommands{V: v, handler: handler})
		queued := &Value{Type: String, string: "QUEUED"}
		w := NewWriter(conn)
		w.Write(queued)
		_ = w.Flush()
		return queued
	}

	reply := handler(v, state)
	w := NewWriter(conn)
	w.Write(reply)
	_ = w.Flush()
	return reply

}

type Writer struct {
	writer io.Writer
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{writer: bufio.NewWriter(w)}
}

func (w *Writer) Write(v *Value) {
	if v == nil {
		return
	}
	var reply string
	switch v.Type {
	case String:
		reply = "+" + v.string + "\r\n"
	case Error:
		reply = "-" + v.err + "\r\n"
	case Null:
		reply = "$-1\r\n"
	case Bulk:
		reply = "$" + strconv.Itoa(len(v.bulk)) + "\r\n" + v.bulk + "\r\n"
	case Integer:
		reply = ":" + strconv.Itoa(v.integer) + "\r\n"
	case Array:
		reply = "*" + strconv.Itoa(len(v.Array)) + "\r\n"
		_, _ = w.writer.Write([]byte(reply))
		for i := range v.Array {
			w.Write(&v.Array[i])
		}
		// if flusher, ok := w.writer.(interface{ Flush() error }); ok {
		// 	_ = flusher.Flush()
		// }
		return
	default:
		reply = "-ERR unknown type\r\n"
	}
	_, _ = w.writer.Write([]byte(reply))
	// if flusher, ok := w.writer.(interface{ Flush() error }); ok {
	// 	_ = flusher.Flush()
	// }
}

func (w *Writer) Flush() error {
	if flusher, ok := w.writer.(interface{ Flush() error }); ok {
		return flusher.Flush()
	}
	return nil

}

func get(v *Value, state *GlobalAppState) *Value {
	args := v.Array[1:]
	if len(args) != 1 {
		return &Value{Type: Error, err: "ERR Invalid number of arguments for 'GET'"}
	}
	name := args[0].bulk

	DB.mu.Lock()
	defer DB.mu.Unlock()
	val, ok := lookup(name)

	if !ok {
		return &Value{Type: Null}
	}
	return &Value{Type: Bulk, bulk: val.V}
}

// Helper
func lookup(name string) (*Key, bool) {
	key, ok := DB.store[name]
	if !ok {
		return nil, false
	}
	if !key.Exp.IsZero() && !time.Now().Before(key.Exp) {
		DB.mem -= key.approxMemUsage(name)
		delete(DB.store, name)
		return nil, false
	}
	return key, true
}

func command(v *Value, _ *GlobalAppState) *Value {
	return &Value{Type: String, string: "OK"}
}

func del(v *Value, state *GlobalAppState) *Value {
	args := v.Array[1:]

	if len(args) < 1 {
		return &Value{Type: Error, err: "ERR Invalid number of arguments for method 'DELETE'"}
	}
	DB.mu.Lock()
	defer DB.mu.Unlock()
	var n int

	for _, args := range args {
		key := args.bulk
		if item, ok := DB.store[key]; ok {
			DB.mem -= item.approxMemUsage(key)
			delete(DB.store, key)
			n++
		}

	}
	slog.Info("memory", "bytes", DB.mem)
	return &Value{Type: Integer, integer: n}

}
func set(v *Value, state *GlobalAppState) *Value {
	args := v.Array[1:]
	// if len(args) > 2 {
	if len(args) != 2 {
		return &Value{Type: Error, err: "ERR Invalid number of arguments for method 'SET'"}
	}

	key := args[0].bulk
	val := args[1].bulk

	DB.mu.Lock()
	if old, ok := DB.store[key]; ok {
		DB.mem -= old.approxMemUsage(key)
	}
	item := &Key{V: val}
	DB.store[key] = item

	DB.mem += item.approxMemUsage(key)
	slog.Info("memory", "bytes", DB.mem)

	// Written while DB.mu is held so the AOF keeps the same order as the DB updates
	if state.aof != nil && state.aof.w != nil {
		state.aof.w.Write(v)
		// Write no longer flushes, so push the buffered AOF entry to the file
		// if err := state.aof.w.Flush(); err != nil {
		// 	fmt.Println("AOF flush error:", err)
		// }
		if state.aof.config.AOFSync == config.Always {
			if err := state.aof.w.Flush(); err != nil {
				fmt.Println("AOF flush error:", err)
			}

		}
	}

	if len(state.config.Rdb) > 0 {
		IncrRDBTrackers()
	}
	DB.mu.Unlock()

	return &Value{Type: String, string: "OK"}
}

func ping(v *Value, _ *GlobalAppState) *Value {
	// 	args := v.Array[1:]
	// 	fmt.Println("DEBUG", args)
	// 	if len(args) != 1 {
	// 		return &Value{Type: Error, err: "ERR Invalid number of arguments for method 'PING'"}
	// 	}
	//
	// 	name := args[0].bulk
	// 	_, _ = DB.store[name]
	return &Value{Type: String, string: "PONG"}
}

func echo(v *Value, _ *GlobalAppState) *Value {
	args := v.Array[1:]
	fmt.Println(args)
	if len(args) != 1 {
		// return &Value{Type: Error, err: "ERR Invalid number of arguments for 'GET'"}
		return &Value{Type: Error, err: "ERR Invalid number of arguments for 'ECHO'"}
	}
	name := args[0].bulk

	DB.mu.RLock()
	val, _ := DB.store[name]
	DB.mu.RUnlock()
	fmt.Println("Assigned Value: ", val)
	return &Value{Type: Bulk, bulk: name}
}

// SAVE: blocks writers while the live DB is written to disk
func save(v *Value, state *GlobalAppState) *Value {
	DB.mu.RLock()
	err := SaveRDB(state, DB.store)
	DB.mu.RUnlock()
	if err != nil {
		return &Value{Type: Error, err: "ERR " + err.Error()}
	}
	return &Value{Type: String, string: "OK"}
}

//TODO: Use channels and make your redis actually single threaded a setting or something that does this would be cool

func bgSave(v *Value, state *GlobalAppState) *Value {
	DB.mu.Lock()
	if state.bgSaveRunning {
		DB.mu.Unlock()
		return &Value{Type: Error, err: "ERR Background save already in progress"}
	}
	state.bgSaveRunning = true
	snapshot := maps.Clone(DB.store)
	slog.Info("Cloning is successful", snapshot)
	DB.mu.Unlock()

	go func() {
		if err := SaveRDB(state, snapshot); err != nil {
			slog.Error("BGSAVE failed", "error", err)
		}
		DB.mu.Lock()
		state.bgSaveRunning = false
		// state.dbCopy = nil
		snapshot = nil
		DB.mu.Unlock()
	}()

	return &Value{Type: String, string: "Background saving started"}
}

func dbsize(v *Value, state *GlobalAppState) *Value {
	if len(v.Array) != 1 {
		return &Value{Type: Error, err: "ERR wrong number of arguments for 'DBSIZE'"}
	}
	DB.mu.RLock()
	size := len(DB.store)
	defer DB.mu.RUnlock()

	slog.Info("dbsize", "keys", size)
	return &Value{Type: Integer, integer: size}
}

func FlushDB(v *Value, state *GlobalAppState) *Value {
	DB.mu.Lock()
	defer DB.mu.Unlock()
	DB.store = map[string]*Key{}
	DB.mem = 0
	return &Value{Type: String, string: "OK"}
}

func expire(v *Value, state *GlobalAppState) *Value {
	args := v.Array[1:]
	if len(args) != 2 {
		return &Value{Type: Error, err: "ERR wrong number of arguments for 'EXPIRE'"}
	}
	k := args[0].bulk

	expSecs, err := strconv.Atoi(args[1].bulk)
	if err != nil {
		return &Value{Type: Error, err: "ERR value is not an integer or out of range"}
	}

	DB.mu.Lock()
	defer DB.mu.Unlock()
	item, ok := lookup(k)
	if !ok {
		return &Value{Type: Integer, integer: 0}
	}

	item.Exp = time.Now().Add(time.Second * time.Duration(expSecs))

	return &Value{Type: Integer, integer: 1}
}

func ttl(v *Value, state *GlobalAppState) *Value {
	args := v.Array[1:]
	if len(args) != 1 {
		return &Value{Type: Error, err: "ERR wrong number of arguments for 'TTL'"}
	}

	DB.mu.Lock()
	defer DB.mu.Unlock()
	key, ok := lookup(args[0].bulk)
	if !ok {
		return &Value{Type: Integer, integer: -2}
	}
	if key.Exp.IsZero() {
		return &Value{Type: Integer, integer: -1}
	}

	remaining := int(time.Until(key.Exp).Round(time.Second) / time.Second)

	return &Value{Type: Integer, integer: remaining}
}
func bgrewriteAOF(v *Value, state *GlobalAppState) *Value {
	//background work
	go func() {
		slog.Info("AOF rewrite started!")
		DB.mu.Lock()

		cp := make(map[string]*Key)
		cp = maps.Clone(DB.store)
		err := state.aof.rewrite(cp)
		if err != nil {
			state.lastSavedStatus = SaveFailed
		} else {

			state.lastSavedStatus = SaveOK
		}
		state.lastSaveTime = time.Now()
		defer DB.mu.Unlock()

	}()
	return &Value{Type: String, string: "Background compaction started!"}
}

func mutli(v *Value, state *GlobalAppState) *Value {
	if state.tx != nil {
		return &Value{Type: Error, err: "ERR , Nested multi are not allowed!"}
	}
	state.tx = NewTrasaction()

	return &Value{Type: String, string: "OK"}
}

func _exec(v *Value, state *GlobalAppState) *Value {
	if state.tx == nil {
		return &Value{Type: Error, err: "ERR EXEC without MULTI"}
	}

	replies := make([]Value, len(state.tx.cmds))

	for i, cmd := range state.tx.cmds {
		reply := cmd.handler(cmd.V, state)
		replies[i] = *reply
	}
	state.tx = nil

	return &Value{Type: Array, Array: replies}
}

func discard(v *Value, state *GlobalAppState) *Value {
	if state.tx == nil {
		return &Value{Type: Error, err: "ERR DISCARD without MULTI"}
	}
	state.tx = nil
	return &Value{Type: String, string: "OK"}
}

//TODO: Write eviction policies
func evictKeys(v *Value, state *GlobalAppState) {}

//TODO: Check the Data race condition
