package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDesktopCLIFlags(t *testing.T) {
	t.Parallel()

	var out, errBuf bytes.Buffer
	code := run([]string{"--version"}, &out, &errBuf)
	if code != 0 || !strings.HasPrefix(out.String(), "nju-connect-desktop ") {
		t.Fatalf("--version code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"extra-arg"}, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 on unexpected positional arg, got %d", code)
	}
}
