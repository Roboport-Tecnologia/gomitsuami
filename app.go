package mitsuami

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
	"unsafe"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// The platform's loop takes the main thread, as macOS needs. An init function
// runs on it, and locking it here keeps main on it.
func init() { runtime.LockOSThread() }

// App is what [Run] starts.
type App struct {
	ID   string // Its reverse-DNS id: com.example.Counter.
	Name string // Its name, as the user reads it.

	IconName string // Its icon, by name in the platform's icon theme.
	IconFile string // Its icon, an image file.

	Flags InstanceCreateFlags

	// Extensions to enable, by name, such as [NativeExtensions] and
	// [SurfaceExtensions] give. Starting fails if the library lacks one.
	Extensions []string

	// Toolkits are those it may run on; 0 is any. Name one for every platform it
	// ships on: starting fails if none can run.
	Toolkits ToolkitFlags

	// OnMessage hears the library's warnings; without it they go to standard
	// error. It's called on the thread the message is about, and must not call
	// mitsuami.
	OnMessage func(Message)
	// MessageSeverities is what OnMessage hears; 0 is warnings. Errors come as
	// each call's own.
	MessageSeverities DebugMessageSeverityFlags

	// OnPanic takes a panic in one of the app's handlers, to report it and keep
	// the user's work, and the app goes on. Without it the panic ends the app,
	// and [Run] panics with it, as one in OnPanic does.
	OnPanic func(*PanicError)

	// OnCreated is called with the instance once it's made, before its loop
	// starts, for what an extension takes only then. No node can be made yet.
	OnCreated func(mimi.Instance)
}

// The one app of the process. What's under mu any goroutine may read; the rest
// is the app's goroutine's.
var current struct {
	mu       sync.Mutex
	instance mimi.Instance // 0 when none runs.
	posted   []posted
	ended    chan struct{} // Closed as it ends.

	app       App
	ready     func()
	nodes     map[mimi.Node]*NodeBase
	listeners map[mimi.UserData]struct{} // Requests' and timers', to let go.
	postData  mimi.UserData
	failure   *PanicError
	menus     menus
	live      map[*menu]struct{} // Those that follow state, of any owner.
	// Whether they're to be read again once this turn is over.
	refreshing bool
	bars       uint32                                                    // How many windows have had a menu bar.
	events     map[mimi.StructureType]*signal[*mimi.EventDataBaseHeader] // Extensions', about no node.
}

// Run runs the app until its last window closes or [Exit]. ready is called once
// the platform has started: make the windows there. There's one app at a time,
// on the main goroutine.
//
// It gives an error if the app couldn't start.
func Run(app App, ready func()) error {
	if Running() {
		panic("mitsuami: the app is already running: there's one per process")
	}
	if err := checkNUL("Run", append([]string{app.IconFile}, app.Extensions...)...); err != nil {
		return err
	}
	if err := mimi.Load(); err != nil {
		return err
	}
	var c mimi.Arena
	defer c.Free()

	events := mimi.NewUserData(mimi.EventCallback(onEvent))
	defer events.Delete()
	messages := mimi.NewUserData(mimi.DebugMessengerCallback(onMessage))
	defer messages.Delete()
	current.postData = mimi.NewUserData(mimi.PostedCallback(onPosted))
	defer current.postData.Delete()

	severities := app.MessageSeverities
	if severities == 0 {
		severities = DebugMessageSeverityWarning
	}
	var next unsafe.Pointer
	if app.Toolkits != 0 {
		next = unsafe.Pointer(mimi.New(&c, mimi.ToolkitSelectionInfo{
			Type: mimi.TypeToolkitSelectionInfo, AllowedToolkits: mimi.ToolkitFlags(app.Toolkits),
		}))
	}
	messenger := mimi.New(&c, mimi.DebugMessengerCreateInfo{
		Type: mimi.TypeDebugMessengerCreateInfo, Next: next,
		MessageSeverities: mimi.DebugMessageSeverityFlags(severities | DebugMessageSeverityError),
		PfnUserCallback:   mimi.CallDebugMessengerCallback, UserData: uintptr(messages),
	})

	current.app, current.ready = app, ready
	current.nodes = map[mimi.Node]*NodeBase{}
	current.listeners = map[mimi.UserData]struct{}{}
	current.failure = nil
	current.menus, current.live = menus{}, map[*menu]struct{}{}
	current.refreshing, current.bars = false, 0

	var instance mimi.Instance
	result := mimi.CreateInstance(&mimi.InstanceCreateInfo{
		Type: mimi.TypeInstanceCreateInfo, Next: unsafe.Pointer(messenger),
		Flags: mimi.InstanceCreateFlags(app.Flags),
		ApplicationInfo: mimi.ApplicationInfo{
			Id: c.String(app.ID), Name: c.String(app.Name), ApiVersion: mimi.CurrentAPIVersion,
		},
		IconName: optional(&c, app.IconName), IconFile: optional(&c, app.IconFile),
		EnabledExtensionCount: uint32(len(app.Extensions)),
		EnabledExtensionNames: c.Strings(app.Extensions),
		PfnEventCallback:      mimi.CallEventCallback, UserData: uintptr(events),
	}, &instance)
	if err := callError(result, "mimiCreateInstance"); err != nil {
		return err
	}
	current.mu.Lock()
	current.instance, current.ended = instance, make(chan struct{})
	current.mu.Unlock()

	err := runInstance(instance)
	flushError()
	if failure := current.failure; failure != nil {
		current.failure = nil
		panic(failure)
	}
	return err
}

