package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
	ex "github.com/Roboport-Tecnologia/gomitsuami/extras"
	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// This test's program is also the app that TestShipped ships.
func TestMain(m *testing.M) {
	if os.Getenv("MITSUAMI_BUNDLE_APP") == "" {
		os.Exit(m.Run())
	}
	if err := mi.Run(mi.App{Extensions: []string{ex.Name}}, func() {
		ex.NewTextArea("Notes", "").Destroy() // From the plug-in.
		fmt.Println("on", mi.RunningToolkit())
		fmt.Println("loaded", mimi.LibraryPath())
		if maps, err := os.ReadFile("/proc/self/maps"); err == nil { // Linux says which files.
			for line := range strings.Lines(string(maps)) {
				if i := strings.Index(line, "/"); i >= 0 && strings.Contains(line, "libmitsuami") {
					fmt.Println("loaded", strings.TrimSpace(line[i:]))
				}
			}
		}
		mi.Exit()
	}); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// release is a libmitsuami release's files, with a text for each. "->" is a link.
func release() map[string]string {
	const prefix = "libmitsuami-1.2.3-linux-x86_64/usr/local/"
	return map[string]string{
		prefix + "lib/libmitsuami.so.1.2.3":                        "library",
		prefix + "lib/libmitsuami.so.1":                            "-> libmitsuami.so.1.2.3",
		prefix + "lib/libmitsuami.so":                              "-> libmitsuami.so.1",
		prefix + "lib/mitsuami/extensions/libmitsuami_extras.so":   "extras",
		prefix + "include/mitsuami/mitsuami.h":                     "header",
		prefix + "share/licenses/mitsuami/LICENSE-MIT":             "mit",
		prefix + "share/licenses/mitsuami/LICENSE-APACHE":          "apache",
		prefix + "share/licenses/mitsuami/THIRD-PARTY-NOTICES.txt": "notices",
	}
}

var bundled = map[string]string{
	"lib/libmitsuami.so.1":                            "library",
	"lib/mitsuami/extensions/libmitsuami_extras.so":   "extras",
	"share/licenses/mitsuami/LICENSE-MIT":             "mit",
	"share/licenses/mitsuami/LICENSE-APACHE":          "apache",
	"share/licenses/mitsuami/THIRD-PARTY-NOTICES.txt": "notices",
}

func archive(t *testing.T, files map[string]string, compress string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a release for Linux has links, which Windows lets few users make")
	}
	name := filepath.Join(t.TempDir(), "libmitsuami.tar")
	out, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w := tar.NewWriter(out)
	names := make([]string, 0, len(files))
	for file := range files {
		names = append(names, file)
	}
	slices.Sort(names)
	for _, file := range names {
		h := &tar.Header{Name: file, Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(files[file]))}
		if to, link := strings.CutPrefix(files[file], "-> "); link {
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, to, 0
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			_, _ = w.Write([]byte(files[file]))
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out.Close()
	switch compress {
	case "xz":
		if _, err := exec.LookPath("xz"); err != nil {
			t.Skip("there's no xz")
		}
		if out, err := exec.Command("xz", name).CombinedOutput(); err != nil {
			t.Fatalf("xz: %v: %s", err, out)
		}
		return name + ".xz"
	case "gz":
		plain, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		out, err := os.Create(name + ".gz")
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		z := gzip.NewWriter(out)
		_, _ = z.Write(plain)
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return name + ".gz"
	}
	return name
}

// contents is every file in a folder. A link is an error: a bundle has none.
func contents(t *testing.T, folder string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(folder, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is a %v", file, d.Type())
		}
		text, err := os.ReadFile(file)
		name, _ := filepath.Rel(folder, file)
		out[filepath.ToSlash(name)] = string(text)
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}

func same(t *testing.T, got, want map[string]string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("it has %v\nnot %v", got, want)
	}
}

func without(files map[string]string, part string) map[string]string {
	out := map[string]string{}
	for name, text := range files {
		if !strings.Contains(name, part) {
			out[name] = text
		}
	}
	return out
}

