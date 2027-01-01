// Package mcp speaks the Model Context Protocol, by which AI assistants use other programs,
// over standard input and output. It has what a server with tools needs: for the version of the
// protocol in which each request stands for itself, and for those before it, which start with a
// handshake.
package mcp

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The versions of the protocol. A client of the older ones says once which of them it speaks,
// and one of the newest with each request.
const newest = "2026-07-28"

var older = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05", "2024-10-07"}

// What a request of the newest version has in its _meta, and an answer.
const (
	versionKey      = "io.modelcontextprotocol/protocolVersion"
	capabilitiesKey = "io.modelcontextprotocol/clientCapabilities"
	serverKey       = "io.modelcontextprotocol/serverInfo"
)

// Server is a program that assistants can ask.
type Server struct {
	Name, Version string
	// Instructions returns what an assistant should know from the start. saysFolders is for a
	// client that can say which folders are open, but has not done so yet.
	Instructions func(saysFolders bool) string
	Tools        []Tool
	// Folders gets the folders that are open, before a tool is called for the first time and
	// after they have changed. Not all clients can say them, and it can be nil.
	Folders func(uris []string)
}

// message is a request, an answer or a notification.
type message struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *failure        `json:"error,omitempty"`
}

// failure is what went wrong with a request.
type failure struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Codes of failures.
const (
	noJSON         = -32700
	invalidRequest = -32600
	unknownMethod  = -32601
	invalidParams  = -32602
	otherVersion   = -32022
)

// maxMessage is how long a message can be.
const maxMessage = 64 << 20

// longestWait is how long the first call waits for a client to say which folders are open.
var longestWait = 3 * time.Second

// Serve answers the client that writes to in, until in ends.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	c := &conn{Server: s, out: out, pending: map[string]bool{}}
	work, stop := make(chan parcel, 64), make(chan struct{})
	defer close(stop)
	var ended error
	go func() {
		defer close(work)
		ended = c.read(bufio.NewReaderSize(in, 64<<10), func(p parcel) bool {
			select {
			case work <- p:
				return true
			case <-stop:
				return false
			}
		})
	}()
	for c.failed == nil {
		select {
		case p, ok := <-work:
			if !ok {
				for c.patience != nil {
					c.goOn()
				}
				return cmp.Or(c.failed, ended)
			}
			c.take(p)
		case <-c.patience:
			c.goOn()
		}
	}
	return c.failed
}

// parcel is what comes in one line: a message, or several of them.
type parcel struct {
	messages []*message
	isList   bool
	wrong    *failure // it can't be read
}

// conn is a client and what the server knows about it.
type conn struct {
	*Server
	out    io.Writer
	failed error // of writing to out

	mu      sync.Mutex
	pending map[string]bool // the requests that have no answer yet, and whether they are cancelled

	saysFolders bool             // a client of an older version can say which are open
	hasFolders  bool             // it has said them
	asked       int              // how often it was asked for them
	patience    <-chan time.Time // ends the wait for its answer, and is nil without one
	early       []parcel         // what came in meanwhile
}

// read reads the messages, until take returns false.
func (c *conn) read(in *bufio.Reader, take func(parcel) bool) error {
	for {
		line, err := readLine(in)
		if line = bytes.TrimSpace(line); len(line) > 0 {
			p := parcelOf(line)
			p.messages = slices.DeleteFunc(p.messages, c.isCancel)
			if (len(p.messages) > 0 || p.wrong != nil) && !take(p) {
				return nil
			}
		}
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

func readLine(in *bufio.Reader) (line []byte, err error) {
	for {
		part, err := in.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > maxMessage {
			return nil, fmt.Errorf("mcp: a message with more than %d bytes", maxMessage)
		}
		if err != bufio.ErrBufferFull {
			return line, err
		}
	}
}

func parcelOf(line []byte) (p parcel) {
	var err error
	if p.isList = line[0] == '['; p.isList {
		err = json.Unmarshal(line, &p.messages)
	} else {
		m := &message{}
		err = json.Unmarshal(line, m)
		p.messages = []*message{m}
	}
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.As(err, &wrongType), err == nil && (len(p.messages) == 0 || slices.Contains(p.messages, nil)):
		return parcel{wrong: &failure{Code: invalidRequest, Message: "this is no message of JSON-RPC"}}
	case err != nil:
		return parcel{wrong: &failure{Code: noJSON, Message: err.Error()}}
	}
	return p
}

// isCancel takes note of a message as soon as it is there, so that a request that the server has
// yet to answer can be cancelled.
func (c *conn) isCancel(m *message) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if m.Method != "" && m.ID != nil {
		c.pending[string(m.ID)] = false
	}
	if m.Method != "notifications/cancelled" || m.ID != nil {
		return false
	}
	var p struct {
		ID json.RawMessage `json:"requestId"`
	}
	json.Unmarshal(m.Params, &p)
	if _, ok := c.pending[string(p.ID)]; ok {
		c.pending[string(p.ID)] = true
	}
	return true
}

