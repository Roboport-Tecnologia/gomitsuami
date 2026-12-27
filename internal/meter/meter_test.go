package meter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Roboport-Tecnologia/gomitsuami"
	"github.com/Roboport-Tecnologia/gomitsuami/internal/generator"
	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
	"github.com/Roboport-Tecnologia/gomitsuami/mitsuamitest"
)

func TestMain(m *testing.M) { mitsuamitest.Main(m) }

var loaded bool

// load builds the plug-in with cgo's compiler, and loads it: once in a process.
func load(t *testing.T) {
	t.Helper()
	if loaded {
		return
	}
	compiler, err := exec.Command("go", "env", "CC").Output()
	if err != nil {
		t.Skipf("there's no go to ask for a C compiler: %v", err)
	}
	command := strings.Fields(string(compiler))
	// Not t.TempDir: Windows deletes no library that's loaded.
	folder, err := os.MkdirTemp("", "meter")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		defer os.RemoveAll(folder)
	}
	library := filepath.Join(folder, map[string]string{"windows": "meter.dll", "darwin": "libmeter.dylib"}[runtime.GOOS])
	if library == folder {
		library = filepath.Join(folder, "libmeter.so")
	}
	args := slices.Concat(command[1:], []string{"-std=gnu11", "-Wall", "-Werror", "-shared", "-I../../mimi/include", "-o", library, "testdata/meter.c"})
	if runtime.GOOS != "windows" {
		args = append(args, "-fPIC")
	}
	if out, err := exec.Command(command[0], args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", command[0], args, err, out)
	}
	if err := mimi.Load(); err != nil {
		t.Fatal(err)
	}
	var c mimi.Arena
	defer c.Free()
	if r := mimi.LoadExtensionLibrary(c.String(library)); r != mimi.Success {
		t.Fatalf("mimiLoadExtensionLibrary: %v", r)
	}
	loaded = true
}

func run(t *testing.T, extensions []string, test func(ui *mitsuamitest.UI, m *Meter)) {
	t.Helper()
	load(t)
	var m *Meter
	mitsuamitest.Run(t, mitsuamitest.Options{App: mitsuami.App{Extensions: extensions}}, func() {
		m = New("Tank", MeterRangeXGO{1, 10}, true, "far too long", "litres", "l")
		mitsuami.NewWindow("Meters", mitsuami.NewColumn(m))
	}, func(ui *mitsuamitest.UI) { test(ui, m) })
}

var enabled = []string{XGOMeterExtensionName}

func TestMeter(t *testing.T) {
	run(t, enabled, func(ui *mitsuamitest.UI, m *Meter) {
		ui.Find(mitsuamitest.Text("Tank: 10 litres")) // A label, a range by value, a flag and an array.
		var heard []string
		var remove func()
		ui.Do(func() {
			if unit := m.Unit(); unit != "litres" {
				t.Errorf("its unit is %q", unit)
			}
			m.SetCallback(func(meter mimi.Node, within MeterRangeXGO, size mimi.Extent2Df, level float64) {
				heard = append(heard, fmt.Sprint("callback ", meter == m.Handle(), within, size, level))
			})
			remove = m.OnLevelChanged(func(level float64, text string) { heard = append(heard, fmt.Sprint("event ", level, " ", text)) })
			m.SetRange(MeterRangeXGO{-2.5, 7})
			m.SetLevel(-1)
			remove()
			m.SetLevel(3)
		})
		want := []string{"callback true {-2.5 7} {3 4} -1", "event -1 Tank: -1 litres", "callback true {-2.5 7} {3 4} 3"}
		if !slices.Equal(heard, want) {
			t.Errorf("it heard %q, not %q", heard, want)
		}
		ui.Find(mitsuamitest.Text("Tank: 3 litres"))
	})
}

func TestRefused(t *testing.T) {
	run(t, enabled, func(ui *mitsuamitest.UI, m *Meter) {
		var refused any
		ui.Do(func() {
			defer func() { refused = recover() }()
			m.SetLevel(11)
		})
		var e *mitsuami.Error
		if err, _ := refused.(error); !errors.As(err, &e) || e.Result != mitsuami.Result(ErrorMeterLevelXGO) || e.Function != "mimiSetMeterLevelXGO" {
			t.Errorf("out of its range, it panics with %v", refused)
		}
		ui.Do(func() {
			defer func() { refused = recover() }()
			m.OnEvent(mimi.TypeEventDataKeyPressed, func(*mimi.EventDataBaseHeader) {})
		})
		if s, _ := refused.(string); !strings.Contains(s, "for an extension's events") {
			t.Errorf("OnEvent with the core's panics with %v", refused)
		}
	})
}

func TestRequest(t *testing.T) {
	run(t, enabled, func(ui *mitsuamitest.UI, m *Meter) {
		if level, err := m.Read().Wait(context.Background()); err != nil || level != 10 {
			t.Errorf("it reads %v, %v", level, err)
		}
		results := make(chan error, 2)
		answer := func(_ float64, err error) { results <- err }
		ui.Do(func() {
			r := m.Read().Then(answer)
			r.Cancel()
		})
		if err := <-results; !errors.Is(err, mitsuami.ErrCancelled) {
			t.Errorf("cancelled, it gives %v", err)
		}
		ui.Do(func() {
			m.Read().Then(answer)
			m.Destroy() // Its end is the request's.
		})
		var e *mitsuami.RequestError
		if err := <-results; !errors.As(err, &e) || e.Outcome != mitsuami.RequestOutcomeCancelled {
			t.Errorf("with its meter gone, it gives %v", err)
		}
	})
}

