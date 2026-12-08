package main

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"net"

	"github.com/BABAR-TAHSEEN55/ralph/config"
)

func handle(conn net.Conn, state *GlobalAppState) {

	defer conn.Close()

	r := bufio.NewReader(conn)
	for {
		// Cuz array is what the client would be sending
		v := Value{Type: Array}
		if err := v.ReadArray(r); err != nil {
			if err != io.EOF {
				fmt.Println("client error:", err)
			}
			return
		}
		// helpers.Handle(conn, &v)
		Handle(conn, &v, state)

		// if _, err := conn.Write([]byte(v.Reply(v.Array))); err != nil {
		// 	return
		// }
	}
}

func main() {
	slog.Info("Reading Conf file...")

	conf := config.ReadConf("./redis.conf")
	state := NewGlobalAppState(conf)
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

type GlobalAppState struct {
	config *config.Config
	aof    *Aof
}

func NewGlobalAppState(conf *config.Config) *GlobalAppState {
	state := GlobalAppState{
		config: conf,
	}
	if conf.AOFEnabled {
		state.aof = NewAOF(conf)
	}
	return &state
}