func (c *conn) isCancelled(id json.RawMessage) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pending[string(id)]
}

// take answers what came in a line.
func (c *conn) take(p parcel) {
	if p.wrong != nil {
		c.write(&message{Error: p.wrong})
		return
	}
	if c.patience != nil && slices.ContainsFunc(p.messages, func(m *message) bool { return m.Method != "" }) {
		c.early = append(c.early, p) // without the folders the answer can be a wrong one
		return
	}
	var answers []*message
	for _, m := range p.messages {
		if answer := c.handle(m); answer != nil {
			answer.Version = "2.0"
			answers = append(answers, answer)
		}
	}
	switch {
	case len(answers) == 0:
	case p.isList:
		c.writeLine(answers)
	default:
		c.writeLine(answers[0])
	}
}

// goOn does what came in while the server waited for the folders.
func (c *conn) goOn() {
	early := c.early
	c.patience, c.early = nil, nil
	for _, p := range early {
		c.take(p)
	}
}

// write sends a message.
func (c *conn) write(m *message) {
	m.Version = "2.0"
	c.writeLine(m)
}

func (c *conn) writeLine(what any) {
	var b bytes.Buffer
	e := json.NewEncoder(&b) // which ends the line
	e.SetEscapeHTML(false)
	err := e.Encode(what)
	if err == nil {
		_, err = c.out.Write(b.Bytes())
	}
	c.failed = cmp.Or(c.failed, err)
}

// handle returns the answer to a message, or nil if it gets none.
func (c *conn) handle(m *message) *message {
	answer := &message{ID: m.ID}
	switch {
	case m.Method == "" && m.ID != nil:
		c.answered(m)
		return nil
	case m.Method != "" && m.ID == nil:
		c.notice(m.Method)
		return nil
	case m.Method == "", strings.IndexByte(`"-0123456789`, m.ID[0]) < 0:
		return &message{Error: &failure{Code: invalidRequest, Message: "a request needs a method, and an id that is a string or a number"}}
	}
	if !c.isCancelled(m.ID) {
		if answer.Result, answer.Error = c.request(m); answer.Error != nil {
			answer.Result = nil // an answer with both would be none
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	isCancelled := c.pending[string(m.ID)]
	delete(c.pending, string(m.ID))
	if isCancelled {
		return nil
	}
	return answer
}

// params are those of all requests that the server knows.
type params struct {
	Meta map[string]json.RawMessage `json:"_meta"`

	// Of initialize
	Version      string       `json:"protocolVersion"`
	Capabilities capabilities `json:"capabilities"`

	// Of tools/call
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	Responses *struct {
		Folders *folders `json:"folders"`
	} `json:"inputResponses"`
}

// capabilities are those of a client.
type capabilities struct {
	Roots *struct{} `json:"roots"`
}

// folders is what a client answers when it is asked for them.
type folders struct {
	Roots []struct {
		URI string `json:"uri"`
	} `json:"roots"`
}

// object is one in JSON.
type object map[string]any

// request answers a request.
func (c *conn) request(m *message) (result any, wrong *failure) {
	var p params
	if len(m.Params) > 0 {
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil, &failure{Code: invalidParams, Message: err.Error()}
		}
	}
	if p.Meta[versionKey] != nil && m.Method != "initialize" {
		return c.alone(m.Method, &p)
	}
	switch m.Method {
	case "initialize":
		c.saysFolders = p.Capabilities.Roots != nil
		version := older[0]
		if slices.Contains(older, p.Version) {
			version = p.Version
		}
		return c.about(object{"protocolVersion": version, "serverInfo": c.info()}, c.saysFolders), nil
	case "ping":
		return object{}, nil
	case "tools/list":
		return object{"tools": c.Tools}, nil
	case "tools/call":
		return c.call(&p)
	}
	return nil, &failure{Code: unknownMethod, Message: "there is no method " + strconv.Quote(m.Method)}
}

// alone answers a request of the newest version, which says itself all that matters about the
// client.
func (c *conn) alone(method string, p *params) (any, *failure) {
	var version string
	var client capabilities
	if err := json.Unmarshal(p.Meta[versionKey], &version); err != nil {
		return nil, &failure{Code: invalidParams, Message: versionKey + " in _meta is not a string"}
	}
	if raw := p.Meta[capabilitiesKey]; len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &client) != nil {
		return nil, &failure{Code: invalidParams, Message: capabilitiesKey + " in _meta is not an object"}
	}
	if version != newest {
		return nil, &failure{otherVersion, "Unsupported protocol version: " + version, object{"supported": []string{newest}, "requested": version}}
	}
	var result object
	switch method {
	case "server/discover":
		// The instructions can change with the project
		result = c.about(object{"supportedVersions": []string{newest}, "ttlMs": 0, "cacheScope": "private"}, client.Roots != nil && !c.hasFolders)
	case "tools/list":
		result = object{"tools": c.Tools, "ttlMs": int(time.Hour / time.Millisecond), "cacheScope": "public"}
	case "tools/call":
		const most = 10 // times that the server asks, if the answers have no folders
		if r := p.Responses; r != nil && r.Folders != nil {
			c.setFolders(r.Folders)
		} else if r == nil && c.Folders != nil && client.Roots != nil && !c.hasFolders && c.asked < most {
			c.asked++
			result = object{"resultType": "input_required", "inputRequests": object{"folders": object{"method": "roots/list"}}}
			break
		}
		var wrong *failure
		if result, wrong = c.call(p); wrong != nil {
			return nil, wrong
		}
	default:
		return nil, &failure{Code: unknownMethod, Message: "there is no method " + strconv.Quote(method)}
	}
	if result["resultType"] == nil {
		result["resultType"] = "complete"
	}
	result["_meta"] = object{serverKey: c.info()}
	return result, nil
}

