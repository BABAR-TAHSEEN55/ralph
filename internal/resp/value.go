package resp

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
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
	Bulk    string
	Integer int
	String  string
	Array   []Value
	Err     string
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

	return Value{Type: Bulk, Bulk: string(bulkBuff[:n])}, nil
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
	return strings.ToUpper(v.Array[0].Bulk)
}
