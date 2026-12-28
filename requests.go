package mitsuami

import (
	"context"
	"sync"
	"unsafe"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// Request is something asked of the user or the platform, answered later, once:
// an alert, a file dialog, the clipboard. Any goroutine may ask.
//
// On the app's goroutine, [Request.Then] hears the answer. Another goroutine can
// wait for it with [Request.Wait].
type Request[T any] struct {
	mu         sync.Mutex
	handle     mimi.Request
	cancelling bool
	answered   bool
	value      T
	err        error
	then       []func(T, error)
	done       chan struct{}
}

// RequestError is a request the platform couldn't do.
type RequestError struct {
	Outcome RequestOutcome
	Message string // Why, in the platform's words, or "".
}

func (e *RequestError) Error() string {
	if e.Message == "" {
		return "mitsuami: " + e.Outcome.String()
	}
	return "mitsuami: " + e.Message
}

// ask makes a request: call makes it in the C API, and convert reads its answer.
func ask[T any](function string, call func(instance mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result,
	convert func(answer unsafe.Pointer, outcome RequestOutcome) (T, error),
) *Request[T] {
	r := &Request[T]{done: make(chan struct{})}
	start := func() error {
		var c mimi.Arena
		defer c.Free()
		var handle mimi.Request
		if err := callError(call(verify(), &c, &handle), function); err != nil {
			return err
		}
		r.mu.Lock()
		r.handle = handle
		cancelled := r.cancelling
		r.mu.Unlock()
		var data mimi.UserData
		data = listen(func(event *mimi.EventDataBaseHeader) {
			unlisten(data) // Its one answer.
			var header mimi.EventDataRequestHeader
			check(mimi.GetEventRequest(event, &header), "mimiGetEventRequest")
			outcome := RequestOutcome(header.Outcome)
			r.mu.Lock()
			cancelling := r.cancelling
			r.mu.Unlock()
			if outcome == RequestOutcomeCancelled && cancelling {
				var none T
				r.answer(none, ErrCancelled)
				return
			}
			r.answer(convert(unsafe.Pointer(event), outcome))
		})
		if err := callError(mimi.SetRequestListener(handle, mimi.CallNodeListener, uintptr(data)), "mimiSetRequestListener"); err != nil {
			unlisten(data)
			return err
		}
		if cancelled {
			mimi.CancelRequest(handle)
		}
		return nil
	}
	if OnAppGoroutine() {
		// Refused, it's a mistake in the program, as for any call.
		if err := start(); err != nil {
			panic(err)
		}
		return r
	}
	var refused error
	if err := Do(func() { refused = start() }); err != nil {
		refused = err
	}
	if refused != nil {
		var none T
		r.finish(none, refused)
	}
	return r
}

func (r *Request[T]) finish(value T, err error) []func(T, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.answered {
		return nil
	}
	r.answered, r.value, r.err = true, value, err
	close(r.done)
	then := r.then
	r.then = nil
	return then
}

func (r *Request[T]) answer(value T, err error) {
	for _, f := range r.finish(value, err) {
		f(value, err)
	}
}

// Then calls f with the answer on the app's goroutine, when it comes, or soon if
// it has. It gives the request back.
func (r *Request[T]) Then(f func(value T, err error)) *Request[T] {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.answered {
		value, err := r.value, r.err
		_ = Post(func() { f(value, err) }) // Ended, the app hears nothing more.
		return r
	}
	r.then = append(r.then, f)
	return r
}

// Wait waits for the answer. If ctx ends first the request is cancelled, and
// Wait gives ctx's error. It panics on the app's goroutine, which must go on for
// the answer to come: use [Request.Then] there.
func (r *Request[T]) Wait(ctx context.Context) (T, error) {
	if OnAppGoroutine() {
		panic("mitsuami: Request.Wait on the app's goroutine would never end: use Then")
	}
	select {
	case <-r.done:
		return r.value, r.err
	case <-ctx.Done():
		r.Cancel()
		var none T
		return none, ctx.Err()
	}
}

// Done is closed once it's answered.
func (r *Request[T]) Done() <-chan struct{} { return r.done }

// Cancel takes down what it shows (an alert, a dialog), or stops waiting. It ends
// with [ErrCancelled], unless it was answered already. Any goroutine may call it.
func (r *Request[T]) Cancel() {
	r.mu.Lock()
	handle, waits := r.handle, !r.answered && !r.cancelling
	r.cancelling = r.cancelling || waits
	r.mu.Unlock()
	if !waits || handle == 0 {
		return
	}
	cancel := func() {
		select {
		case <-r.done: // Answered meanwhile.
		default:
			check(mimi.CancelRequest(handle), "mimiCancelRequest")
		}
	}
	if OnAppGoroutine() {
		cancel()
	} else {
		_ = Post(cancel) // Ended, the app answered it.
	}
}

// refuse is a request that ended before it was made.
func refuse[T any](err error) *Request[T] {
	r := &Request[T]{done: make(chan struct{})}
	var none T
	r.finish(none, err)
	return r
}

// finished reads REQUEST_FINISHED: only how it went.
func finished(answer unsafe.Pointer, outcome RequestOutcome) (none struct{}, err error) {
	if outcome == RequestOutcomeCompleted {
		return none, nil
	}
	return none, &RequestError{outcome, mimi.GoString((*mimi.EventDataRequestFinished)(answer).Message)}
}

func windowHandle(w *Window) mimi.Node {
	if w == nil {
		return 0
	}
	return w.handle
}

// ── Alerts ──────────────────────────────────────────────────────────────────

// Alert is what [ShowAlert] shows.
type Alert struct {
	Title   string
	Message string
	Style   AlertStyle
	// Buttons in their order of importance: the first is the default, and Escape
	// chooses the last. None is the platform's OK.
	Buttons []AlertButton
	Window  *Window // The window it's about; nil: the focused one.
}

// AlertButton is an alert's button.
type AlertButton struct {
	Title       string
	Destructive bool // It destroys something. At most one button does.
}

// Buttons is alert buttons with these titles.
func Buttons(titles ...string) []AlertButton {
	out := make([]AlertButton, len(titles))
	for i, title := range titles {
		out[i].Title = title
	}
	return out
}

// ShowAlert asks the user something. Its answer is the index of the button they
// chose: Escape chooses the last, so give the one that cancels there. It's -1 if
// the alert ended unanswered, as its window went.
func ShowAlert(alert Alert) *Request[int] {
	return ask("mimiShowAlert", func(instance mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result {
		buttons := make([]mimi.AlertButton, len(alert.Buttons))
		for i, b := range alert.Buttons {
			buttons[i] = mimi.AlertButton{Type: mimi.TypeAlertButton, Title: optional(c, b.Title), Destructive: mimi.FromBool(b.Destructive)}
		}
		return mimi.ShowAlert(instance, &mimi.AlertInfo{
			Type: mimi.TypeAlertInfo, Window: windowHandle(alert.Window),
			Title: optional(c, alert.Title), Message: optional(c, alert.Message), Style: mimi.AlertStyle(alert.Style),
			ButtonCount: uint32(len(buttons)), Buttons: mimi.Array(c, buttons),
		}, handle)
	}, func(answer unsafe.Pointer, outcome RequestOutcome) (int, error) {
		switch outcome {
		case RequestOutcomeCompleted:
			return int((*mimi.EventDataAlertAnswered)(answer).ButtonIndex), nil
		case RequestOutcomeCancelled:
			return -1, nil
		}
		return -1, &RequestError{Outcome: outcome}
	})
}

// ── File dialogs ────────────────────────────────────────────────────────────

// FileFilter is a kind of file a dialog offers.
type FileFilter struct {
	Name       string
	Extensions []string // Without the dot. None: every file.
}

func filtersC(c *mimi.Arena, filters []FileFilter) *mimi.FileFilter {
	out := make([]mimi.FileFilter, len(filters))
	for i, f := range filters {
		out[i] = mimi.FileFilter{
			Type: mimi.TypeFileFilter, Name: optional(c, f.Name),
			ExtensionCount: uint32(len(f.Extensions)), Extensions: c.Strings(f.Extensions),
		}
	}
	return mimi.Array(c, out)
}

func dialogPaths(answer unsafe.Pointer, outcome RequestOutcome) ([]string, error) {
	switch outcome {
	case RequestOutcomeCompleted:
		e := (*mimi.EventDataFileDialogAnswered)(answer)
		return mimi.GoStrings(e.Paths, e.PathCount), nil
	case RequestOutcomeCancelled:
		return nil, nil
	}
	return nil, &RequestError{Outcome: outcome}
}

// OpenDialog is what [OpenFiles] asks for.
type OpenDialog struct {
	Title       string
	Filters     []FileFilter // The user picks one: the first, to start with.
	StartFolder string
	Flags       OpenFileDialogFlags // Several files, or folders.
	Window      *Window             // The window it's for; nil: the focused one.
}

// OpenFiles asks the user for files to open. Its answer is their paths: none if
// the user cancelled.
func OpenFiles(dialog OpenDialog) *Request[[]string] {
	if err := checkNUL("OpenFiles", dialog.StartFolder); err != nil {
		return refuse[[]string](err)
	}
	return ask("mimiShowOpenFileDialog", func(instance mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result {
		return mimi.ShowOpenFileDialog(instance, &mimi.OpenFileDialogInfo{
			Type: mimi.TypeOpenFileDialogInfo, Window: windowHandle(dialog.Window),
			Flags: mimi.OpenFileDialogFlags(dialog.Flags), Title: optional(c, dialog.Title),
			StartFolder: optional(c, dialog.StartFolder),
			FilterCount: uint32(len(dialog.Filters)), Filters: filtersC(c, dialog.Filters),
		}, handle)
	}, dialogPaths)
}

// SaveDialog is what [SaveFile] asks for.
type SaveDialog struct {
	Title       string
	Name        string       // The name it suggests.
	Filters     []FileFilter // The kinds to save as: the first, to start with.
	StartFolder string
	Window      *Window // The window it's for; nil: the focused one.
}

// SaveFile asks the user where to save. Its answer is the path, or "" if the user
// cancelled.
func SaveFile(dialog SaveDialog) *Request[string] {
	if err := checkNUL("SaveFile", dialog.StartFolder, dialog.Name); err != nil {
		return refuse[string](err)
	}
	return ask("mimiShowSaveFileDialog", func(instance mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result {
		return mimi.ShowSaveFileDialog(instance, &mimi.SaveFileDialogInfo{
			Type: mimi.TypeSaveFileDialogInfo, Window: windowHandle(dialog.Window),
			Title: optional(c, dialog.Title), Name: optional(c, dialog.Name), StartFolder: optional(c, dialog.StartFolder),
			FilterCount: uint32(len(dialog.Filters)), Filters: filtersC(c, dialog.Filters),
		}, handle)
	}, func(answer unsafe.Pointer, outcome RequestOutcome) (string, error) {
		paths, err := dialogPaths(answer, outcome)
		if len(paths) == 0 {
			return "", err
		}
		return paths[0], err
	})
}

// ── The clipboard, launching, the trash, notifications ──────────────────────

// ClipboardText asks for the clipboard's text: "" if it holds none.
func ClipboardText() *Request[string] {
	return ask("mimiRequestClipboardText", func(instance mimi.Instance, _ *mimi.Arena, handle *mimi.Request) mimi.Result {
		return mimi.RequestClipboardText(instance, 0, handle)
	}, func(answer unsafe.Pointer, outcome RequestOutcome) (string, error) {
		if outcome != RequestOutcomeCompleted {
			return "", &RequestError{Outcome: outcome}
		}
		return mimi.GoString((*mimi.EventDataClipboardTextReceived)(answer).Text), nil
	})
}

// SetClipboardText puts text on the clipboard.
func SetClipboardText(text string) *Request[struct{}] {
	return ask("mimiSetClipboardText", func(instance mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result {
		return mimi.SetClipboardText(instance, c.String(text), 0, handle)
	}, finished)
}

// OpenPath opens a file or a folder in the app the platform picks for it. The
// window it's from may be nil.
func OpenPath(path string, window *Window) *Request[struct{}] {
	return launch(mimi.LaunchTargetPath, path, window)
}

// OpenURL opens a URL in its app: a browser, or a mail client for mailto:. The
// window it's from may be nil.
func OpenURL(url string, window *Window) *Request[struct{}] {
	return launch(mimi.LaunchTargetUrl, url, window)
}

func launch(kind mimi.LaunchTarget, target string, window *Window) *Request[struct{}] {
	if err := checkNUL("mimiLaunch", target); err != nil {
		return refuse[struct{}](err)
	}
	return ask("mimiLaunch", func(instance mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result {
		return mimi.Launch(instance, &mimi.LaunchInfo{
			Type: mimi.TypeLaunchInfo, Window: windowHandle(window),
			TargetType: kind, Target: c.String(target),
		}, handle)
	}, finished)
}

// MoveToTrash moves files and folders to the trash. The window it's from may be
// nil.
func MoveToTrash(paths []string, window *Window) *Request[struct{}] {
	if err := checkNUL("MoveToTrash", paths...); err != nil {
		return refuse[struct{}](err)
	}
	return ask("mimiMoveToTrash", func(instance mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result {
		return mimi.MoveToTrash(instance, &mimi.TrashInfo{
			Type: mimi.TypeTrashInfo, Window: windowHandle(window),
			PathCount: uint32(len(paths)), Paths: c.Strings(paths),
		}, handle)
	}, finished)
}

// Notification is what [ShowNotification] shows.
type Notification struct {
	ID    string // Another with the same id replaces it; "" is none.
	Title string
	Body  string
}

// ShowNotification shows a notification.
func ShowNotification(n Notification) *Request[struct{}] {
	return ask("mimiShowNotification", func(instance mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result {
		return mimi.ShowNotification(instance, &mimi.NotificationInfo{
			Type: mimi.TypeNotificationInfo,
			Id:   optional(c, n.ID), Title: optional(c, n.Title), Body: optional(c, n.Body),
		}, handle)
	}, finished)
}

// WithdrawNotification takes away the notification shown with an id, if it's
// still there.
func WithdrawNotification(id string) {
	var c mimi.Arena
	defer c.Free()
	check(mimi.WithdrawNotification(verify(), c.String(id)), "mimiWithdrawNotification")
}

func captureWindow(window mimi.Node, path string) *Request[struct{}] {
	if err := checkNUL("Window.Capture", path); err != nil {
		return refuse[struct{}](err)
	}
	return ask("mimiCaptureWindow", func(_ mimi.Instance, c *mimi.Arena, handle *mimi.Request) mimi.Result {
		return mimi.CaptureWindow(window, c.String(path), 0, handle)
	}, finished)
}