// about adds what the server can do, and what it is for.
func (c *conn) about(result object, saysFolders bool) object {
	result["capabilities"] = object{"tools": object{}}
	if c.Instructions != nil {
		result["instructions"] = c.Instructions(saysFolders)
	}
	return result
}

func (c *conn) info() object { return object{"name": c.Name, "version": c.Version} }

// call calls a tool. What goes wrong there is an answer too, from which an assistant learns.
func (c *conn) call(p *params) (object, *failure) {
	i := slices.IndexFunc(c.Tools, func(t Tool) bool { return t.Name == p.Name })
	if i < 0 {
		return nil, &failure{Code: invalidParams, Message: "there is no tool " + strconv.Quote(p.Name)}
	}
	text, err := c.Tools[i].call(p.Arguments)
	result := object{}
	if err != nil {
		text, result["isError"] = err.Error(), true
	}
	result["content"] = []object{{"type": "text", "text": text}}
	return result, nil
}

// notice takes a notification.
func (c *conn) notice(method string) {
	switch method {
	case "notifications/initialized", "notifications/roots/list_changed":
		if c.saysFolders && c.Folders != nil {
			c.askFolders()
		}
	}
}

// askFolders asks a client of an older version which folders are open.
func (c *conn) askFolders() {
	c.asked++
	c.patience = time.After(longestWait)
	c.write(&message{ID: c.question(), Method: "roots/list"})
}

func (c *conn) question() json.RawMessage { return fmt.Appendf(nil, `"folders-%d"`, c.asked) }

// answered takes the answer to that.
func (c *conn) answered(m *message) {
	if string(m.ID) != string(c.question()) {
		return
	}
	if raw, err := json.Marshal(m.Result); err == nil && m.Error == nil {
		said := &folders{}
		if json.Unmarshal(raw, said) == nil {
			c.setFolders(said)
		}
	}
	c.goOn()
}

func (c *conn) setFolders(said *folders) {
	c.hasFolders = true
	var uris []string
	for _, r := range said.Roots {
		uris = append(uris, r.URI)
	}
	if len(uris) > 0 {
		c.Folders(uris)
	}
}
