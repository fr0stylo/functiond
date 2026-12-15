package protocol

import (
	"bufio"
	"io"

	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"
)

func WriteMessage(w io.Writer, m proto.Message) error {
	_, err := protodelim.MarshalTo(w, m)

	return err
}

func ReadMessage(r *bufio.Reader, m proto.Message) error {
	opts := protodelim.UnmarshalOptions{
		MaxSize: 1024 * 1024,
	}

	return opts.UnmarshalFrom(r, m)
}
