package main

import (
	"flag"
	"io"
	"strings"
	"testing"
)

func TestPasswordArg(t *testing.T) {
	for _, x := range []struct {
		args, pw, data string
		bad            bool
	}{
		{"-reset-password demo", "", "", false},
		{"-reset-password demo example-pass-1", "example-pass-1", "", false},
		{"-reset-password demo example-pass-1 -data d", "example-pass-1", "d", false},
		{"-data d -reset-password demo example-pass-1", "example-pass-1", "d", false},
		{"-reset-password demo -data d example-pass-1", "example-pass-1", "d", false},
		{"-reset-password demo two words", "", "", true},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		user, data := fs.String("reset-password", "", ""), fs.String("data", "", "")
		if err := fs.Parse(strings.Fields(x.args)); err != nil {
			t.Fatal(err)
		}
		pw, err := passwordArg(fs)
		if pw != x.pw || (err != nil) != x.bad || !x.bad && (*data != x.data || *user != "demo") {
			t.Errorf("%s: %q, data %q, user %q, %v", x.args, pw, *data, *user, err)
		}
	}
}

func TestReadLine(t *testing.T) {
	for in, want := range map[string]string{"": "", "two words\r\n": "two words", "no newline": "no newline"} {
		if got := readLine(strings.NewReader(in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
