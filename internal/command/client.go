package command

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"time"

	"github.com/BABAR-TAHSEEN55/ralph/internal/resp"
)

type Client struct {
	Conn net.Conn
	tx   *Transaction
	feed chan string
}

func monitor(c *Client, _ *resp.Value, s *GlobalAppState) *resp.Value {

	// Monitor isn't allowed in transactions
	if c.tx != nil {
		return &resp.Value{Type: resp.Error, Err: "ERR MONITOR is not allowed in MULTI"}
	}
	// cuz we are dealing with maps and they are't secured
	s.monMu.Lock()
	defer s.monMu.Unlock()
	if c.feed != nil {
		return nil
	}
	c.feed = make(chan string, 1024)
	c.feed <- "+OK\r\n"
	// Add this client to the shared set (the map itself is created once in NewGlobalAppState)
	s.monitors[c] = struct{}{}

	go func(feed chan string) {
		for line := range feed {
			if _, err := io.WriteString(c.Conn, line); err != nil {
				c.Conn.Close()
				return
			}
		}
	}(c.feed)
	return nil
}

func (s *GlobalAppState) RemoveClient(c *Client) {
	s.monMu.Lock()
	defer s.monMu.Unlock()

	if _, ok := s.monitors[c]; ok {
		delete(s.monitors, c)
		close(c.feed)
	}
}

func (s *GlobalAppState) feedMonitors(from *Client, v *resp.Value) {
	s.monMu.Lock()
	defer s.monMu.Unlock()

	if len(s.monitors) == 0 {
		return
	}

	now := time.Now()
	line := fmt.Sprintf("+%d.%06d [0 %s]", now.Unix(), now.Nanosecond()/1000, from.Conn.RemoteAddr())
	for _, arg := range v.Array {
		line += " " + strconv.Quote(arg.Bulk)
	}
	line += "\r\n"

	for m := range s.monitors {
		select {
		case m.feed <- line:
		default:
			m.Conn.Close()
		}
	}
}
