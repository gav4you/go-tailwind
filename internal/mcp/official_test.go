package mcp

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// testServer has the tools of reference/make-mcp-fixtures.mjs.
func testServer() *Server {
	var open []string
	return &Server{
		Name: "test", Version: "1.2.3",
		Instructions: func(bool) string { return "Ask." },
		Folders:      func(uris []string) { open = uris },
		Tools: []Tool{
			{
				Name: "echo", Title: "Echo", Description: "Says it again.",
				Takes: []Argument{
					{Name: "text", Description: "What to say.", IsNeeded: true},
					{Name: "words", Description: "More words.", Kind: List},
					{Name: "times", Description: "How often.", Kind: Number},
					{Name: "tone", Description: "How.", OneOf: []string{"loud", "quiet"}},
				},
				Call: func(a Arguments) (string, error) {
					return fmt.Sprintf("%s|%s|%d|%s", a.Text("text"), strings.Join(a.List("words"), "+"), a.Number("times"), a.Text("tone")), nil
				},
			},
			{Name: "fail", Title: "Fail", Description: "Goes wrong.", Call: func(Arguments) (string, error) { return "", fmt.Errorf("it went wrong") }},
			{Name: "folders", Title: "Folders", Description: "Says which folders are open.", Call: func(Arguments) (string, error) { return strings.Join(open, " "), nil }},
		},
	}
}

// dialogue is what a client and the official server said to each other. Each line is of one of
// them.
type dialogue struct {
	Name  string
	Lines []struct{ Client, Server *string }
}

