package mitsuami

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// ErrNotRunning says there's no app: before [Run], or after it returned.
var ErrNotRunning = errors.New("mitsuami: the app isn't running")

// ErrCancelled is what a request the app cancelled ends with.
var ErrCancelled = errors.New("mitsuami: the request was cancelled")

// Error is a call the library refused. The call changed nothing.
type Error struct {
	Result   Result
	Function string // The C API's function.
	Message  string // What's wrong, in words.
	// MessageID names the message, and never changes meaning while the words
	// may.
	MessageID string
}

func (e *Error) Error() string {
	text := "mitsuami: " + e.Function + ": "
	if e.Message != "" {
		text += e.Message
	} else {
		text += mimi.Result(e.Result).String()
	}
	if e.Result == ErrorWrongThread {
		text += " (nodes are for the app's goroutine: use mitsuami.Do or mitsuami.Post)"
	}
	return text
}

// PanicError is a panic in one of the app's handlers.
type PanicError struct {
	Value any    // What it panicked with.
	Stack []byte // Where it did.
}

func (e *PanicError) Error() string {
	return fmt.Sprintf("%v\n\n[in a mitsuami handler]\n%s", e.Value, e.Stack)
}

// Unwrap gives the error it panicked with, if it's one.
func (e *PanicError) Unwrap() error {
	err, _ := e.Value.(error)
	return err
}

// Message is what the library has to say: a warning, or an error of a call.
type Message struct {
	Severity DebugMessageSeverityFlags
	ID       string // Names what was found, and never changes meaning.
	Function string
	Text     string
	Result   Result
}

func (m Message) String() string {
	return fmt.Sprintf("mitsuami: %s: %s [%s]", m.Function, m.Text, m.ID)
}

// The last error the messenger gave: the call that failed takes it as it
// returns.
var lastError struct {
	sync.Mutex
	message *Message
}

func rememberError(m Message) {
	lastError.Lock()
	previous := lastError.message
	lastError.message = &m
	lastError.Unlock()
	if previous != nil {
		// No call of ours took it: it's not lost.
		fmt.Fprintln(os.Stderr, *previous)
	}
}

func flushError() {
	lastError.Lock()
	message := lastError.message
	lastError.message = nil
	lastError.Unlock()
	if message != nil {
		fmt.Fprintln(os.Stderr, *message)
	}
}

// callError is a call's error, or nil if it succeeded.
func callError(result mimi.Result, function string) error {
	if !result.Failed() {
		return nil
	}
	e := &Error{Result: Result(result), Function: function}
	lastError.Lock()
	if m := lastError.message; m != nil && m.Result == e.Result {
		e.Message, e.MessageID, e.Function = m.Text, m.ID, m.Function
		lastError.message = nil
	}
	lastError.Unlock()
	return e
}

// checkNUL refuses a path or a URL with a NUL in it, as package os does: C would
// end it there, and it would name something else.
func checkNUL(function string, texts ...string) error {
	for _, s := range texts {
		if strings.IndexByte(s, 0) >= 0 {
			return &Error{Result: ErrorValidationFailure, Function: function, Message: fmt.Sprintf("%q has a NUL in it", s)}
		}
	}
	return nil
}

// mustNotNUL is checkNUL for a call that gives no error.
func mustNotNUL(function string, texts ...string) {
	if err := checkNUL(function, texts...); err != nil {
		panic(err)
	}
}

// check panics if a call was refused.
func check(result mimi.Result, function string) {
	if result.Failed() {
		if !Running() {
			panic(ErrNotRunning)
		}
		panic(callError(result, function))
	}
}
