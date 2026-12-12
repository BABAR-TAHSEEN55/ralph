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

func mutli(v *resp.Value, state *GlobalAppState) *resp.Value {
	if state.tx != nil {
		return &resp.Value{Type: resp.Error, Err: "ERR , Nested multi are not allowed!"}
	}
	state.tx = NewTrasaction()

	return &resp.Value{Type: resp.String, String: "OK"}
}

func _exec(v *resp.Value, state *GlobalAppState) *resp.Value {
	if state.tx == nil {
		return &resp.Value{Type: resp.Error, Err: "ERR EXEC without MULTI"}
	}

	replies := make([]resp.Value, len(state.tx.cmds))

	for i, cmd := range state.tx.cmds {
		reply := cmd.handler(cmd.V, state)
		replies[i] = *reply
	}
	state.tx = nil

	return &resp.Value{Type: resp.Array, Array: replies}
}

func discard(v *resp.Value, state *GlobalAppState) *resp.Value {
	if state.tx == nil {
		return &resp.Value{Type: resp.Error, Err: "ERR DISCARD without MULTI"}
	}
	state.tx = nil
	return &resp.Value{Type: resp.String, String: "OK"}
}
