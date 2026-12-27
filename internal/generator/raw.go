package generator

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Roboport-Tecnologia/gomitsuami/internal/registry"
)

// The raw layer: package mimi, the C API one to one.
//
// bridge.gen.h and .c hold the table of the library's functions, a C function
// per command that calls through it, and one per callback type that calls Go.
// Only numbers and pointers cross to Go's side of the bridge: a handle and a
// `void *` go as uintptr_t (they're ids and the app's own data, which Go must
// not take for pointers), and a struct passed by value goes by its address.
// The C compiler checks the rest against the header.

type raw struct {
	r     *registry.Registry // All there is, to look things up in.
	out   *registry.Registry // What's written: all of it, or an app's extension.
	names map[string]string  // C name to Go name, with its package's if it's another's.
}

var (
	cName = regexp.MustCompile("`([A-Za-z_][A-Za-z0-9_]*)((?:\\.|::|->)[A-Za-z_0-9.]+)?(\\(\\))?`")
)

// pascal turns MENU_BUTTON into MenuButton.
func pascal(upper string) string {
	var b strings.Builder
	for _, word := range strings.Split(upper, "_") {
		if word == "" {
			continue
		}
		b.WriteString(word[:1] + strings.ToLower(word[1:]))
	}
	return b.String()
}

// rawValueName turns MIMI_FILE_DRAG_DROP_ROP into FileDragDropROP.
func rawValueName(r *registry.Registry, v registry.Value) string {
	name := strings.TrimPrefix(v.Name, "MIMI_")
	if v.Extension != "" {
		tag := strings.Split(v.Extension, "_")[1]
		if bare, ok := strings.CutSuffix(name, "_"+tag); ok {
			return pascal(bare) + tag
		}
		if bare, ok := strings.CutPrefix(name, tag+"_"); ok {
			return tag + pascal(strings.ToUpper(bare))
		}
	}
	return pascal(name)
}

func rawTypeName(c string) string {
	if bare, ok := strings.CutPrefix(c, "PFN_mimi"); ok {
		return "PFN" + bare
	}
	return strings.TrimPrefix(c, "Mimi")
}

func exported(name string) string { return strings.ToUpper(name[:1]) + name[1:] }

// param is a C parameter's name, clear of Go's keywords.
func param(name string) string {
	switch name {
	case "type", "range", "func", "map", "string", "len", "error":
		return name + "_"
	}
	return name
}

func newRaw(r *registry.Registry) *raw { return newRawBeside(r, r, nil) }

// newRawBeside writes out, what a registry has beyond package mimi, whose names are
// given.
func newRawBeside(r, out *registry.Registry, mimi map[string]string) *raw {
	w := &raw{r: r, out: out, names: map[string]string{}}
	owner := map[string]string{}
	claim := func(c, name string) {
		if there, ok := mimi[c]; ok {
			w.names[c] = "mimi." + there
			return
		}
		if other, taken := owner[name]; taken && other != c {
			fail("%s and %s are both %s in Go", other, c, name)
		}
		owner[name] = c
		w.names[c] = name
	}
	for _, t := range r.BaseTypes {
		claim(t.Name, rawTypeName(t.Name))
	}
	for _, h := range r.Handles {
		claim(h.Name, rawTypeName(h.Name))
	}
	for _, f := range r.FuncPointers {
		claim(f.Name, rawTypeName(f.Name))
	}
	for _, s := range r.Structs {
		claim(s.Name, rawTypeName(s.Name))
	}
	for _, e := range r.Enums {
		if !e.Bitmask {
			claim(e.Name, rawTypeName(e.Name))
		}
		for _, v := range e.Values {
			claim(v.Name, rawValueName(r, v))
		}
	}
	for _, v := range r.Constants {
		claim(v.Name, rawValueName(r, v))
	}
	for _, c := range r.Commands {
		claim(c.Name, exported(strings.TrimPrefix(c.Name, "mimi")))
	}
	return w
}

// docs turns the C names in a comment into Go's, as links.
func (w *raw) docs(text string) string {
	return cName.ReplaceAllStringFunc(text, func(s string) string {
		m := cName.FindStringSubmatch(s)
		if m[1] == "NULL" {
			return "nil"
		}
		name, ok := w.names[m[1]]
		if !ok {
			return s
		}
		if m[2] != "" {
			field := strings.TrimLeft(m[2], ".:->")
			if w.r.Struct(m[1]) != nil && !strings.Contains(field, ".") {
				return "[" + name + "." + exported(field) + "]"
			}
			return "[" + name + "]." + exported(field)
		}
		return "[" + name + "]"
	})
}

