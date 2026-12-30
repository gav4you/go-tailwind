package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// talk is a client that a test speaks for, line by line.
type talk struct {
	t     *testing.T
	in    io.WriteCloser
	lines *bufio.Scanner
	done  chan error
}

func start(t *testing.T, s *Server) *talk {
	in, write := io.Pipe()
	read, out := io.Pipe()
	c := &talk{t: t, in: write, lines: bufio.NewScanner(read), done: make(chan error, 1)}
	go func() {
		c.done <- s.Serve(in, out)
		in.Close()
		out.Close()
	}()
	t.Cleanup(func() { write.Close(); read.Close() })
	return c
}

func (c *talk) say(format string, args ...any) {
	c.t.Helper()
	if _, err := fmt.Fprintf(c.in, format+"\n", args...); err != nil {
		c.t.Fatal(err)
	}
}

// hear returns the next line of the server.
func (c *talk) hear() string {
	c.t.Helper()
	if !c.lines.Scan() {
		c.t.Fatal("the server says nothing more")
	}
	return c.lines.Text()
}

// expect compares the next line with one that need not be the same byte for byte.
func (c *talk) expect(want string) {
	c.t.Helper()
	got := c.hear()
	var a, b any
	if json.Unmarshal([]byte(got), &a) != nil || json.Unmarshal([]byte(want), &b) != nil || fmt.Sprint(a) != fmt.Sprint(b) {
		c.t.Errorf("got  %s\nwant %s", got, want)
	}
}

// end closes the input, and returns what the server still says.
func (c *talk) end() (rest []string) {
	c.t.Helper()
	c.in.Close()
	for c.lines.Scan() {
		rest = append(rest, c.lines.Text())
	}
	if err := <-c.done; err != nil {
		c.t.Error(err)
	}
	return rest
}

const (
	hello     = `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":%s,"clientInfo":{"name":"test","version":"1"}}}`
	ready     = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	withRoots = `{"roots":{"listChanged":true}}`
	callOlder = `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"folders"}}`
	callNewer = `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"folders","_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{"roots":{}}}%s}}`
	answer    = `{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"%s"}]}}`
)

// handshake starts as a client of an older version that can say its folders.
func (c *talk) handshake() {
	c.t.Helper()
	c.say(hello, withRoots)
	c.hear()
	c.say(ready)
}

func wait(t *testing.T, longest time.Duration) {
	before := longestWait
	longestWait = longest
	t.Cleanup(func() { longestWait = before })
}

