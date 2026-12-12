package command

import (
	"fmt"
	"net"

	"github.com/BABAR-TAHSEEN55/ralph/internal/resp"
)

type Handler func(*resp.Value, *GlobalAppState) *resp.Value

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

func Handle(conn net.Conn, v *resp.Value, state *GlobalAppState) *resp.Value {
	if v == nil || len(v.Array) == 0 {
		errReply := &resp.Value{Type: resp.Error, Err: "ERR Invalid arguments"}
		w := resp.NewWriter(conn)
		w.Write(errReply)
		_ = w.Flush()
		return errReply
	}
	cmd := v.Command()
	handler, ok := Handlers[cmd]
	if !ok {
		fmt.Println("Invalid command ", cmd)
		// NewWriter(conn).Write(&Value{Type: Error, err: "ERR unknown command '" + cmd + "'"})
		w := resp.NewWriter(conn)
		w.Write(&resp.Value{Type: resp.Error, Err: "ERR unknown command " + cmd})
		_ = w.Flush()
		return &resp.Value{Type: resp.Error, Err: "ERR Invalid arguments"}
	}
	// Inside MULTI, commands are only stored. EXEC runs them later.
	if state.tx != nil && cmd != "MULTI" && cmd != "EXEC" && cmd != "DISCARD" {
		state.tx.cmds = append(state.tx.cmds, &TxCommands{V: v, handler: handler})
		queued := &resp.Value{Type: resp.String, String: "QUEUED"}
		w := resp.NewWriter(conn)
		w.Write(queued)
		_ = w.Flush()
		return queued
	}

	reply := handler(v, state)
	w := resp.NewWriter(conn)
	w.Write(reply)
	_ = w.Flush()
	return reply

}