var scalars = map[string]struct {
	goType string
	size   int
}{
	"char": {"byte", 1}, "uint8_t": {"uint8", 1}, "int32_t": {"int32", 4}, "uint32_t": {"uint32", 4},
	"int64_t": {"int64", 8}, "uint64_t": {"uint64", 8}, "float": {"float32", 4}, "double": {"float64", 8},
}

func (w *raw) baseType(c string) string {
	if s, ok := scalars[c]; ok {
		return s.goType
	}
	name, ok := w.names[c]
	if !ok {
		fail("no Go type for %s", c)
	}
	return name
}

// goType is a variable's type in package mimi.
func (w *raw) goType(v registry.Variable) string {
	t := ""
	switch {
	case v.Type == "void" && v.Pointers == 1 && v.Const:
		t = "unsafe.Pointer" // A struct chained on `next`.
	case v.Type == "void" && v.Pointers >= 1:
		// The app's own data, or a platform's object: a number to Go.
		t = strings.Repeat("*", v.Pointers-1) + "uintptr"
	default:
		t = strings.Repeat("*", v.Pointers) + w.baseType(v.Type)
	}
	if v.Array != "" {
		t = "[" + w.arrayLen(v.Array) + "]" + t
	}
	return t
}

func (w *raw) arrayLen(n string) string {
	if name, ok := w.names[n]; ok {
		return name
	}
	return n
}

// layout gives a type's size and alignment on a 64-bit target.
func (w *raw) layout(v registry.Variable) (size, align int) {
	if v.Pointers > 0 {
		size, align = 8, 8
	} else if s, ok := scalars[v.Type]; ok {
		size, align = s.size, s.size
	} else if s := w.r.Struct(v.Type); s != nil {
		size, align, _ = w.structLayout(s)
	} else if w.r.IsHandle(v.Type) || w.r.FuncPointer(v.Type) != nil {
		size, align = 8, 8
	} else if b := w.r.Base(v.Type); b != nil {
		size, align = w.layout(registry.Variable{Type: b.C})
	} else if e := w.r.Enum(v.Type); e != nil {
		size, align = 4, 4
	} else {
		fail("no layout for %s", v.Type)
	}
	if v.Array != "" {
		n, err := strconv.Atoi(v.Array)
		if err != nil {
			for _, c := range w.r.Constants {
				if c.Name == v.Array {
					n, _ = strconv.Atoi(c.Value)
				}
			}
		}
		if n == 0 {
			fail("no length for %s[%s]", v.Name, v.Array)
		}
		size *= n
	}
	return size, align
}

func (w *raw) structLayout(s *registry.Struct) (size, align int, offsets []int) {
	align = 1
	for _, m := range s.Members {
		n, a := w.layout(m)
		size = (size + a - 1) / a * a
		offsets = append(offsets, size)
		size += n
		align = max(align, a)
	}
	return (size + align - 1) / align * align, align, offsets
}

func writeRaw(r *registry.Registry, files map[string]string) {
	w := newRaw(r)
	files["mimi/types.gen.go"] = w.types()
	files["mimi/commands.gen.go"] = w.commands()
	files["mimi/callbacks.gen.go"] = w.callbacks()
	files["mimi/bridge.gen.h"] = w.bridgeHeader()
	files["mimi/bridge.gen.c"] = w.bridgeSource()
}

// ── Types and values ────────────────────────────────────────────────────────

func (w *raw) types() string {
	var o writer
	o.p("%spackage mimi\n\nimport \"unsafe\"\n", header)
	o.p("// CurrentAPIVersion is the API these bindings were generated for: what")
	o.p("// [ApplicationInfo.ApiVersion] takes.")
	o.p("const CurrentAPIVersion Version = %d<<48 | %d<<32 | %d\n", w.r.Version[0], w.r.Version[1], w.r.Version[2])
	w.writeTypes(&o)
	return o.String()
}

