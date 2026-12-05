package main

import (
	"io"
	"net"
	"strconv"
)

type ValueType string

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

func (v *Value) readArray(reader io.Reader) {
	buff := make([]byte, 1024)
	reader.Read(buff)
	arrlen, err := strconv.Atoi(string(buff[1])) // *3\r\n -> * -> 0 , 1->3 2->\r 3-> \n
	if err != nil {
		return
	}

}

func main() {

	l, err := net.Listen("tcp", ":6379")
	if err != nil {
		panic(err)
	}
	defer l.Close()
	conn, err := l.Accept()
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	// buff := make([]byte, 1024) //1 KB -> For 1MB -> 1024 * 1024

	for {

		// conn.Read(buff)
		// fmt.Println(string(buff))
		// // fmt.Printf("%T", buff)

		v := Value{Type: ARRAY}
		v.readArray(conn)
		conn.Write([]byte("+OK\r\n"))
	}

}
