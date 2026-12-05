package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
)

type ValueType string

// Formats
const (
	ARRAY   ValueType = "*"
	BULK    ValueType = "$"
	STRING  ValueType = "+"
	INTEGER ValueType = ":"
)

type Value struct {
	Type    ValueType
	bulk    string
	integer int
	string  string
	array   []Value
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

func (v *Value) readArray(r *bufio.Reader) error {
	arrlen, err := readLength(r, ARRAY)
	if err != nil {
		return err
	}
	for range arrlen {
		bulk, err := v.readBulk(r)
		if err != nil {
			return err
		}
		v.array = append(v.array, bulk)
	}
	fmt.Println(v.array)
	return nil
}

func (v *Value) readBulk(r *bufio.Reader) (Value, error) {
	n, err := readLength(r, BULK)
	if err != nil {
		return Value{}, err
	}
	bulkBuff := make([]byte, n+2)
	if _, err := io.ReadFull(r, bulkBuff); err != nil {
		return Value{}, err
	}

	return Value{Type: BULK, bulk: string(bulkBuff[:n])}, nil
}

func (v *Value) reply(args []Value) string {

	if len(args) == 0 {
		return "-ERR no arguments provided\r\n"
	}
	switch strings.ToLower(args[0].bulk) {
	case "ping":
		return "+PONG\r\n"
	case "echo":
		msg := args[1].bulk
		return "+" + msg + "\r\n"

	default:
		return "-ERR unknown command\r\n"
	}
}
func handle(conn net.Conn) {
	defer conn.Close()

	r := bufio.NewReader(conn)
	for {
		v := Value{Type: ARRAY}
		if err := v.readArray(r); err != nil {
			if err != io.EOF {
				fmt.Println("client error:", err)
			}
			return
		}
		if _, err := conn.Write([]byte(v.reply(v.array))); err != nil {
			return
		}
	}
}

func main() {

	l, err := net.Listen("tcp", ":6379")
	if err != nil {
		panic(err)
	}
	defer l.Close()

	for {
		conn, err := l.Accept()
		if err != nil {
			panic(err)
		}
		go handle(conn)
	}
}
