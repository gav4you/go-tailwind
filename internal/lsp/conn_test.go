package lsp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func framed(body string) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body) }

func TestRead(t *testing.T) {
	c := NewConn(strings.NewReader(
		framed(`{"jsonrpc":"2.0","id":1,"method":"a","params":{"x":"ä"}}`)+
			"\r\n"+ // some clients write a line too many
			"Content-Type: application/vscode-jsonrpc; charset=utf-8\r\ncontent-length:  12\r\n\r\n"+`{"id":"two"}`+
			"Content-Length: 14\n\n"+`{"method":"b"}`+
			framed(`{"method":`)+
			framed("")+
			framed(`{"id":3,"error":{"code":-32601,"message":"no"}}`)), nil)
	var got []string
	for {
		m, err := c.Read()
		var wrong *Error
		switch {
		case err == io.EOF:
			want := `1 a {"x":"ä"} <nil>|"two"   <nil>| b  <nil>|error -32700|error -32700|3   no`
			if all := strings.Join(got, "|"); all != want {
				t.Errorf("got  %s\nwant %s", all, want)
			}
			return
		case errors.As(err, &wrong):
			got = append(got, fmt.Sprint("error ", wrong.Code))
		case err != nil:
			t.Fatal(err)
		default:
			got = append(got, fmt.Sprintf("%s %s %s %v", string(m.ID), m.Method, string(m.Params), m.Error))
		}
	}
}

func TestReadWrong(t *testing.T) {
	for in, want := range map[string]string{
		"":                                    "EOF",
		"\r\n":                                "EOF",
		"Content-Length: 5\r\n\r\n{}":         "lsp: a message ends after 2 of its 5 bytes: unexpected EOF",
		"Content-Length: 5\r\n":               "unexpected EOF",
		"Content-Length: x\r\n\r\n{}":         `lsp: a message with the Content-Length "x"`,
		"Content-Length: -1\r\n\r\n{}":        `lsp: a message with the Content-Length "-1"`,
		"Content-Length: 99999999999\r\n\r\n": `lsp: a message with the Content-Length "99999999999"`,
		"Content-Type: a\r\n\r\n{}":           "lsp: a message without its Content-Length",
	} {
		if _, err := NewConn(strings.NewReader(in), nil).Read(); err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %s", in, err, want)
		}
	}
}

func TestWrite(t *testing.T) {
	var out bytes.Buffer
	c := NewConn(nil, &out)
	params, err := Raw(map[string]string{"css": "a > b & c<d>"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Write(&Message{Method: "m", Params: params}); err != nil {
		t.Fatal(err)
	}
	if err := c.Write(&Message{ID: json.RawMessage("7"), Result: json.RawMessage("null")}); err != nil {
		t.Fatal(err)
	}
	want := framed(`{"jsonrpc":"2.0","method":"m","params":{"css":"a > b & c<d>"}}`) + framed(`{"jsonrpc":"2.0","id":7,"result":null}`)
	if out.String() != want {
		t.Errorf("got  %q\nwant %q", out.String(), want)
	}
}
