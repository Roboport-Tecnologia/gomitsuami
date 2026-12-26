package main

import (
	"archive/tar"
	"compress/gzip"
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
		ex.NewTextArea("Notes", "").Destroy()
		fmt.Println("on", mi.RunningToolkit())
		maps, _ := os.ReadFile("/proc/self/maps")
		for line := range strings.Lines(string(maps)) {
			if i := strings.Index(line, "/"); i >= 0 && strings.Contains(line, "libmitsuami") {
				fmt.Println("loaded", strings.TrimSpace(line[i:]))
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
		"no library":        {without(release(), "libmitsuami.so"), "no lib/libmitsuami.so.1"},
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

// An app shipped with a real release loads the library and extras from its own
// folder, wherever that is. MITSUAMI_RELEASE is the release.
func TestShipped(t *testing.T) {
	from := os.Getenv("MITSUAMI_RELEASE")
	if from == "" || runtime.GOOS != "linux" {
		t.Skip("MITSUAMI_RELEASE isn't set to a libmitsuami release for Linux")
	}
	made := filepath.Join(t.TempDir(), "made")
	if _, err := bundle(from, made, true); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := copyFile(os.DirFS(filepath.Dir(self)), filepath.Base(self), filepath.Join(made, "bin/app"), 0o755); err != nil {
		t.Fatal(err)
	}
	installed, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	installed = filepath.Join(installed, "moved")
	if err := os.Rename(made, installed); err != nil {
		t.Fatal(err)
	}
	app := exec.Command(filepath.Join(installed, "bin/app"))
	app.Dir = t.TempDir()
	app.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "MITSUAMI_LIBRARY=") || strings.HasPrefix(v, "MIMI_EXTENSION_PATH=")
	})
	app.Env = append(app.Env, "MITSUAMI_BUNDLE_APP=1")
	out, err := app.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, file := range []string{fmt.Sprintf("lib/libmitsuami.so.%d", mimi.CurrentAPIVersion.Major()), "lib/" + extras} {
		if !strings.Contains(string(out), "loaded "+filepath.Join(installed, file)+"\n") {
			t.Errorf("it didn't load its own %s:\n%s", file, out)
		}
	}
	t.Logf("%s", out)
	for line := range strings.Lines(string(out)) {
		if file, ok := strings.CutPrefix(line, "loaded "); ok && !strings.HasPrefix(file, installed) {
			t.Errorf("it loaded %s", file)
		}
	}
}
