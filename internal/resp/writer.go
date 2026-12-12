package resp

import (
	"bufio"
	"io"
	"strconv"
)

type Writer struct {
	writer io.Writer
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{writer: bufio.NewWriter(w)}
}

func (w *Writer) Write(v *Value) {
	if v == nil {
		return
	}
	var reply string
	switch v.Type {
	case String:
		reply = "+" + v.String + "\r\n"
	case Error:
		reply = "-" + v.Err + "\r\n"
	case Null:
		reply = "$-1\r\n"
	case Bulk:
		reply = "$" + strconv.Itoa(len(v.Bulk)) + "\r\n" + v.Bulk + "\r\n"
	case Integer:
		reply = ":" + strconv.Itoa(v.Integer) + "\r\n"
	case Array:
		reply = "*" + strconv.Itoa(len(v.Array)) + "\r\n"
		_, _ = w.writer.Write([]byte(reply))
		for i := range v.Array {
			w.Write(&v.Array[i])
		}
		// if flusher, ok := w.writer.(interface{ Flush() error }); ok {
		// 	_ = flusher.Flush()
		// }
		return
	default:
		reply = "-ERR unknown type\r\n"
	}
	_, _ = w.writer.Write([]byte(reply))
	// if flusher, ok := w.writer.(interface{ Flush() error }); ok {
	// 	_ = flusher.Flush()
	// }
}

func (w *Writer) Flush() error {
	if flusher, ok := w.writer.(interface{ Flush() error }); ok {
		return flusher.Flush()
	}
	return nil

}
