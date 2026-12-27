package mitsuami

import (
	"fmt"
	"unsafe"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// What a type for another extension's control is written with, on the raw layer that
// cmd/mitsuami-gen writes for the extension: [Adopt] gives the node its create call
// made, and these its results, its events, its requests and its callbacks.

// Check panics with an [Error] if a call of the raw layer was refused, as this
// package's own do. function is its C name, for the message.
func Check(result mimi.Result, function string) { check(result, function) }

// Ask makes an extension's request a [Request]. call makes it on the app's
// goroutine, with the raw layer and a nil userData; what the arena gives lives until
// it returns. convert reads the answer, the extension's event, which lives until
// convert returns: outcome says how it ended, and a [RequestError] says that it
// failed. It isn't called if the app cancels the request.
func Ask[T any](function string, call func(instance mimi.Instance, c *mimi.Arena, request *mimi.Request) mimi.Result,
	convert func(answer *mimi.EventDataBaseHeader, outcome RequestOutcome) (T, error),
) *Request[T] {
	return ask(function, call, func(answer unsafe.Pointer, outcome RequestOutcome) (T, error) {
		return convert((*mimi.EventDataBaseHeader)(answer), outcome)
	})
}

// Guard runs the app's code in a callback that an extension calls, as a handler
// here runs: its panic can't unwind into the library, and [Run] panics with it. In a
// raw callback without it, a panic ends the process.
func Guard(f func()) { followed(f) }

// OnEvent hears an extension's event about this node: cast it to the event's own
// struct. It and what it points to live until the handler returns.
//
// It adds a handler, and gives what takes it away again.
func (n *NodeBase) OnEvent(event mimi.StructureType, handler func(event *mimi.EventDataBaseHeader)) (remove func()) {
	mustBeExtensions(event)
	verify()
	if n.events == nil {
		n.events = map[mimi.StructureType]*signal[*mimi.EventDataBaseHeader]{}
	}
	return addEvent(n.events, event, handler)
}

// OnEvent hears an extension's event about no node, as [NodeBase.OnEvent] does one
// about a node. Handlers are the app's: they go as it ends.
func OnEvent(event mimi.StructureType, handler func(event *mimi.EventDataBaseHeader)) (remove func()) {
	mustBeExtensions(event)
	verify()
	if current.events == nil {
		current.events = map[mimi.StructureType]*signal[*mimi.EventDataBaseHeader]{}
	}
	return addEvent(current.events, event, handler)
}

func addEvent(events map[mimi.StructureType]*signal[*mimi.EventDataBaseHeader], event mimi.StructureType,
	handler func(event *mimi.EventDataBaseHeader),
) (remove func()) {
	s := events[event]
	if s == nil {
		s = &signal[*mimi.EventDataBaseHeader]{}
		events[event] = s
	}
	return s.add(handler)
}

// The core's values are below its extensions'.
const firstExtensionValue = 1_000_000_000

func mustBeExtensions(event mimi.StructureType) {
	if event < firstExtensionValue {
		panic(fmt.Sprintf("mitsuami: OnEvent is for an extension's events, and %d is the core's: it has a method of its own", event))
	}
}