func dialogues(t *testing.T) (all []dialogue) {
	t.Helper()
	f, err := os.Open("../../testdata/mcp.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err == nil {
		err = json.NewDecoder(r).Decode(&all)
	}
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// play says to our server what the client said, and returns its answers. Where the server asks
// for the folders, it gets the answer that the client gave to the official one.
func play(t *testing.T, d dialogue) (answers []string) {
	t.Helper()
	in, write := io.Pipe()
	read, out := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- testServer().Serve(in, out)
		out.Close()
	}()
	var folders json.RawMessage
	for _, line := range d.Lines {
		var m message
		if line.Client != nil && json.Unmarshal([]byte(*line.Client), &m) == nil && m.Method == "" && strings.Contains(*line.Client, `"roots"`) {
			folders, _ = json.Marshal(m.Result)
		}
	}
	asked := make(chan json.RawMessage, 1)
	go func() {
		defer write.Close()
		for _, line := range d.Lines {
			switch {
			case line.Client == nil:
			case folders != nil && strings.HasPrefix(*line.Client, `{"result":{"roots"`): // to the official server
			default:
				io.WriteString(write, *line.Client+"\n")
				if folders != nil && strings.Contains(*line.Client, "notifications/initialized") {
					fmt.Fprintf(write, `{"jsonrpc":"2.0","id":%s,"result":%s}`+"\n", <-asked, folders)
				}
			}
		}
	}()
	lines := bufio.NewScanner(read)
	for lines.Scan() {
		var m message
		var list []json.RawMessage
		switch {
		case json.Unmarshal(lines.Bytes(), &list) == nil:
			for _, one := range list {
				answers = append(answers, string(one))
			}
		case json.Unmarshal(lines.Bytes(), &m) == nil && m.Method == "roots/list":
			asked <- m.ID
		default:
			answers = append(answers, lines.Text())
		}
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
	return answers
}

// comparable returns an answer without what need not be the same: the words of what went wrong, and
// what only the library behind the official server writes into the schema of a tool.
func comparable(t *testing.T, line string) (id string, answer map[string]any) {
	t.Helper()
	if err := json.Unmarshal([]byte(line), &answer); err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	if wrong, ok := answer["error"].(map[string]any); ok {
		wrong["message"] = ""
		if wrong["code"] == float64(invalidParams) {
			delete(wrong, "data")
		}
	}
	result, _ := answer["result"].(map[string]any)
	if result["isError"] == true {
		result["content"] = nil
	}
	if can, ok := result["capabilities"].(map[string]any); ok {
		if tools, ok := can["tools"].(map[string]any); ok {
			delete(tools, "listChanged") // ours stay the same
		}
	}
	delete(result, "ttlMs") // for how long the answer can be kept is the server's own affair
	delete(result, "cacheScope")
	tools, _ := result["tools"].([]any)
	for _, tool := range tools {
		tool := tool.(map[string]any)
		schema := tool["inputSchema"].(map[string]any)
		delete(schema, "$schema")
		for _, p := range schema["properties"].(map[string]any) {
			delete(p.(map[string]any), "maximum")
		}
	}
	return fmt.Sprint(answer["id"]), answer
}

// short says in a few words what an answer is.
func short(answer any) string {
	a, ok := answer.(map[string]any)
	if !ok {
		return "nothing"
	}
	if wrong, ok := a["error"].(map[string]any); ok {
		return fmt.Sprint("error ", wrong["code"])
	}
	result := a["result"].(map[string]any)
	if result["isError"] == true {
		return "a mistake in the call"
	}
	keys := slices.Sorted(maps.Keys(result))
	if version := result["protocolVersion"]; version != nil {
		keys = append(keys, fmt.Sprint(version))
	}
	return "{" + strings.Join(keys, " ") + "}"
}

// others are the dialogues in which our server answers something else.
var others = map[string]string{
	// Ours says what is wrong with a line, as JSON-RPC wants it
	"a word":                   "<nil>: ours error -32700, theirs nothing",
	"no JSON":                  "<nil>: ours error -32700, theirs nothing",
	"a number":                 "<nil>: ours error -32600, theirs nothing",
	"null":                     "<nil>: ours error -32600, theirs nothing",
	"an empty object":          "<nil>: ours error -32600, theirs nothing",
	"an empty list":            "<nil>: ours error -32600, theirs nothing",
	"a list of numbers":        "<nil>: ours error -32600, theirs nothing",
	"nothing but a version":    "<nil>: ours error -32600, theirs nothing",
	"null as id":               "<nil>: ours error -32600, theirs nothing",
	"an object as id":          "<nil>: ours error -32600, theirs nothing",
	"true as id":               "<nil>: ours error -32600, theirs nothing",
	"a number as method":       "<nil>: ours error -32600, theirs nothing",
	"a list as params":         "2: ours error -32602, theirs nothing",
	"a text as params":         "2: ours error -32602, theirs nothing",
	"a list of requests":       "2: ours {}, theirs nothing\n3: ours {tools}, theirs nothing", // as version 2025-03-26 has it
	"no version":               "2: ours {}, theirs nothing",
	"another version":          "2: ours {}, theirs nothing",
	"numbers and texts as ids": "1.5: ours {}, theirs nothing",

	// It is content with less, because what is missing there doesn't matter to it
	"handshake without a version":    "1: ours {capabilities instructions protocolVersion serverInfo 2025-11-25}, theirs error -32602",
	"handshake without capabilities": "1: ours {capabilities instructions protocolVersion serverInfo 2025-11-25}, theirs error -32602",
	"handshake without a name":       "1: ours {capabilities instructions protocolVersion serverInfo 2025-11-25}, theirs error -32602",
	"handshake without anything":     "1: ours {capabilities instructions protocolVersion serverInfo 2025-11-25}, theirs error -32602",

	// An assistant reads the answer of a tool, but not always what is wrong with a request
	"newest, wrong calls": "10: ours a mistake in the call, theirs error -32602\n11: ours a mistake in the call, theirs error -32602\n9: ours a mistake in the call, theirs error -32602",
	"older, wrong calls":  "10: ours a mistake in the call, theirs error -32602\n11: ours a mistake in the call, theirs error -32602\n9: ours a mistake in the call, theirs error -32602",

	// Each request stands for itself. The official server goes by the first one for all
	"newest, with an older version, later":          "1: ours error -32022, theirs {_meta resultType tools}",
	"newest, with a version from the future, later": "1: ours error -32022, theirs {_meta resultType tools}",
	"newest, with an empty version, later":          "1: ours error -32022, theirs {_meta resultType tools}",
	"newest, then a handshake":                      "2: ours {capabilities instructions protocolVersion serverInfo 2025-11-25}, theirs error -32022",
	"handshake, then newest":                        "2: ours {_meta resultType tools}, theirs {tools}",
}

// TestAsTheOfficialServer compares our answers with those of the official server for the protocol,
// to its official client and to lines that no good client would send.
func TestAsTheOfficialServer(t *testing.T) {
	longest := longestWait
	longestWait = time.Hour
	defer func() { longestWait = longest }()
	for _, d := range dialogues(t) {
		t.Run(d.Name, func(t *testing.T) {
			theirs, ours := map[string]any{}, map[string]any{}
			for _, line := range d.Lines {
				if line.Server != nil && !strings.Contains(*line.Server, `"method":"roots/list","params"`) {
					id, answer := comparable(t, *line.Server)
					theirs[id] = answer
				}
			}
			for _, line := range play(t, d) {
				id, answer := comparable(t, line)
				if ours[id] != nil {
					t.Errorf("two answers for %s", id)
				}
				ours[id] = answer
			}
			var differences []string
			for _, id := range slices.Sorted(maps.Keys(theirs)) {
				if _, ok := ours[id]; !ok {
					ours[id] = nil
				}
			}
			for _, id := range slices.Sorted(maps.Keys(ours)) {
				if !reflect.DeepEqual(ours[id], theirs[id]) {
					differences = append(differences, fmt.Sprintf("%s: ours %s, theirs %s", id, short(ours[id]), short(theirs[id])))
				}
			}
			if got, want := strings.Join(differences, "\n"), others[d.Name]; got != want {
				t.Errorf("got differences:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