// writeTypes writes the types and values, and what checks the structs' layout.
func (w *raw) writeTypes(o *writer) {
	for _, t := range w.out.BaseTypes {
		o.doc("", w.docs(t.Comment))
		o.p("type %s %s\n", w.names[t.Name], w.baseType(t.C))
	}
	for _, h := range w.out.Handles {
		o.doc("", w.docs(h.Comment))
		o.p("type %s uintptr\n", w.names[h.Name])
	}
	for _, e := range w.out.Enums {
		name := w.names[e.Name]
		if e.Bitmask {
			// Its values are of the flags' type, which was written above.
			for _, t := range w.r.BaseTypes {
				if t.Bits == e.Name {
					name = w.names[t.Name]
				}
			}
			if name == "" {
				fail("no flags for %s", e.Name)
			}
		} else if !strings.Contains(name, ".") { // Else it's package mimi's, with more values.
			o.doc("", w.docs(e.Comment))
			o.p("type %s int32\n", name)
		}
		if len(e.Values) == 0 {
			continue
		}
		o.p("const (")
		for _, v := range e.Values {
			o.doc("\t", w.docs(v.Comment))
			o.p("\t%s %s = %s", w.names[v.Name], name, v.Value)
		}
		o.p(")\n")
	}
	for _, v := range w.out.Constants {
		o.doc("", w.docs(v.Comment))
		t := ""
		if c := v.Attrs["type"]; c == "MimiBool32" {
			t = " " + w.names[c]
		}
		o.p("const %s%s = %s\n", w.names[v.Name], t, v.Value)
	}
	for _, s := range w.out.Structs {
		o.doc("", w.docs(s.Comment))
		name := w.names[s.Name]
		o.p("type %s struct {", name)
		for _, m := range s.Members {
			o.doc("\t", w.docs(m.Comment))
			o.p("\t%s %s", exported(m.Name), w.goType(m))
		}
		o.p("}\n")
	}
	if len(w.out.Structs) == 0 {
		return
	}
	if w.out == w.r {
		o.p("// Each struct is laid out as C's: bridge.gen.c checks the header's against")
		o.p("// the same numbers.")
	} else {
		o.p("// Each struct is laid out as C's.")
	}
	o.p("var (")
	for _, s := range w.out.Structs {
		size, _, offsets := w.structLayout(s)
		name := w.names[s.Name]
		o.p("\t_ = [1]struct{}{}[unsafe.Sizeof(%s{})-%d]", name, size)
		for i, m := range s.Members {
			o.p("\t_ = [1]struct{}{}[unsafe.Offsetof(%s{}.%s)-%d]", name, exported(m.Name), offsets[i])
		}
	}
	o.p(")")
}

// ── Commands ────────────────────────────────────────────────────────────────

// byValue says whether a variable is a struct passed by value.
func (w *raw) byValue(v registry.Variable) bool {
	return v.Pointers == 0 && w.r.Struct(v.Type) != nil
}

// number says whether a variable crosses the bridge as a uintptr_t.
func (w *raw) number(v registry.Variable) bool {
	if v.Pointers == 0 {
		return w.r.IsHandle(v.Type) || w.r.FuncPointer(v.Type) != nil
	}
	return v.Type == "void" && v.Pointers == 1 && !v.Const
}

// bridgeType is a parameter's C type on Go's side of the bridge.
func (w *raw) bridgeType(v registry.Variable) string {
	switch {
	case w.number(v):
		return "uintptr_t"
	case v.Pointers > 0 || v.Array != "" || w.byValue(v):
		if (v.Pointers <= 1 && v.Type != "void" || v.Type == "void" && v.Pointers == 2) && !w.holdsPointers(v.Type) {
			return "uint8_t*"
		}
		return "void*"
	}
	c := v.Type
	if b := w.r.Base(c); b != nil {
		for w.r.Base(c) != nil {
			c = w.r.Base(c).C
		}
	} else if w.r.Enum(c) != nil {
		c = "int32_t"
	}
	return c
}

// holdsPointers says whether a Go value of a C type has pointers in it. cgo
// checks what a void * argument is in for pointers to Go's memory, the whole of
// it: an output that's a field of the app's struct would be refused for its
// neighbours. So what holds none goes as bytes, which it doesn't check.
func (w *raw) holdsPointers(c string) bool {
	if c == "void" {
		return false // Two stars: the app's data, or an object, as a number.
	}
	if s := w.r.Struct(c); s != nil {
		for _, m := range s.Members {
			if m.Pointers > 0 && !w.number(m) || w.holdsPointers(m.Type) {
				return true
			}
		}
	}
	return false
}

func (w *raw) bridgeDecl(c *registry.Command) string {
	var params []string
	for _, p := range c.Params {
		params = append(params, w.bridgeType(p)+" "+p.Name)
	}
	if params == nil {
		params = []string{"void"}
	}
	ret := w.bridgeType(registry.Variable{Type: c.Returns})
	return fmt.Sprintf("%s go_%s(%s)", ret, c.Name, strings.Join(params, ", "))
}

