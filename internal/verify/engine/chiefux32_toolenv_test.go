package engine

import (
	"errors"
	"os/exec"
	"testing"
)

// The rustup shim writes "error: no such command: `env`" to stderr and
// exits 101; Output() surfaces that only through ExitError.Stderr
// (reviewer K1 measured stdout="" and err="exit status 101" against the
// real cargo). isNoSuchSubcommand must see the stderr text, or the
// documented-defaults fallback is unreachable for real cargo.
func TestIsNoSuchSubcommandSeesStderr(t *testing.T) {
	err := &exec.ExitError{Stderr: []byte("error: no such command: `env`\n")}
	if !isNoSuchSubcommand(nil, err) {
		t.Fatal("stderr 'no such command' was not recognised")
	}
	// A real environment failure carries none of the phrases.
	plain := &exec.ExitError{Stderr: []byte("error: permission denied\n")}
	if isNoSuchSubcommand(nil, plain) {
		t.Fatal("permission failure mistaken for a missing subcommand")
	}
	// And stdout still counts when a tool writes there instead.
	if !isNoSuchSubcommand([]byte("error: unrecognized subcommand 'env'"), errors.New("exit status 101")) {
		t.Fatal("stdout 'unrecognized subcommand' was not recognised")
	}
}