func runInstance(instance mimi.Instance) (err error) {
	defer func() {
		// The instance goes while its nodes and listeners are still here: the
		// library answers the requests that wait as it destroys it.
		current.menus, current.live = menus{}, nil
		mimi.DestroyInstance(instance)
		current.mu.Lock()
		current.instance, current.posted = 0, nil
		close(current.ended)
		current.mu.Unlock()
		for listener := range current.listeners {
			listener.Delete()
		}
		current.nodes, current.listeners, current.ready, current.events = nil, nil, nil, nil
	}()
	if f := current.app.OnCreated; f != nil {
		guarded(func() { f(instance) })
		if current.failure != nil {
			return nil
		}
	}
	return callError(mimi.RunInstance(instance), "mimiRunInstance")
}

// Running says whether an app runs. Any goroutine may ask.
func Running() bool {
	current.mu.Lock()
	defer current.mu.Unlock()
	return current.instance != 0
}

// OnAppGoroutine says whether this is the app's goroutine, which nodes are for.
func OnAppGoroutine() bool {
	current.mu.Lock()
	instance := current.instance
	current.mu.Unlock()
	if instance == 0 {
		return false
	}
	var here mimi.Bool32
	return mimi.IsInstanceThread(instance, &here) == mimi.Success && here.Bool()
}

// Instance is the running app's instance, for package mimi's calls.
func Instance() mimi.Instance { return verify() }

// verify gives the instance on the app's goroutine, and panics elsewhere.
func verify() mimi.Instance {
	current.mu.Lock()
	instance := current.instance
	current.mu.Unlock()
	if instance == 0 {
		panic(ErrNotRunning)
	}
	var here mimi.Bool32
	if mimi.IsInstanceThread(instance, &here); !here.Bool() {
		panic(&Error{Result: ErrorWrongThread, Function: "mitsuami", Message: "called on another goroutine"})
	}
	return instance
}

// Exit ends the app, windows open or not: [Run] returns.
func Exit() { check(mimi.RequestExit(verify()), "mimiRequestExit") }

// Post calls f on the app's goroutine, soon, and returns at once. Any goroutine
// may call it. If the app ends first, f isn't called.
func Post(f func()) error { return post(posted{call: f}) }

// posted is a function to call on the app's goroutine, or the reading again of the
// menus, which isn't followed by another.
type posted struct {
	call      func()
	refreshes bool
}

func post(p posted) error {
	current.mu.Lock()
	defer current.mu.Unlock()
	if current.instance == 0 {
		return ErrNotRunning
	}
	current.posted = append(current.posted, p)
	return callError(mimi.PostCallback(current.instance, mimi.CallPostedCallback, uintptr(current.postData)), "mimiPostCallback")
}

// Do calls f on the app's goroutine and waits until it returns: at once, when
// it's called there. Any goroutine may call it. It gives [ErrNotRunning] if the
// app ended before it called f. A panic in f is one in a handler: Do gives it as
// a [*PanicError] too.
func Do(f func()) error {
	if OnAppGoroutine() {
		f()
		return nil
	}
	current.mu.Lock()
	ended := current.ended
	current.mu.Unlock()
	done := make(chan error, 1)
	if err := Post(func() {
		ok := false
		defer func() {
			if !ok {
				// The panic goes on, to where a handler's goes.
				r := recover()
				done <- &PanicError{r, debug.Stack()}
				panic(r)
			}
			done <- nil
		}()
		f()
		ok = true
	}); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ended:
		select {
		case err := <-done:
			return err
		default:
			return ErrNotRunning
		}
	}
}