// Commands package mimi writes by hand, around the generated call: once an
// instance is made it takes the functions of the extensions it enabled, and
// destroying it forgets them.
var wrapped = map[string]string{
	"mimiCreateInstance":  "createInstance",
	"mimiDestroyInstance": "destroyInstance",
}

func (w *raw) commands() string {
	var o writer
	o.p("%spackage mimi\n\n// #include \"bridge.gen.h\"\nimport \"C\"\n\nimport \"unsafe\"\n", header)
	for _, c := range w.r.Commands {
		name := w.names[c.Name]
		if hidden, ok := wrapped[c.Name]; ok {
			name = hidden
			o.p("// %s is %s's call alone.", name, w.names[c.Name])
		} else {
			w.commandDocs(&o, c)
		}
		w.writeCommand(&o, c, name, "go_"+c.Name)
	}
	o.p("// extensionCommands is how many functions each extension adds: what")
	o.p("// [CreateInstance] takes for those an instance enables.")
	o.p("var extensionCommands = map[string]int{")
	for _, e := range w.r.Extensions {
		o.p("\t%q: %d,", e.Name, len(e.Commands))
	}
	o.p("}")
	return o.String()
}

func (w *raw) commandDocs(o *writer, c *registry.Command) {
	o.doc("", w.docs(c.Comment))
	if c.AnyThread() {
		o.p("//\n// Any thread may call it.")
	}
}

// writeCommand writes a command's Go function: a call of a C function, given what
// goes before the command's own arguments.
func (w *raw) writeCommand(o *writer, c *registry.Command, name, function string, first ...string) {
	var params []string
	args := first
	for _, p := range c.Params {
		n := param(p.Name)
		t := w.goType(p)
		to := "%s"
		if w.bridgeType(p) == "uint8_t*" {
			to = "(*C.uint8_t)(%s)"
		}
		switch {
		case p.Array != "":
			params = append(params, n+" *"+t)
			args = append(args, fmt.Sprintf(to, "unsafe.Pointer("+n+")"))
		case w.byValue(p):
			params = append(params, n+" "+t)
			args = append(args, fmt.Sprintf(to, "unsafe.Pointer(&"+n+")"))
		case strings.HasSuffix(w.bridgeType(p), "*"):
			params = append(params, n+" "+t)
			args = append(args, fmt.Sprintf(to, "unsafe.Pointer("+n+")"))
		default:
			params = append(params, n+" "+t)
			args = append(args, fmt.Sprintf("C.%s(%s)", w.bridgeType(p), n))
		}
	}
	ret := w.baseType(c.Returns)
	o.p("func %s(%s) %s {", name, strings.Join(params, ", "), ret)
	o.p("\treturn %s(C.%s(%s))", ret, function, strings.Join(args, ", "))
	o.p("}\n")
}

// ── Callbacks ───────────────────────────────────────────────────────────────

// goCallbacks is the callback types Go functions can stand for: those that
// give back a userData, which finds the function.
func (w *raw) goCallbacks() []registry.FuncPointer {
	var out []registry.FuncPointer
	for _, f := range w.out.FuncPointers {
		if n := len(f.Params); n > 0 {
			last := f.Params[n-1]
			if last.Type == "void" && last.Pointers == 1 && !last.Const {
				out = append(out, f)
			}
		}
	}
	return out
}

func callbackName(f registry.FuncPointer) string { return strings.TrimPrefix(f.Name, "PFN_mimi") }

func (w *raw) callbacks() string {
	var o writer
	o.p("%spackage mimi\n\n// #include \"bridge.gen.h\"\nimport \"C\"\n\nimport \"unsafe\"\n", header)
	w.writeCallbacks(&o, "guard()()", "userDataValue")
	return o.String()
}