func TestBundles(t *testing.T) {
	for _, compress := range []string{"xz", "gz"} {
		t.Run(compress, func(t *testing.T) {
			from, to := archive(t, release(), compress), filepath.Join(t.TempDir(), "app")
			if _, err := bundle(from, to, true); err != nil {
				t.Fatal(err)
			}
			same(t, contents(t, to), bundled)
			// Again, over itself, and without extras: the old one goes.
			if _, err := bundle(from, to, false); err != nil {
				t.Fatal(err)
			}
			same(t, contents(t, to), without(bundled, "extras"))
		})
	}
	for name, prefix := range map[string]string{"an unpacked release": ".", "its prefix": "libmitsuami-1.2.3-linux-x86_64/usr/local"} {
		t.Run(name, func(t *testing.T) {
			from, to := t.TempDir(), t.TempDir()
			if err := unpack(archive(t, release(), "gz"), from); err != nil {
				t.Fatal(err)
			}
			if _, err := bundle(filepath.Join(from, prefix), to, true); err != nil {
				t.Fatal(err)
			}
			same(t, contents(t, to), bundled)
		})
	}
	t.Run("a distribution's library folder", func(t *testing.T) {
		files := map[string]string{}
		for name, text := range release() {
			_, name, _ = strings.Cut(name, "/usr/local/")
			files[strings.Replace(name, "lib/", "lib/x86_64-linux-gnu/", 1)] = text
		}
		to := t.TempDir()
		if _, err := bundle(archive(t, files, "gz"), to, true); err != nil {
			t.Fatal(err)
		}
		same(t, contents(t, to), bundled)
	})
}

// What's refused leaves nothing in the app's folder.
func TestRefuses(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	with := func(name, text string) map[string]string {
		files := release()
		files["libmitsuami-1.2.3-linux-x86_64/usr/local/"+name] = text
		return files
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no library":        {without(release(), "libmitsuami.so"), "there's no lib/libmitsuami.so.1"},
		"no notices":        {without(release(), "THIRD-PARTY"), "THIRD-PARTY-NOTICES.txt"},
		"no extras":         {without(release(), "extras"), "libmitsuami_extras.so"},
		"a file outside":    {map[string]string{"../../escaped": "x"}, "escapes"},
		"a link out of it":  {with("share/licenses/mitsuami/LICENSE-MIT", "-> "+outside), "LICENSE-MIT"},
		"a link up and out": {with("share/licenses/mitsuami/LICENSE-MIT", "-> ../../../../../../secret"), "LICENSE-MIT"},
	} {
		t.Run(name, func(t *testing.T) {
			to := filepath.Join(t.TempDir(), "app")
			_, err := bundle(archive(t, c.files, "gz"), to, true)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("it says %v, not %q", err, c.want)
			}
			if _, err := os.Stat(to); err == nil {
				t.Errorf("it left %v", contents(t, to))
			}
		})
	}
	t.Run("a broken archive", func(t *testing.T) {
		from := archive(t, release(), "xz")
		whole, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(from, whole[:len(whole)-20], 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := bundle(from, t.TempDir(), true); err == nil {
			t.Error("it took it")
		}
	})
}

// Each platform's install, and its app. Windows' has no links, so this runs there.
func TestPlatforms(t *testing.T) {
	install := func(library, extras string) map[string]string {
		return map[string]string{
			library: "library", extras: "extras", "include/mitsuami/mitsuami.h": "header",
			"share/licenses/mitsuami/LICENSE-MIT": "mit", "share/licenses/mitsuami/LICENSE-APACHE": "apache",
			"share/licenses/mitsuami/THIRD-PARTY-NOTICES.txt": "notices",
		}
	}
	app := func(library, extras, licenses string) map[string]string {
		return map[string]string{
			library: "library", extras: "extras", licenses + "/LICENSE-MIT": "mit",
			licenses + "/LICENSE-APACHE": "apache", licenses + "/THIRD-PARTY-NOTICES.txt": "notices",
		}
	}
	linux := install("lib/libmitsuami.so.1", "lib/mitsuami/extensions/libmitsuami_extras.so")
	macos := install("lib/libmitsuami.1.dylib", "lib/mitsuami/extensions/libmitsuami_extras.dylib")
	windows := install("bin/mitsuami.dll", "bin/mitsuami/extensions/mitsuami_extras.dll")
	both := install("lib/libmitsuami.so.1", "lib/mitsuami/extensions/libmitsuami_extras.so")
	both["bin/mitsuami.dll"] = "library"
	for name, c := range map[string]struct {
		from map[string]string
		to   string
		want map[string]string
		err  string
	}{
		"Linux": {linux, "app", app("lib/libmitsuami.so.1", "lib/mitsuami/extensions/libmitsuami_extras.so", "share/licenses/mitsuami"), ""},
		"macOS": {macos, "app", app("lib/libmitsuami.1.dylib", "lib/mitsuami/extensions/libmitsuami_extras.dylib", "share/licenses/mitsuami"), ""},
		"a macOS bundle": {macos, "My App.app", app("Contents/Frameworks/libmitsuami.1.dylib",
			"Contents/Frameworks/mitsuami/extensions/libmitsuami_extras.dylib", "Contents/Resources/licenses/mitsuami"), ""},
		"Windows":                   {windows, "app", app("mitsuami.dll", "mitsuami/extensions/mitsuami_extras.dll", "licenses/mitsuami"), ""},
		"Linux in a macOS bundle":   {linux, "My.app", map[string]string{}, "the library is for Linux"},
		"libraries for two of them": {both, "app", map[string]string{}, "one for Windows"},
	} {
		t.Run(name, func(t *testing.T) {
			from, to := t.TempDir(), filepath.Join(t.TempDir(), c.to)
			for file, text := range c.from {
				file = filepath.Join(from, filepath.FromSlash(file))
				if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(text), 0o644)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := bundle(from, to, true); c.err == "" && err != nil || c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)) {
				t.Errorf("it says %v, not %q", err, c.err)
			}
			same(t, contents(t, to), c.want)
			if c.err != "" {
				return
			}
			if _, err := bundle(from, to, false); err != nil {
				t.Fatal(err)
			}
			same(t, contents(t, to), without(c.want, "extras"))
		})
	}
}