// ── What the library calls ──────────────────────────────────────────────────

// guarded runs the app's code. Its panic can't unwind into the library: it's
// kept, the app ends, and Run panics with it.
func guarded(f func()) {
	defer func() {
		if r := recover(); r != nil {
			failed(&PanicError{r, debug.Stack()})
		}
	}()
	f()
}

func failed(p *PanicError) {
	if already, ok := p.Value.(*PanicError); ok {
		p = already
	}
	if f := current.app.OnPanic; f != nil && current.failure == nil {
		defer func() {
			if r := recover(); r != nil {
				end(&PanicError{r, debug.Stack()})
			}
		}()
		f(p)
		return
	}
	end(p)
}

func end(p *PanicError) {
	if current.failure != nil {
		return // The first is the one that counts.
	}
	current.failure = p
	// Posted, as a draw or a build callback may not ask to exit.
	_ = Post(func() { mimi.RequestExit(current.instance) })
}

// followed runs what the library called back for, then sends again the menus
// that read something it changed. The app's code needn't have run for that: a
// menu may read what the user typed.
func followed(f func()) {
	guarded(f)
	if len(current.live) > 0 && !current.refreshing && current.failure == nil {
		// Once this turn is over: what it destroyed is gone at once, but its
		// OnDestroyed handlers, which may take away a menu that reads it, are
		// still to come.
		current.refreshing = post(posted{call: RefreshMenus, refreshes: true}) == nil
	}
}

func onPosted() {
	current.mu.Lock()
	if len(current.posted) == 0 {
		current.mu.Unlock()
		return
	}
	p := current.posted[0]
	current.posted[0] = posted{}
	current.posted = current.posted[1:]
	current.mu.Unlock()
	if p.refreshes {
		current.refreshing = false
		guarded(p.call)
		return
	}
	followed(p.call)
}

func onEvent(event *mimi.EventDataBaseHeader) {
	followed(func() {
		var header mimi.EventDataNodeHeader
		if mimi.GetEventNode(event, &header) == mimi.Success && header.Node != 0 {
			n := current.nodes[header.Node]
			switch {
			case n == nil:
			case event.Type == mimi.TypeEventDataNodeDestroyed:
				n.gone()
			default:
				asked := event.Type == mimi.TypeEventDataWindowCloseRequested
				unheard := asked && len(n.handlers[event.Type]) == 0
				if s := n.events[event.Type]; s != nil {
					s.emit(event)
				}
				n.dispatch(event)
				if unheard {
					n.Destroy() // As the user asked.
				}
			}
			return
		}
		switch event.Type {
		case mimi.TypeEventDataInstanceReady:
			if ready := current.ready; ready != nil {
				current.ready = nil
				ready()
			}
		case mimi.TypeEventDataMenuItemChosen:
			// The app's own menu bar's, or the tray's.
			e := (*mimi.EventDataMenuItemChosen)(unsafe.Pointer(event))
			current.menus.choose(MenuTarget(e.Menu), e.ItemId)
		case mimi.TypeEventDataLanguageChanged:
			e := (*mimi.EventDataLanguageChanged)(unsafe.Pointer(event))
			languageChanged.emit(mimi.GoString(e.Language))
		case mimi.TypeEventDataNotificationActivated:
			e := (*mimi.EventDataNotificationActivated)(unsafe.Pointer(event))
			notificationActivated.emit(mimi.GoString(e.Id))
		case mimi.TypeEventDataReopened:
			e := (*mimi.EventDataReopened)(unsafe.Pointer(event))
			reopened.emit(Launch{
				Arguments:        mimi.GoStrings(e.Arguments, e.ArgumentCount),
				Files:            mimi.GoStrings(e.Files, e.FileCount),
				WorkingDirectory: mimi.GoString(e.WorkingDirectory),
			})
		default:
			if s := current.events[event.Type]; s != nil {
				s.emit(event)
			}
		}
	})
}

func onMessage(severity mimi.DebugMessageSeverityFlags, data *mimi.DebugMessengerCallbackData) {
	m := Message{
		Severity: DebugMessageSeverityFlags(severity),
		ID:       mimi.GoString(data.MessageId), Function: mimi.GoString(data.FunctionName),
		Text: mimi.GoString(data.Message), Result: Result(data.Result),
	}
	if m.Severity&DebugMessageSeverityError != 0 {
		rememberError(m) // The call that failed takes it.
		return
	}
	if f := current.app.OnMessage; f != nil {
		f(m)
		return
	}
	fmt.Fprintln(os.Stderr, m)
}

