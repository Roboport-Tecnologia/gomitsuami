// Command mitsuami-bundle puts libmitsuami in the folder an app ships in: go
// build makes the program, and copies no library beside it.
//
//	mitsuami-bundle [-extras=false] <libmitsuami> <folder>
//
// The library comes from a libmitsuami release (its .tar.xz, or that unpacked) or
// from the folder one is installed under, such as /usr/local. Its platform is the
// app's. The files go where mimi.Load looks, with extras' plug-in where the library
// does, and the licences that must go with them:
//
//	Linux, and macOS without a bundle: the program is <folder>/bin/<program>
//	  lib/libmitsuami.so.1 (libmitsuami.1.dylib)
//	  lib/mitsuami/extensions/libmitsuami_extras.so (.dylib)
//	  share/licenses/mitsuami/
//	macOS, where <folder> is <name>.app: Contents/MacOS/<program>
//	  Contents/Frameworks/libmitsuami.1.dylib
//	  Contents/Frameworks/mitsuami/extensions/libmitsuami_extras.dylib
//	  Contents/Resources/licenses/mitsuami/
//	Windows: <folder>\<program>.exe
//	  mitsuami.dll
//	  mitsuami\extensions\mitsuami_extras.dll
//	  licenses\mitsuami\
//
// The program is the app's to put there, and so is signing: on macOS after this, as
// a file added to a signed bundle breaks its signature. The toolkit isn't copied:
// GTK, or Qt with Kirigami, and the Windows App Runtime are the user's system's.
package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// platform is how libmitsuami is installed on one, and how an app ships it there.
type platform struct {
	name    string
	library string   // Its file.
	extras  string   // The plug-in's, in extensions beside the library, which looks there.
	from    []string // The folders an install has the library in, under its prefix.
	to      layout
}

// layout is where an app has the library and the licences.
type layout struct{ library, licenses string }

const (
	extensions = "mitsuami/extensions"
	licenses   = "share/licenses/mitsuami" // An install's, on every platform.
)

var (
	unix      = layout{"lib", licenses}
	appBundle = layout{"Contents/Frameworks", "Contents/Resources/licenses/mitsuami"} // Signing wants code in one and data in the other.
	major     = mimi.CurrentAPIVersion.Major()
	platforms = []platform{
		{"Linux", fmt.Sprintf("libmitsuami.so.%d", major), "libmitsuami_extras.so", []string{"lib", "lib64", "lib/*-linux-gnu"}, unix},
		{"macOS", fmt.Sprintf("libmitsuami.%d.dylib", major), "libmitsuami_extras.dylib", []string{"lib"}, unix},
		{"Windows", "mitsuami.dll", "mitsuami_extras.dll", []string{"bin"}, layout{".", "licenses/mitsuami"}},
	}
)

// The library's, and those of what's built into it. All are to go with it.
var licenseFiles = []string{"LICENSE-MIT", "LICENSE-APACHE", "THIRD-PARTY-NOTICES.txt"}

func main() {
	withExtras := flag.Bool("extras", true, "copy mitsuami-extras' plug-in too")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: mitsuami-bundle [-extras=false] <libmitsuami's .tar.xz or folder> <the app's folder>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 2 {
		flag.Usage()
		os.Exit(2)
	}
	files, err := bundle(flag.Arg(0), flag.Arg(1), *withExtras)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mitsuami-bundle:", err)
		os.Exit(1)
	}
	for _, file := range files {
		fmt.Println(file)
	}
}

// bundle copies the library from a release or an install to an app's folder, and
// gives the files it wrote.
func bundle(from, to string, withExtras bool) ([]string, error) {
	given := from // What messages name, not where it's unpacked.
	info, err := os.Stat(from)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		unpacked, err := os.MkdirTemp("", "mitsuami-bundle")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(unpacked)
		if err := unpack(from, unpacked); err != nil {
			return nil, fmt.Errorf("%s: %w", from, err)
		}
		from = unpacked
	}
	tree := os.DirFS(from)
	for i, p := range platforms {
		library, prefix, err := find(tree, p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", given, err)
		}
		if library == "" {
			continue
		}
		for _, other := range platforms[i+1:] {
			if also, _, _ := find(tree, other); also != "" {
				return nil, fmt.Errorf("%s: it has a library for %s and one for %s", given, p.name, other.name)
			}
		}
		if strings.EqualFold(filepath.Ext(filepath.Clean(to)), ".app") {
			if p.name != "macOS" {
				return nil, fmt.Errorf("%s is a macOS bundle, and the library is for %s", to, p.name)
			}
			p.to = appBundle
		}
		return p.ship(tree, library, prefix, to, withExtras)
	}
	var names []string
	for _, p := range platforms {
		names = append(names, p.from[0]+"/"+p.library)
	}
	return nil, fmt.Errorf("%s: there's no %s in it: is it a libmitsuami release, or the folder one is installed under?", given, strings.Join(names, ", "))
}