// TestArgumentsThatNobodyKnows: the answer says which ones there are.
func TestArgumentsThatNobodyKnows(t *testing.T) {
	takes := []Argument{{Name: "one"}, {Name: "two"}, {Name: "three"}}
	for n, want := range []string{1: "only one", 2: "only one and two", 3: "only one, two and three"} {
		if n == 0 {
			continue
		}
		tool := Tool{Name: "ask", Takes: takes[:n]}
		_, err := tool.call([]byte(`{"four": 4}`))
		if want = `ask takes no argument "four", ` + want; err == nil || err.Error() != want {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

func TestFoldersOfOlderClient(t *testing.T) {
	wait(t, time.Hour)
	c := start(t, testServer())
	c.handshake()
	c.expect(`{"jsonrpc":"2.0","id":"folders-1","method":"roots/list"}`)
	c.say(callOlder, 1) // waits for the answer
	c.say(`{"jsonrpc":"2.0","id":"folders-1","result":{"roots":[{"uri":"file:///a"}]}}`)
	c.expect(fmt.Sprintf(answer, 1, "file:///a"))
	c.say(`{"jsonrpc":"2.0","method":"notifications/roots/list_changed"}`)
	c.expect(`{"jsonrpc":"2.0","id":"folders-2","method":"roots/list"}`)
	c.say(`{"jsonrpc":"2.0","id":"folders-1","result":{"roots":[{"uri":"file:///old"}]}}`) // too late
	c.say(`{"jsonrpc":"2.0","id":"folders-2","result":{"roots":[{"uri":"file:///b"},{"uri":"file:///c"}]}}`)
	c.say(callOlder, 2)
	c.expect(fmt.Sprintf(answer, 2, "file:///b file:///c"))
	c.say(`{"jsonrpc":"2.0","method":"notifications/roots/list_changed"}`)
	c.expect(`{"jsonrpc":"2.0","id":"folders-3","method":"roots/list"}`)
	c.say(`{"jsonrpc":"2.0","id":"folders-3","result":{"roots":[]}}`) // so it stays with those from before
	c.say(callOlder, 3)
	c.expect(fmt.Sprintf(answer, 3, "file:///b file:///c"))
	if rest := c.end(); rest != nil {
		t.Errorf("more lines: %q", rest)
	}
}

func TestClientThatDoesNotSayItsFolders(t *testing.T) {
	for name, reply := range map[string]string{
		"refuses": `{"jsonrpc":"2.0","id":"folders-1","error":{"code":-32601,"message":"no"}}`, "has none": `{"jsonrpc":"2.0","id":"folders-1","result":{"roots":[]}}`,
		"says something else": `{"jsonrpc":"2.0","id":"folders-1","result":"nothing"}`, "says nothing": "",
	} {
		t.Run(name, func(t *testing.T) {
			if wait(t, time.Hour); reply == "" {
				wait(t, time.Millisecond)
			}
			c := start(t, testServer())
			c.handshake()
			c.hear()
			c.say(callOlder, 1)
			if reply != "" {
				c.say("%s", reply)
			}
			c.expect(fmt.Sprintf(answer, 1, ""))
			c.end()
		})
	}
	t.Run("ends", func(t *testing.T) {
		wait(t, time.Hour)
		c := start(t, testServer())
		c.handshake()
		c.hear()
		c.say(callOlder, 1)
		if rest := c.end(); len(rest) != 1 || !strings.Contains(rest[0], `"id":1,`) {
			t.Errorf("answers at the end: %q", rest)
		}
	})
	t.Run("can't", func(t *testing.T) {
		wait(t, time.Hour)
		c := start(t, testServer())
		c.say(hello, "{}")
		c.hear()
		c.say(ready)
		c.say(callOlder, 1)
		c.expect(fmt.Sprintf(answer, 1, ""))
		c.end()
	})
}

func TestFoldersOfNewestClient(t *testing.T) {
	c := start(t, testServer())
	asks := func() {
		t.Helper()
		if line := c.hear(); !strings.Contains(line, `"resultType":"input_required"`) || !strings.Contains(line, `"inputRequests":{"folders":{"method":"roots/list"}}`) {
			t.Errorf("does not ask for the folders: %s", line)
		}
	}
	says := func(folders string) {
		t.Helper()
		if line := c.hear(); !strings.Contains(line, `"text":"`+folders+`"`) || !strings.Contains(line, `"resultType":"complete"`) {
			t.Errorf("does not say %q: %s", folders, line)
		}
	}
	c.say(callNewer, 1, "")
	asks()
	c.say(callNewer, 2, `,"inputResponses":{"folders":{"roots":[{"uri":"file:///a"}]}}`)
	says("file:///a")
	c.say(callNewer, 3, "") // it knows them now
	says("file:///a")
	c.end()

	// One that does not answer the question gets an answer all the same, some time
	c = start(t, testServer())
	c.say(callNewer, 1, `,"inputResponses":{}`)
	says("")
	for i := range 10 {
		c.say(callNewer, i, "")
		asks()
	}
	c.say(callNewer, 11, "")
	says("")
	c.end()
}

func TestInstructions(t *testing.T) {
	s := testServer()
	s.Instructions = func(saysFolders bool) string { return fmt.Sprintf("later: %v", saysFolders) }
	discover := `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":%s}}}`
	for capabilities, want := range map[string]bool{"{}": false, withRoots: true} {
		for _, first := range []string{hello, discover} {
			c := start(t, s)
			c.say(first, capabilities)
			if line := c.hear(); !strings.Contains(line, fmt.Sprintf(`"instructions":"later: %v"`, want)) {
				t.Errorf("%s: %s", capabilities, line)
			}
			c.in.Close()
		}
	}
}

// TestDiscover: a client of the newest version hears what the server can do. It may not keep
// that, because the instructions can change with the project.
func TestDiscover(t *testing.T) {
	c := start(t, testServer())
	c.say(`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`)
	c.expect(`{"jsonrpc":"2.0","id":1,"result":{"supportedVersions":["2026-07-28"],"capabilities":{"tools":{}},"instructions":"Ask.",` +
		`"ttlMs":0,"cacheScope":"private","resultType":"complete","_meta":{"io.modelcontextprotocol/serverInfo":{"name":"test","version":"1.2.3"}}}}`)
	c.end()
}

// TestLine: an answer is one line, and CSS in it has its > and & as they are.
func TestLine(t *testing.T) {
	s := testServer()
	s.Tools = append(s.Tools, Tool{Name: "css", Call: func(Arguments) (string, error) { return "& > .a { }\n<b>", nil }})
	c := start(t, s)
	c.say(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"css"}}`)
	if line, want := c.hear(), `"text":"& > .a { }\n<b>"`; !strings.Contains(line, want) {
		t.Errorf("no %s in %s", want, line)
	}
	if rest := c.end(); len(rest) > 0 {
		t.Errorf("more lines: %q", rest)
	}
}

func TestCancelled(t *testing.T) {
	started, goOn := make(chan bool), make(chan bool)
	s := testServer()
	s.Tools = append(s.Tools, Tool{Name: "slow", Call: func(Arguments) (string, error) {
		started <- true
		<-goOn
		return "done", nil
	}})
	c := start(t, s)
	slow := `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"slow"}}`
	c.say(slow, 1)
	<-started
	c.say(slow, 2)
	c.say(slow, 3)
	c.say(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1,"reason":"too slow"}}`)
	c.say(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":2}}`)
	c.say(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"3"}}`) // which is another one
	c.say(`{"jsonrpc":"2.0","method":"notifications/cancelled"}`)
	c.say(`{"jsonrpc":"2.0","id":4,"method":"ping"}`) // now all of these have been read
	goOn <- true
	<-started // the third one, because the second one is not even started
	goOn <- true
	c.expect(fmt.Sprintf(answer, 3, "done"))
	c.expect(`{"jsonrpc":"2.0","id":4,"result":{}}`)
	c.end()
}

func TestArguments(t *testing.T) {
	var got Arguments
	tool := Tool{Name: "tool", Call: func(a Arguments) (string, error) { got = a; return "", nil }, Takes: []Argument{
		{Name: "names", Description: "Some names.", Kind: List, IsNeeded: true}, {Name: "text"}, {Name: "limit", Kind: Number}, {Name: "kind", OneOf: []string{"a", "b"}}, {Name: "all", Kind: Switch},
	}}
	for _, test := range []struct{ given, want, wrong string }{
		{`{"names":["a","b"]}`, "map[names:[a b]]", ""},
		{`{"names":"a b"}`, "map[names:[a b]]", ""}, // a list with one text
		{`{"names":"[\"a\", \"b\"]"}`, "map[names:[a b]]", ""},
		{`{"names":"[a-z] b"}`, "map[names:[[a-z] b]]", ""},
		{`{"names":[],"limit":3}`, "map[limit:3 names:[]]", ""},
		{`{"names":[],"limit":1}`, "map[limit:1 names:[]]", ""},
		{`{"names":[],"limit":"3"}`, "map[limit:3 names:[]]", ""},
		{`{"names":[],"limit":1e300}`, "map[limit:1073741824 names:[]]", ""},
		{`{"names":[],"limit":null}`, "map[names:[]]", ""},
		{`{"names":[],"text":["a","b"]}`, "map[names:[] text:a b]", ""},
		{`{"names":[],"kind":"b"}`, "map[kind:b names:[]]", ""},
		{`{"names":[],"all":true}`, "map[all:true names:[]]", ""},
		{`{"names":[],"all":"False"}`, "map[all:false names:[]]", ""},
		{``, "", "tool needs the argument names: Some names."},
		{`{}`, "", "tool needs the argument names: Some names."},
		{`{"names":null}`, "", "tool needs the argument names: Some names."},
		{`{"names":[1]}`, "", "the argument names of tool is a list of texts"},
		{`{"names":[],"limit":0}`, "", "the argument limit of tool is a whole number from 1"},
		{`{"names":[],"limit":1.5}`, "", "the argument limit of tool is a whole number from 1"},
		{`{"names":[],"limit":"many"}`, "", "the argument limit of tool is a whole number from 1"},
		{`{"names":[],"text":1}`, "", "the argument text of tool is a text"},
		{`{"names":[],"kind":"c"}`, "", "the argument kind of tool is one of a, b"},
		{`{"names":[],"all":2}`, "", "the argument all of tool is true or false"},
		{`{"names":[],"all":"yes"}`, "", "the argument all of tool is true or false"},
		{`{"names":[],"more":1}`, "", `tool takes no argument "more", only names, text, limit, kind and all`},
		{`["a"]`, "", `the arguments of tool are an object, such as {"names": ["…"]}`},
		{`1`, "", `the arguments of tool are an object, such as {"names": ["…"]}`},
	} {
		got = nil
		_, err := tool.call(json.RawMessage(test.given))
		if err == nil {
			err = errors.New("")
		}
		result := ""
		if got != nil {
			result = fmt.Sprint(map[string]any(got))
		}
		if result != test.want || err.Error() != test.wrong {
			t.Errorf("%s: got %s, %v, want %s, %s", test.given, result, err, test.want, test.wrong)
		}
	}
	small := &Tool{Name: "small", Takes: []Argument{{Name: "text", IsNeeded: true, Description: "What."}}}
	for given, want := range map[string]string{
		`{"text":" "}`: "small needs the argument text: What.",
		`{"txt":"a"}`:  `small takes no argument "txt", only text`,
	} {
		if _, err := small.call(json.RawMessage(given)); err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", given, err, want)
		}
	}
}

type brokenWriter struct{ left int }

func (w *brokenWriter) Write(p []byte) (int, error) {
	if w.left--; w.left < 0 {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestEndOfServe(t *testing.T) {
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n"
	if err := testServer().Serve(strings.NewReader(strings.Repeat(ping, 1000)), &brokenWriter{3}); err != io.ErrClosedPipe {
		t.Errorf("the client is gone: %v", err)
	}
	if err := testServer().Serve(io.MultiReader(strings.NewReader(ping), brokenReader{}), io.Discard); err != io.ErrUnexpectedEOF {
		t.Errorf("the input is broken: %v", err)
	}
	var out strings.Builder
	if err := testServer().Serve(strings.NewReader(ping+strings.TrimSpace(ping)), &out); err != nil || strings.Count(out.String(), "\n") != 2 {
		t.Errorf("the last line has no end: %v, %s", err, out.String())
	}
	if err := testServer().Serve(endless{}, io.Discard); err == nil || !strings.Contains(err.Error(), "a message with more than") {
		t.Errorf("a line without an end: %v", err)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

type endless struct{}

func (endless) Read(p []byte) (int, error) { return copy(p, slices.Repeat([]byte("a"), len(p))), nil }