// writeCallbacks writes the callbacks' types, and for each that Go functions can
// stand for what C calls: given what's deferred there, and what finds the function.
func (w *raw) writeCallbacks(o *writer, guard, value string) {
	callbacks := w.goCallbacks()
	for _, f := range w.out.FuncPointers {
		o.doc("", w.docs(f.Comment))
		o.p("type %s uintptr\n", w.names[f.Name])
	}
	for _, f := range callbacks {
		name := callbackName(f)
		own := f.Params[:len(f.Params)-1]
		var params, exportParams, args []string
		for _, p := range own {
			t := w.goType(p)
			params = append(params, param(p.Name)+" "+t)
			n := param(p.Name)
			switch w.bridgeType(p) {
			case "void*", "uint8_t*":
				exportParams = append(exportParams, n+" unsafe.Pointer")
				if w.byValue(p) {
					args = append(args, fmt.Sprintf("*(*%s)(%s)", t, n))
				} else {
					args = append(args, fmt.Sprintf("(%s)(%s)", t, n))
				}
			default:
				exportParams = append(exportParams, fmt.Sprintf("%s C.%s", n, w.bridgeType(p)))
				args = append(args, fmt.Sprintf("%s(%s)", t, n))
			}
		}
		ret, exportRet := "", ""
		if f.Returns.Pointers > 0 {
			ret, exportRet = " uintptr", " (result C.uintptr_t)"
		} else if f.Returns.Type != "void" {
			fail("%s returns %s", f.Name, f.Returns.Type)
		}
		o.p("// %s is a Go function for a [%s], without its userData.", name, w.names[f.Name])
		o.p("type %s func(%s)%s\n", name, strings.Join(params, ", "), ret)
		o.p("// Call%s is the [%s] that calls the [%s] its userData is", name, w.names[f.Name], name)
		if w.out == w.r {
			o.p("// for: see [NewUserData].")
		} else {
			o.p("// for: see [mimi.NewUserData].")
		}
		pointer := "C.go_cb_" + name
		if w.out != w.r {
			pointer = "C.pointer_" + name + "()"
		}
		o.p("var Call%s = %s(uintptr(%s))\n", name, w.names[f.Name], pointer)
		o.p("//export goCallback%s", name)
		o.p("func goCallback%s(%s)%s {", name,
			strings.Join(append(exportParams, "userData C.uintptr_t"), ", "), exportRet)
		o.p("\tdefer %s", guard)
		o.p("\tif f, ok := %s(uintptr(userData)).(%s); ok {", value, name)
		call := fmt.Sprintf("f(%s)", strings.Join(args, ", "))
		if ret != "" {
			call = "result = C.uintptr_t(" + call + ")"
		}
		o.p("\t\t%s\n\t}", call)
		if ret != "" {
			o.p("\treturn result")
		}
		o.p("}\n")
	}
}

// ── The bridge ──────────────────────────────────────────────────────────────

func (w *raw) headers() []string {
	out := []string{"mitsuami.h"}
	for _, e := range w.r.Extensions {
		out = append(out, "mitsuami_"+strings.ToLower(strings.TrimPrefix(e.Name, "MIMI_"))+".h")
	}
	return out
}

const cHeader = "/* Code generated by internal/gen from registry/. DO NOT EDIT. */\n\n"

func (w *raw) bridgeHeader() string {
	var o writer
	o.p("%s#ifndef GOMITSUAMI_BRIDGE_H\n#define GOMITSUAMI_BRIDGE_H\n\n#include <stdint.h>\n", cHeader)
	o.p("/* Finds the core's functions in the library loaded, with dlsym or its like. */")
	o.p("void go_load_core(void* (*find)(void* library, const char* name), void* library);")
	o.p("/* Takes an enabled extension's functions from the instance. Gives how many. */")
	o.p("int go_load_extension(uintptr_t instance, const char* extension);")
	o.p("void go_forget_extensions(void);\n")
	for _, c := range w.r.Commands {
		o.p("%s;", w.bridgeDecl(c))
	}
	o.p("")
	for _, f := range w.goCallbacks() {
		// Its own type is the .c file's: Go takes only its address.
		o.p("extern void* const go_cb_%s;", callbackName(f))
	}
	o.p("\n#endif")
	return o.String()
}

func (w *raw) cDecl(v registry.Variable) string {
	c := v.Type + strings.Repeat("*", v.Pointers)
	if v.Const {
		c = "const " + c
	}
	return c
}

