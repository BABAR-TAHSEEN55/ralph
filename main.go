package main

import "net"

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

}