// ship copies the library, and what goes with it, from an install to an app's
// folder.
func (p platform) ship(tree fs.FS, library, prefix, to string, withExtras bool) ([]string, error) {
	type file struct {
		from, to string
		mode     fs.FileMode
	}
	files := []file{{library, path.Join(p.to.library, p.library), 0o755}}
	extras := path.Join(extensions, p.extras)
	if withExtras {
		files = append(files, file{path.Join(path.Dir(library), extras), path.Join(p.to.library, extras), 0o755})
	}
	for _, license := range licenseFiles {
		files = append(files, file{path.Join(prefix, licenses, license), path.Join(p.to.licenses, license), 0o644})
	}
	// All are looked for before any is written: half a bundle may look whole.
	for _, f := range files {
		if _, err := fs.Stat(tree, f.from); err != nil {
			return nil, fmt.Errorf("the library is there, but not what goes with it: %w", err)
		}
	}
	var written []string
	for _, f := range files {
		out := filepath.Join(to, filepath.FromSlash(f.to))
		if err := copyFile(tree, f.from, out, f.mode); err != nil {
			return nil, err
		}
		written = append(written, out)
	}
	if !withExtras { // One from an earlier run would ship still.
		if err := os.Remove(filepath.Join(to, filepath.FromSlash(path.Join(p.to.library, extras)))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return written, nil
}

// find is where a platform's library is, and the prefix it's installed under: the
// folder itself, or the one a release has in it. It's "" if there's none.
func find(tree fs.FS, p platform) (library, prefix string, err error) {
	for _, prefix := range []string{".", "usr/local", "usr", "*/usr/local"} {
		for _, folder := range p.from {
			found, err := fs.Glob(tree, path.Join(prefix, folder, p.library))
			if err != nil {
				return "", "", err
			}
			if len(found) > 1 {
				return "", "", fmt.Errorf("it has more than one %s: %s", p.library, strings.Join(found, ", "))
			}
			if len(found) == 1 {
				up := path.Dir(found[0])
				for range strings.Count(folder, "/") + 1 {
					up = path.Dir(up)
				}
				return found[0], up, nil
			}
		}
	}
	return "", "", nil
}

// copyFile writes it aside first: a program running with the old one keeps it.
func copyFile(tree fs.FS, from, to string, mode fs.FileMode) error {
	in, err := tree.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(to), ".mitsuami-bundle")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // Nothing, once it's renamed.
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Chmod(mode), out.Close()); err != nil {
		return err
	}
	return os.Rename(out.Name(), to)
}

// unpack takes the files of a .tar.xz or a .tar.gz out into a folder, and nothing
// outside it, whatever the archive says.
func unpack(archive, folder string) error {
	in, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer in.Close()
	switch {
	case strings.HasSuffix(archive, ".tar.gz"), strings.HasSuffix(archive, ".tgz"):
		plain, err := gzip.NewReader(in)
		if err != nil {
			return err
		}
		return untar(plain, folder)
	case strings.HasSuffix(archive, ".tar.xz"):
		// Go's library reads no xz, and this module depends on nothing else.
		xz := exec.Command("xz", "--decompress", "--stdout")
		var why strings.Builder
		xz.Stdin, xz.Stderr = in, &why
		plain, err := xz.StdoutPipe()
		if err != nil {
			return err
		}
		if err := xz.Start(); err != nil {
			return fmt.Errorf("it takes the xz program (or give the folder it unpacks to): %w", err)
		}
		err = untar(plain, folder)
		if err != nil {
			_ = xz.Process.Kill() // It may still be writing what nobody will read.
		}
		if failed := xz.Wait(); failed != nil && why.Len() > 0 {
			return errors.New(strings.TrimSpace(why.String()))
		} else if err == nil {
			err = failed
		}
		return err
	}
	return errors.New("it's neither a folder, a .tar.xz nor a .tar.gz")
}

func untar(plain io.Reader, folder string) error {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer root.Close()
	files := tar.NewReader(plain)
	for {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			_, err = io.Copy(io.Discard, plain) // To its end, where xz checks it.
			return err
		}
		if err != nil {
			return err
		}
		name := path.Clean(header.Name)
		switch header.Typeflag {
		case tar.TypeReg:
			if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
				return err
			}
			out, err := root.Create(name)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, files)
			if err := errors.Join(err, out.Close()); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// Linux's libmitsuami.so.1 is one, to the file beside it. No other is needed, and
			// one that leads elsewhere could have anything of this machine's copied.
			if strings.Contains(header.Linkname, "/") || header.Linkname == ".." {
				continue
			}
			if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
				return err
			}
			if err := root.Symlink(header.Linkname, name); err != nil {
				return err
			}
		}
	}
}
