package command

import (
	"fmt"

	"github.com/BABAR-TAHSEEN55/ralph/internal/resp"
)

type Handler func(*Client, *resp.Value, *GlobalAppState) *resp.Value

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

	"MONITOR": monitor,
}

func Handle(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	if v == nil || len(v.Array) == 0 {
		errReply := &resp.Value{Type: resp.Error, Err: "ERR Invalid arguments"}
		w := resp.NewWriter(c.Conn)
		w.Write(errReply)
		_ = w.Flush()
		return errReply
	}
	cmd := v.Command()
	handler, ok := Handlers[cmd]
	if !ok {
		fmt.Println("Invalid command ", cmd)

		w := resp.NewWriter(c.Conn)
		w.Write(&resp.Value{Type: resp.Error, Err: "ERR unknown command " + cmd})
		_ = w.Flush()
		return &resp.Value{Type: resp.Error, Err: "ERR Invalid arguments"}
	}

	if cmd != "MONITOR" {
		state.feedMonitors(c, v)
	}

	if c.tx != nil && cmd != "MULTI" && cmd != "EXEC" && cmd != "DISCARD" && cmd != "MONITOR" {
		c.tx.cmds = append(c.tx.cmds, &TxCommands{V: v, handler: handler})
		queued := &resp.Value{Type: resp.String, String: "QUEUED"}
		w := resp.NewWriter(c.Conn)
		w.Write(queued)
		_ = w.Flush()
		return queued
	}

	reply := handler(c, v, state)
	w := resp.NewWriter(c.Conn)
	w.Write(reply)
	_ = w.Flush()
	return reply

}
