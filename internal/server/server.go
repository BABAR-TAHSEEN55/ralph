package server

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"net"

	"github.com/BABAR-TAHSEEN55/ralph/internal/command"
	"github.com/BABAR-TAHSEEN55/ralph/internal/resp"
)

func ListenAndServe(state *command.GlobalAppState) {
	l, err := net.Listen("tcp", ":6379")
	slog.Info("listening on :6379")
	if err != nil {
		slog.Error("failed to listen", "error", err)
		return
	}
	defer l.Close()

	for {
		conn, err := l.Accept()
		if err != nil {
			panic(err)
		}
		go handle(conn, state)
	}
}

func handle(conn net.Conn, state *command.GlobalAppState) {

	defer conn.Close()
	client := &command.Client{Conn: conn}
	defer state.RemoveClient(client)

	r := bufio.NewReader(conn)
	for {
		// Cuz array is what the client would be sending
		v := resp.Value{Type: resp.Array}
		if err := v.ReadArray(r); err != nil {
			if err != io.EOF {
				fmt.Println("client error:", err)
			}
			return
		}
		// helpers.Handle(conn, &v)
		command.Handle(client, &v, state)

		// if _, err := conn.Write([]byte(v.Reply(v.Array))); err != nil {
		// 	return
		// }
	}
}
