// Package lsp has the messages of the Language Server Protocol, version 3.17, as far as
// go4wind needs them, and the texts of open documents.
package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// Message is a request, an answer or a notification.
type Message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Error is what went wrong with a request.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// Codes of errors.
const (
	ParseError       = -32700
	InvalidRequest   = -32600
	MethodNotFound   = -32601
	InvalidParams    = -32602
	InternalError    = -32603
	NotInitialized   = -32002
	RequestCancelled = -32800
)

// maxMessage is how long a message can be. A document is never as long.
const maxMessage = 256 << 20

// Conn reads and writes messages. Reading and writing can be done at the same time.
type Conn struct {
	in  *bufio.Reader
	mu  sync.Mutex // for out
	out io.Writer
}

// NewConn returns a [Conn] over a pair of streams, such as standard input and output.
func NewConn(in io.Reader, out io.Writer) *Conn {
	return &Conn{in: bufio.NewReaderSize(in, 64<<10), out: out}
}

// Read returns the next message. The error is an *[Error] for a message that is no JSON,
// after which the next one can be read, and io.EOF after the last one.
func (c *Conn) Read() (*Message, error) {
	length, isFirst := -1, true
	for {
		line, err := c.in.ReadString('\n')
		if err == io.EOF && isFirst && strings.TrimSpace(line) == "" {
			return nil, io.EOF
		} else if err != nil {
			return nil, noEOF(err)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if length >= 0 {
				break
			}
			if isFirst {
				continue // an empty line between two messages
			}
			return nil, errors.New("lsp: a message without its Content-Length")
		}
		isFirst = false
		if name, value, _ := strings.Cut(line, ":"); strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 0 || n > maxMessage {
				return nil, fmt.Errorf("lsp: a message with the Content-Length %q", strings.TrimSpace(value))
			}
			length = n
		}
	}
	// Not all at once: the length can be wrong
	var body bytes.Buffer
	if n, err := io.CopyN(&body, c.in, int64(length)); err != nil {
		return nil, fmt.Errorf("lsp: a message ends after %d of its %d bytes: %w", n, length, noEOF(err))
	}
	m := &Message{}
	if err := json.Unmarshal(body.Bytes(), m); err != nil {
		return nil, &Error{ParseError, err.Error()}
	}
	return m, nil
}

func noEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// Write sends a message.
func (c *Conn) Write(m *Message) error {
	body, err := encode(struct {
		Version string `json:"jsonrpc"`
		*Message
	}{"2.0", m})
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = c.out.Write(append(fmt.Appendf(nil, "Content-Length: %d\r\n\r\n", len(body)), body...))
	return err
}

// encode returns v as JSON, with <, > and & as they are.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// Raw returns v as JSON for a [Message].
func Raw(v any) (json.RawMessage, error) { return encode(v) }
