// Package mitsuami makes desktop apps with each platform's own controls: GTK 4
// or Kirigami on Linux, AppKit on macOS, WinUI 3 on Windows. It stands on
// libmitsuami, mitsuami's C API, which package mimi has one to one.
//
//	func main() {
//		err := mitsuami.Run(mitsuami.App{ID: "com.example.Counter", Name: "Counter"}, func() {
//			clicks := 0
//			label := mitsuami.NewText("Not clicked yet")
//			button := mitsuami.NewButton("Click me")
//			button.OnClicked(func() {
//				clicks++
//				label.SetText(fmt.Sprintf("Clicked %d times", clicks))
//			})
//			column := mitsuami.NewColumn(label, button)
//			column.SetGap(mitsuami.SpacingMd)
//			column.SetPadding(mitsuami.SpacingLg)
//			mitsuami.NewWindow("Counter", column)
//		})
//		if err != nil {
//			log.Fatal(err)
//		}
//	}
//
// # libmitsuami
//
// An app is built without the library, and loads it as it runs: the file the
// environment's MITSUAMI_LIBRARY names, else a copy shipped with the app, else the
// system's. [Run] gives an error if there's none. The README says how to get it, and
// cmd/mitsuami-bundle puts it with an app.
//
// # The app's goroutine
//
// [Run] gives the main goroutine to the platform's loop, and every handler is
// called on it. Nodes are for that goroutine only. Others reach it with [Post]
// or [Do]; a [Request] they can wait for ([Request.Wait]).
//
// The package locks the main goroutine to the process's main thread as it's
// initialised, as macOS needs. Call [Run] from main.
//
// # Errors
//
// A call the library refuses is a mistake in the program, as an index out of
// range is: it panics with an [*Error] that says what's wrong. What can fail in
// a right program (a file dialog, a surface) gives an error.
//
// A panic in a handler ends the app, and [Run] panics with it, as a
// [*PanicError]. [App.OnPanic] can take it instead, and the app goes on.
//
// # Nodes
//
// A node in a window lives until it's destroyed: by [NodeBase.Destroy], with its
// parent, or with the app. One in no tree, never added or detached, lives until
// Destroy or the app's end, whether or not the program still refers to it.
//
// A control of the app's own embeds what it's made of, and is a [Node] by it:
//
//	type Labelled struct {
//		*mitsuami.Container
//		Field *mitsuami.TextInput
//	}
//
// Package extras has mitsuami-extras' controls. [Check], [OnEvent], [Ask] and [Guard]
// are for a control from another extension, on what cmd/mitsuami-gen writes.
package mitsuami