func TestEventAboutNoNode(t *testing.T) {
	for range 2 { // Handlers go with their app, and the functions come back with the next.
		run(t, enabled, func(ui *mitsuamitest.UI, _ *Meter) {
			var counts []int
			ui.Do(func() {
				remove := OnCounted(func(count int) { counts = append(counts, count) })
				Count()
				remove()
				Count()
			})
			if !slices.Equal(counts, []int{1}) {
				t.Errorf("it counts %v", counts)
			}
		})
	}
}

// The app's code can't unwind into the plug-in: Run panics with it.
func TestPanics(t *testing.T) {
	load(t)
	boom := errors.New("boom")
	for name, use := range map[string]func(m *Meter){
		"event":               func(m *Meter) { m.OnLevelChanged(func(float64, string) { panic(boom) }); m.SetLevel(2) },
		"event about no node": func(*Meter) { OnCounted(func(int) { panic(boom) }); Count() },
		"callback": func(m *Meter) {
			m.SetCallback(func(mimi.Node, MeterRangeXGO, mimi.Extent2Df, float64) { panic(boom) })
			m.SetLevel(2)
		},
		"answer": func(m *Meter) {
			mitsuami.Ask("mimiReadMeterXGO", func(_ mimi.Instance, _ *mimi.Arena, request *mimi.Request) mimi.Result {
				return ReadMeterXGO(m.Handle(), 0, request)
			}, func(*mimi.EventDataBaseHeader, mitsuami.RequestOutcome) (int, error) { panic(boom) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := mitsuamitest.Panics(t, mitsuamitest.Options{App: mitsuami.App{Extensions: enabled}}, func() {
				m := New("Tank", MeterRangeXGO{1, 10}, false, "l")
				mitsuami.NewWindow("Meters", mitsuami.NewColumn(m))
				use(m)
			})
			var p *mitsuami.PanicError
			if !errors.As(err, &p) || !errors.Is(err, boom) || !strings.Contains(string(p.Stack), "meter_test.go") {
				t.Errorf("Run panicked with %v", err)
			}
		})
	}
}

// Its functions are there only while an instance has the extension.
func TestNotEnabled(t *testing.T) {
	load(t)
	if r := SetMeterLevelXGO(1, 1); r != mimi.ErrorFunctionUnsupported {
		t.Errorf("with no app, it gives %v", r)
	}
	mitsuamitest.Run(t, mitsuamitest.Options{}, func() { mitsuami.NewWindow("None", mitsuami.NewText("None")) }, func(ui *mitsuamitest.UI) {
		ui.Do(func() {
			if r := CountMetersXGO(mitsuami.Instance()); r != mimi.ErrorFunctionUnsupported {
				t.Errorf("not enabled, it gives %v", r)
			}
		})
	})
}

func TestGenerator(t *testing.T) {
	const fragment = "testdata/mimi_xgo_meter.xml"
	text, err := os.ReadFile(fragment)
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	write := func(name, from, to string) string {
		file := filepath.Join(folder, name)
		if err := os.WriteFile(file, []byte(strings.ReplaceAll(string(text), from, to)), 0o644); err != nil {
			t.Fatal(err)
		}
		return file
	}
	out := filepath.Join(folder, "out")
	if _, err := generator.Extension(fragment, out, "", true, "it"); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Errorf("a file that isn't there: %v", err)
	}
	file, err := generator.Extension(fragment, out, "", false, "it")
	if err != nil || filepath.Base(file) != "xgometer.gen.go" {
		t.Fatalf("it writes %s, %v", file, err)
	}
	if _, err := generator.Extension(fragment, out, "", true, "it"); err != nil {
		t.Errorf("fresh: %v", err)
	}
	if _, err := generator.Extension(write("more.xml", `name="MIMI_ERROR_METER_LEVEL_XGO"`, `name="MIMI_ERROR_METER_FULL_XGO"`), out, "", true, "it"); err == nil {
		t.Error("another fragment is fresh")
	}
	for name, c := range map[string]struct{ from, to, pkg, want string }{
		"libmitsuami's own": {"MIMI_XGO_meter", "MIMI_ROP_extras", "", "has MIMI_ROP_extras already"},
		"a type it lacks":   {"<type>MimiExtent2Df</type>", "<type>MimiExtent9Df</type>", "", "MimiExtent9Df"},
		"a package's name":  {"", "", "my-app", "can't be a package's name"},
		"code for a value":  {`value="1012000001"`, `value="1); func init() { panic(1) }; const (x = 1"`, "", "isn't a value"},
		"code in a string":  {`value="&quot;MIMI_XGO_meter&quot;"`, `value="&quot;MIMI_XGO_meter&quot;; var x = 1 // &quot;"`, "", "isn't a value"},
		"code for a name":   {"<name>level</name>", "<name>level) { system(\"x\"); } void f(int a</name>", "", "isn't a name"},
		"code for a type":   {"<type>double</type> <name>min", "<type>double x; int</type> <name>min", "", "isn't a name"},
		"another folder":    {`name="MIMI_XGO_meter" number`, `name="MIMI_XGO_/../../../meter" number`, "", "isn't an extension's name"},
		"not a registry":    {"registry>", "other>", "", "no <registry>"},
	} {
		from := fragment
		if c.from != "" {
			from = write("changed.xml", c.from, c.to)
		}
		if _, err := generator.Extension(from, out, c.pkg, false, "it"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
