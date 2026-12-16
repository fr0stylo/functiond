package protocol

import (
	"bufio"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"
	"io"
	"sync"
)

type Control struct {
	stream io.ReadWriter
	reader *bufio.Reader
	m      sync.Mutex
}

func NewControl(s io.ReadWriter, read *bufio.Reader) *Control {
	return &Control{
		stream: s,
		reader: read,
	}
}

func (c *Control) Read() (*protocolv1.Envelope, error) {
	msg := &protocolv1.Envelope{}
	err := ReadMessage(c.reader, msg)

	return msg, err
}

func (c *Control) Write(msg *protocolv1.Envelope) error {
	c.m.Lock()
	defer c.m.Unlock()

	return WriteMessage(c.stream, msg)
}