// An app shipped with a real libmitsuami loads it and extras from its own folder,
// wherever that is. MITSUAMI_RELEASE is a release, or an install's prefix, for this
// platform. On macOS the app is a signed bundle.
func TestShipped(t *testing.T) {
	from := os.Getenv("MITSUAMI_RELEASE")
	if from == "" {
		t.Skip("MITSUAMI_RELEASE isn't set to a libmitsuami release or install")
	}
	made, moved := filepath.Join(t.TempDir(), "made"), filepath.Join(t.TempDir(), "moved")
	program := "bin/app"
	switch runtime.GOOS {
	case "darwin":
		made, moved, program = made+".app", moved+".app", "Contents/MacOS/app"
	case "windows":
		program = "app.exe"
	}
	files, err := bundle(from, made, true)
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := copyFile(os.DirFS(filepath.Dir(self)), filepath.Base(self), filepath.Join(made, program), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		sign(t, made, files)
	}
	if err := os.Rename(made, moved); err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) {
		app := exec.Command(filepath.Join(moved, program))
		app.Dir = t.TempDir()
		app.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
			return strings.HasPrefix(v, "MITSUAMI_LIBRARY=") || strings.HasPrefix(v, "MIMI_EXTENSION_PATH=")
		})
		app.Env = append(app.Env, "MITSUAMI_BUNDLE_APP=1")
		out, err := app.CombinedOutput()
		return string(out), err
	}
	out, err := run()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Logf("%s", out)
	var loaded []string
	for line := range strings.Lines(out) {
		if file, ok := strings.CutPrefix(strings.TrimSpace(line), "loaded "); ok {
			loaded = append(loaded, file)
		}
	}
	shipped := func(file string) bool { // Compared as files: a temporary folder may have two names.
		info, err := os.Stat(file)
		return err == nil && slices.ContainsFunc(files, func(ours string) bool {
			its, err := os.Stat(filepath.Join(moved, strings.TrimPrefix(ours, made)))
			return err == nil && os.SameFile(info, its)
		})
	}
	if len(loaded) == 0 {
		t.Error("it doesn't say what it loaded")
	}
	for _, file := range loaded {
		if !shipped(file) {
			t.Errorf("it loaded %s, which isn't its own", file)
		}
	}
	// Without its plug-in it has no extras: they came from there, on every platform.
	for _, file := range files {
		if strings.Contains(file, "extras") {
			if err := os.Remove(filepath.Join(moved, strings.TrimPrefix(file, made))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if out, err := run(); err == nil || !strings.Contains(out, ex.Name) {
		t.Errorf("without the plug-in, it says %v: %s", err, out)
	} else {
		t.Logf("without the plug-in: %s", out)
	}
}

// sign signs a bundle for this Mac alone, as an app's author would with their own
// identity: what's inside first. codesign refuses a bundle laid out wrong.
func sign(t *testing.T, app string, files []string) {
	t.Helper()
	const info = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>app</string>
<key>CFBundleIdentifier</key><string>com.example.mitsuami-bundle</string>
<key>CFBundlePackageType</key><string>APPL</string>
</dict></plist>
`
	if err := os.WriteFile(filepath.Join(app, "Contents/Info.plist"), []byte(info), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("codesign", args...).CombinedOutput(); err != nil {
			t.Fatalf("codesign %v: %v: %s", args, err, out)
		}
	}
	for _, file := range files {
		if strings.HasSuffix(file, ".dylib") {
			run("--force", "--sign", "-", file)
		}
	}
	run("--force", "--sign", "-", app)
	run("--verify", "--deep", "--strict", app)
}
