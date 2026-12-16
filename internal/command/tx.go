package command

import (
	"github.com/BABAR-TAHSEEN55/ralph/internal/resp"
)

type Transaction struct {
	cmds []*TxCommands
}

type TxCommands struct {
	V       *resp.Value
	handler Handler
}

// INFO :Why not pointer here we'll be appending?
func NewTrasaction() *Transaction {
	return &Transaction{}
}

func mutli(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	if c.tx != nil {
		return &resp.Value{Type: resp.Error, Err: "ERR , Nested multi are not allowed!"}
	}
	c.tx = NewTrasaction()

	return &resp.Value{Type: resp.String, String: "OK"}
}

func _exec(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	if c.tx == nil {
		return &resp.Value{Type: resp.Error, Err: "ERR EXEC without MULTI"}
	}

	replies := make([]resp.Value, len(c.tx.cmds))

	for i, cmd := range c.tx.cmds {
		reply := cmd.handler(c, cmd.V, state)
		replies[i] = *reply
	}
	c.tx = nil

	return &resp.Value{Type: resp.Array, Array: replies}
}

func discard(c *Client, v *resp.Value, state *GlobalAppState) *resp.Value {
	if c.tx == nil {
		return &resp.Value{Type: resp.Error, Err: "ERR DISCARD without MULTI"}
	}
	c.tx = nil
	return &resp.Value{Type: resp.String, String: "OK"}
}