func (w *raw) bridgeSource() string {
	var o writer
	o.p("%s#include <stddef.h>\n#include <string.h>\n", cHeader)
	for _, h := range w.headers() {
		o.p("#include <mitsuami/%s>", h)
	}
	o.p("\n#include \"bridge.gen.h\"\n#include \"_cgo_export.h\"\n")
	o.p("#if UINTPTR_MAX != UINT64_MAX\n#error \"gomitsuami supports 64-bit targets only\"\n#endif\n")

	o.p("static struct {")
	for _, c := range w.r.Commands {
		o.p("  PFN_%s %s;", c.Name, c.Name)
	}
	o.p("} library;\n")

	o.p("void go_load_core(void* (*find)(void* library, const char* name), void* from) {")
	for _, c := range w.r.Commands {
		if c.Extension == "" {
			o.p("  library.%s = (PFN_%s)find(from, \"%s\");", c.Name, c.Name, c.Name)
		}
	}
	o.p("}\n")

	o.p("static const struct {\n  const char* extension;\n  const char* name;\n  PFN_mimiVoidFunction* slot;\n} extension_functions[] = {")
	for _, e := range w.r.Extensions {
		for _, c := range e.Commands {
			o.p("    {\"%s\", \"%s\", (PFN_mimiVoidFunction*)&library.%s},", e.Name, c, c)
		}
	}
	o.p("};\n")
	o.p(`int go_load_extension(uintptr_t instance, const char* extension) {
  int found = 0;
  for (size_t i = 0; i < sizeof extension_functions / sizeof *extension_functions; i++) {
    if (strcmp(extension_functions[i].extension, extension) != 0) continue;
    PFN_mimiVoidFunction function = NULL;
    if (library.mimiGetInstanceProcAddr((MimiInstance)instance, extension_functions[i].name,
                                        &function) == MIMI_SUCCESS &&
        function) {
      *extension_functions[i].slot = function;
      found++;
    }
  }
  return found;
}

void go_forget_extensions(void) {
  for (size_t i = 0; i < sizeof extension_functions / sizeof *extension_functions; i++)
    *extension_functions[i].slot = NULL;
}
`)
	for _, c := range w.r.Commands {
		var args []string
		for _, p := range c.Params {
			switch {
			case w.byValue(p):
				args = append(args, fmt.Sprintf("*(const %s*)%s", p.Type, p.Name))
			case p.Array != "":
				args = append(args, fmt.Sprintf("(%s*)%s", p.Type, p.Name))
			case p.Type == "char" && p.Pointers == 2:
				args = append(args, fmt.Sprintf("(const char* const*)%s", p.Name))
			default:
				args = append(args, fmt.Sprintf("(%s)%s", w.cDecl(p), p.Name))
			}
		}
		// A function the library lacks, or of an extension not enabled, says
		// so as the library does.
		missing := "0"
		if c.Returns == "MimiResult" {
			missing = "MIMI_ERROR_FUNCTION_UNSUPPORTED"
		}
		o.p("%s {", w.bridgeDecl(c))
		o.p("  if (!library.%s) return %s;", c.Name, missing)
		o.p("  return library.%s(%s);\n}\n", c.Name, strings.Join(args, ", "))
	}

	for _, f := range w.goCallbacks() {
		name := callbackName(f)
		var params, args []string
		for _, p := range f.Params {
			params = append(params, w.cDecl(p)+" "+p.Name)
			switch {
			case w.byValue(p):
				args = append(args, "&"+p.Name)
			case w.number(p):
				args = append(args, "(uintptr_t)"+p.Name)
			case p.Pointers > 0:
				args = append(args, "(void*)"+p.Name)
			default:
				args = append(args, p.Name)
			}
		}
		ret := f.Returns.Type + strings.Repeat("*", f.Returns.Pointers)
		body := fmt.Sprintf("goCallback%s(%s);", name, strings.Join(args, ", "))
		if ret != "void" {
			body = "return (" + ret + ")" + body
		}
		o.p("static %s call_%s(%s) {\n  %s\n}", ret, name, strings.Join(params, ", "), body)
		// Typed by the header first, so the compiler checks its signature.
		o.p("static const %s typed_%s = call_%s;", f.Name, name, name)
		o.p("void* const go_cb_%s = (void*)call_%s;\n", name, name)
		_ = args
	}

	o.p("/* The structs and the values, as Go has them. */")
	for _, s := range w.r.Structs {
		size, _, offsets := w.structLayout(s)
		o.p("_Static_assert(sizeof(%s) == %d, \"%s\");", s.Name, size, s.Name)
		for i, m := range s.Members {
			o.p("_Static_assert(offsetof(%s, %s) == %d, \"%s.%s\");", s.Name, m.Name, offsets[i], s.Name, m.Name)
		}
	}
	var values []registry.Value
	for _, e := range w.r.Enums {
		values = append(values, e.Values...)
	}
	values = append(values, w.r.Constants...)
	sort.SliceStable(values, func(i, j int) bool { return values[i].Name < values[j].Name })
	for _, v := range values {
		if !strings.HasPrefix(v.Value, "\"") {
			o.p("_Static_assert(%s == %s, \"%s\");", v.Name, v.Value, v.Name)
		}
	}
	return o.String()
}