// ── The app's events ────────────────────────────────────────────────────────

// signal is a list of handlers. Adding and taking away make a new list, so an
// event goes to those that were there as it came.
type signal[T any] struct{ handlers []*func(T) }

func (s *signal[T]) add(f func(T)) (remove func()) {
	h := &f
	s.handlers = append(s.handlers[:len(s.handlers):len(s.handlers)], h)
	return func() { s.handlers = without(s.handlers, h) }
}

func (s *signal[T]) emit(value T) {
	for _, f := range s.handlers {
		(*f)(value)
	}
}

func without[T comparable](list []T, item T) []T {
	out := make([]T, 0, len(list))
	for _, v := range list {
		if v != item {
			out = append(out, v)
		}
	}
	return out
}

var (
	languageChanged       signal[string]
	notificationActivated signal[string]
	reopened              signal[Launch]
)

// Launch is a later launch of an app that runs as a single instance
// ([InstanceCreateSingleInstance]), or files it was asked to open.
type Launch struct {
	Arguments        []string
	Files            []string
	WorkingDirectory string // What relative arguments are from, or "".
}

// OnReopened hears the app launched again while it runs. It gives what takes the
// handler away. Handlers of the app's events stay from one [Run] to the next.
func OnReopened(handler func(Launch)) (remove func()) { return reopened.add(handler) }

// OnLanguageChanged hears the app's language change, as a BCP 47 tag, or its
// translations be replaced: write again what's shown. It gives what takes the
// handler away.
func OnLanguageChanged(handler func(language string)) (remove func()) {
	return languageChanged.add(handler)
}

// OnNotificationActivated hears the user click a notification, by its id. It
// gives what takes the handler away.
func OnNotificationActivated(handler func(id string)) (remove func()) {
	return notificationActivated.add(handler)
}

// ── Timers ──────────────────────────────────────────────────────────────────

// Timer calls a function on the app's goroutine: see [After] and [Every].
type Timer struct {
	handle   mimi.Timer
	listener mimi.UserData // 0 once it's done.
}

// After calls f once, after d, on the app's goroutine.
func After(d time.Duration, f func()) *Timer { return newTimer(d, f, false) }

// Every calls f every d, on the app's goroutine, until the timer is stopped.
func Every(d time.Duration, f func()) *Timer { return newTimer(d, f, true) }

func newTimer(d time.Duration, f func(), repeat bool) *Timer {
	instance := verify()
	info := mimi.TimerCreateInfo{
		Type: mimi.TypeTimerCreateInfo, IntervalMilliseconds: uint32(max(1, d.Milliseconds())),
	}
	if repeat {
		info.Flags = mimi.TimerCreateRepeatBit
	}
	t := &Timer{}
	check(mimi.CreateTimer(instance, &info, &t.handle), "mimiCreateTimer")
	t.listener = listen(func(*mimi.EventDataBaseHeader) {
		if !repeat {
			t.Stop() // Fired, it's still ours to destroy.
		}
		f()
	})
	check(mimi.SetTimerListener(t.handle, mimi.CallNodeListener, uintptr(t.listener)), "mimiSetTimerListener")
	return t
}

// Stop ends it. Stopping one that's done does nothing.
func (t *Timer) Stop() {
	if t.listener == 0 || current.listeners == nil {
		return
	}
	verify()
	unlisten(t.listener)
	t.listener = 0
	check(mimi.DestroyTimer(t.handle), "mimiDestroyTimer")
}

// Active says whether it still waits to call its function.
func (t *Timer) Active() bool { return t.listener != 0 && current.listeners != nil }

// listen keeps a function for a listener of the binding's own, which hears a
// timer or a request in the app's callback's place.
func listen(f func(*mimi.EventDataBaseHeader)) mimi.UserData {
	data := mimi.NewUserData(mimi.NodeListener(func(event *mimi.EventDataBaseHeader) {
		followed(func() { f(event) })
	}))
	current.listeners[data] = struct{}{}
	return data
}

func unlisten(data mimi.UserData) {
	delete(current.listeners, data)
	data.Delete()
}

// optional is a string for C, nil for "".
func optional(c *mimi.Arena, s string) *byte {
	if s == "" {
		return nil
	}
	return c.String(s)
}
