// Package registry reads mitsuami's registry: mimi.xml and the extensions'
// fragments, laid out as OpenXR's xr.xml.
//
// What a binding may do with a type, a command or a value comes from the
// facts here, never from names (mitsuami-ffi's DESIGN.md §12a).
package registry

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Variable is a struct's member, or a command's or a callback's parameter.
type Variable struct {
	Name     string
	Type     string // The base type: `char` for `const char*`.
	Pointers int
	Const    bool   // What it points to is const.
	Array    string // A fixed array's length: a number or a constant's name.
	Attrs    map[string]string
	Comment  string
}

// Optional says whether it may be NULL.
func (v Variable) Optional() bool { return v.Attrs["optional"] == "true" }

// IsString says whether it's a NUL-terminated string.
func (v Variable) IsString() bool {
	return v.Type == "char" && v.Pointers == 1 && v.Attrs["len"] == "null-terminated"
}

// IsPath says whether its text is a path, in the platform's own encoding.
func (v Variable) IsPath() bool { return v.Attrs["path"] == "true" }

// Counted names the member that counts this array, or "".
func (v Variable) Counted() string {
	if n := v.Attrs["len"]; n != "null-terminated" {
		return n
	}
	return ""
}

// Kinds is the node kinds it takes, or nil when the registry gives none.
func (v Variable) Kinds() []string { return List(v.Attrs["kinds"]) }

// Struct is a struct of the API.
type Struct struct {
	Name      string
	Members   []Variable
	Comment   string
	Attrs     map[string]string
	Extension string // "" for the core's.
}

// StructureType is its `type` member's value, or "".
func (s *Struct) StructureType() string {
	if len(s.Members) == 0 {
		return ""
	}
	return s.Members[0].Attrs["values"]
}

// FuncPointer is a callback's type.
type FuncPointer struct {
	Name    string
	Returns Variable
	Params  []Variable
	Comment string
}

// Handle is an opaque handle's type.
type Handle struct{ Name, Comment string }

// BaseType is a typedef of a plain C type, or a bitmask, whose bits' enum is
// Bits.
type BaseType struct{ Name, C, Bits, Comment string }

// Value is an enum's value or a constant.
type Value struct {
	Name      string
	Value     string // As C writes it: a number, or a quoted string.
	Comment   string
	Attrs     map[string]string
	Extension string
}

// Kinds is the node kinds it's for.
func (v Value) Kinds() []string { return List(v.Attrs["kinds"]) }

// Enum is an enum, or a bitmask's bits.
type Enum struct {
	Name    string
	Bitmask bool
	Comment string
	Values  []Value
}

// Command is a function of the API.
type Command struct {
	Name      string
	Returns   string
	Params    []Variable
	Comment   string
	Attrs     map[string]string
	Extension string
}

// AnyThread says whether any thread may call it.
func (c *Command) AnyThread() bool { return c.Attrs["thread"] == "any" }

// Extension is one of the fragments' extensions.
type Extension struct {
	Name     string
	Commands []string
	Types    []string
}

// Registry is all of it, in the files' order.
type Registry struct {
	BaseTypes    []BaseType
	Handles      []Handle
	FuncPointers []FuncPointer
	Structs      []*Struct
	Enums        []*Enum
	Constants    []Value
	Commands     []*Command
	Extensions   []Extension
	Version      [3]int // MIMI_CURRENT_API_VERSION.

	structs  map[string]*Struct
	enums    map[string]*Enum
	commands map[string]*Command
	typeExt  map[string]string
}

// List splits a comma-separated attribute.
func List(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// Struct finds a struct by its C name, or gives nil.
func (r *Registry) Struct(name string) *Struct { return r.structs[name] }

// Enum finds an enum by its C name, or gives nil.
func (r *Registry) Enum(name string) *Enum { return r.enums[name] }

// Command finds a command by its C name, or gives nil.
func (r *Registry) Command(name string) *Command { return r.commands[name] }

// TypeExtension is the extension a type is of, or "" for the core's.
func (r *Registry) TypeExtension(name string) string { return r.typeExt[name] }

// Base finds a base type or bitmask by its C name, or gives nil.
func (r *Registry) Base(name string) *BaseType {
	for i := range r.BaseTypes {
		if r.BaseTypes[i].Name == name {
			return &r.BaseTypes[i]
		}
	}
	return nil
}

// IsHandle says whether a C type is a handle.
func (r *Registry) IsHandle(name string) bool {
	for _, h := range r.Handles {
		if h.Name == name {
			return true
		}
	}
	return false
}

// FuncPointer finds a callback's type by its C name, or gives nil.
func (r *Registry) FuncPointer(name string) *FuncPointer {
	for i := range r.FuncPointers {
		if r.FuncPointers[i].Name == name {
			return &r.FuncPointers[i]
		}
	}
	return nil
}

// ── XML ─────────────────────────────────────────────────────────────────────

// node is an element, or text when tag is "".
type node struct {
	tag      string
	attrs    map[string]string
	text     string
	children []*node
}

func parseXML(r io.Reader) (*node, error) {
	d := xml.NewDecoder(r)
	root := &node{}
	stack := []*node{root}
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			return root, nil
		}
		if err != nil {
			return nil, err
		}
		top := stack[len(stack)-1]
		switch t := token.(type) {
		case xml.StartElement:
			n := &node{tag: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			top.children = append(top.children, n)
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			top.children = append(top.children, &node{text: string(t)})
		}
	}
}

func (n *node) child(tag string) *node {
	for _, c := range n.children {
		if c.tag == tag {
			return c
		}
	}
	return nil
}

func (n *node) all(tag string) []*node {
	var out []*node
	for _, c := range n.children {
		if c.tag == tag {
			out = append(out, c)
		}
	}
	return out
}

// content is the text in an element, its comments left out.
func (n *node) content() string {
	if n == nil {
		return ""
	}
	if n.tag == "" && n.children == nil {
		return n.text
	}
	var b strings.Builder
	for _, c := range n.children {
		if c.tag != "comment" {
			b.WriteString(c.content())
		}
	}
	return b.String()
}

func (n *node) comment() string {
	if c := n.child("comment"); c != nil {
		return strings.TrimSpace(c.content())
	}
	return strings.TrimSpace(n.attrs["comment"])
}

// ── Reading ─────────────────────────────────────────────────────────────────

// Load reads mimi.xml and every fragment beside it.
func Load(files fs.FS) (*Registry, error) {
	r := &Registry{
		structs:  map[string]*Struct{},
		enums:    map[string]*Enum{},
		commands: map[string]*Command{},
		typeExt:  map[string]string{},
	}
	fragments, err := fs.Glob(files, "mimi_*.xml")
	if err != nil {
		return nil, err
	}
	sort.Strings(fragments)
	for i, name := range append([]string{"mimi.xml"}, fragments...) {
		text, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		if err := r.read(text, i == 0); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return r, nil
}

// Add reads another extension's fragment, on top of what's there.
func (r *Registry) Add(fragment []byte) error {
	if err := r.read(fragment, false); err != nil {
		return err
	}
	return r.validate()
}

var (
	versionPattern = regexp.MustCompile(`\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)`)
	arrayPattern   = regexp.MustCompile(`\[\s*(\w+)\s*\]`)
)

func (r *Registry) read(text []byte, core bool) error {
	doc, err := parseXML(bytes.NewReader(text))
	if err != nil {
		return err
	}
	root := doc.child("registry")
	if root == nil {
		return fmt.Errorf("no <registry>")
	}

	// A fragment's types and commands are its extension's.
	extension := ""
	var ext *node
	if !core {
		if list := root.child("extensions"); list != nil {
			ext = list.child("extension")
		}
		if ext == nil {
			return fmt.Errorf("no <extension>")
		}
		extension = ext.attrs["name"]
	}

	if types := root.child("types"); types != nil {
		for _, t := range types.all("type") {
			if err := r.readType(t, extension); err != nil {
				return err
			}
		}
	}
	for _, e := range root.all("enums") {
		r.readEnum(e, extension)
	}
	if commands := root.child("commands"); commands != nil {
		for _, c := range commands.all("command") {
			proto := c.child("proto")
			if proto == nil {
				return fmt.Errorf("a command without a <proto>")
			}
			command := &Command{
				Name: proto.child("name").content(), Returns: proto.child("type").content(),
				Comment: c.comment(), Attrs: c.attrs, Extension: extension,
			}
			for _, p := range c.all("param") {
				v, err := variable(p.children)
				if err != nil {
					return fmt.Errorf("%s: %w", command.Name, err)
				}
				v.Attrs, v.Comment = p.attrs, p.comment()
				command.Params = append(command.Params, v)
			}
			r.Commands = append(r.Commands, command)
			r.commands[command.Name] = command
		}
	}
	if ext != nil {
		return r.readExtension(ext)
	}
	return nil
}

func (r *Registry) readType(t *node, extension string) error {
	name := t.attrs["name"]
	if name == "" {
		name = t.child("name").content()
	}
	switch t.attrs["category"] {
	case "basetype", "bitmask":
		r.BaseTypes = append(r.BaseTypes, BaseType{
			name, t.child("type").content(), t.attrs["bitvalues"], t.comment(),
		})
	case "handle":
		r.Handles = append(r.Handles, Handle{name, t.comment()})
	case "funcpointer":
		f, err := funcPointer(name, t)
		if err != nil {
			return err
		}
		r.FuncPointers = append(r.FuncPointers, f)
	case "struct":
		s := &Struct{Name: name, Comment: t.comment(), Attrs: t.attrs, Extension: extension}
		for _, m := range t.all("member") {
			v, err := variable(m.children)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			v.Attrs, v.Comment = m.attrs, m.comment()
			s.Members = append(s.Members, v)
		}
		r.Structs = append(r.Structs, s)
		r.structs[name] = s
	case "define":
		if name == "MIMI_CURRENT_API_VERSION" {
			m := versionPattern.FindStringSubmatch(t.content())
			if m == nil {
				return fmt.Errorf("%s isn't a version: %s", name, t.content())
			}
			for i := range r.Version {
				r.Version[i], _ = strconv.Atoi(m[i+1])
			}
		}
	}
	return nil
}

// variable reads `const <type>T</type>* const* <name>n</name>[3]`.
func variable(nodes []*node) (Variable, error) {
	var v Variable
	var before, after strings.Builder
	for _, n := range nodes {
		switch {
		case n.tag == "type":
			v.Type = n.content()
		case n.tag == "name":
			v.Name = n.content()
		case n.tag == "comment":
		case v.Name != "":
			after.WriteString(n.content())
		case v.Type == "":
			v.Const = v.Const || strings.Contains(n.content(), "const")
		default:
			before.WriteString(n.content())
		}
	}
	if v.Type == "" || v.Name == "" {
		return v, fmt.Errorf("a variable without a type or a name")
	}
	v.Pointers = strings.Count(before.String(), "*")
	if m := arrayPattern.FindStringSubmatch(after.String()); m != nil {
		v.Array = m[1]
	}
	return v, nil
}

// funcPointer reads `typedef <type>R</type>* (*<name>PFN</name>)(params);`.
func funcPointer(name string, t *node) (FuncPointer, error) {
	f := FuncPointer{Name: name, Comment: t.comment()}
	at := 0
	for ; at < len(t.children) && t.children[at].tag != "name"; at++ {
		if c := t.children[at]; c.tag == "type" {
			f.Returns.Type = c.content()
		} else if head, _, found := strings.Cut(c.content(), "("); found {
			f.Returns.Pointers = strings.Count(head, "*")
		}
	}
	var param []*node
	flush := func() error {
		if len(param) == 0 {
			return nil
		}
		v, err := variable(param)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		f.Params = append(f.Params, v)
		param = nil
		return nil
	}
	for _, c := range t.children[min(at+1, len(t.children)):] {
		if c.tag == "comment" {
			continue
		}
		if c.tag != "" {
			param = append(param, c)
			continue
		}
		// Text between parameters: `)(const `, `, `, `* `, `);`.
		parts := strings.Split(strings.NewReplacer("(", "", ")", "", ";", "").Replace(c.text), ",")
		for i, part := range parts {
			if i > 0 {
				if err := flush(); err != nil {
					return f, err
				}
			}
			if strings.TrimSpace(part) != "" {
				param = append(param, &node{text: part})
			}
		}
	}
	return f, flush()
}

func (r *Registry) readEnum(e *node, extension string) {
	kind := e.attrs["type"]
	name := e.attrs["name"]
	var enum *Enum
	if kind == "enum" || kind == "bitmask" {
		if enum = r.enums[name]; enum == nil {
			enum = &Enum{Name: name, Bitmask: kind == "bitmask", Comment: e.comment()}
			r.Enums = append(r.Enums, enum)
			r.enums[name] = enum
		}
	}
	for _, v := range e.all("enum") {
		if _, ok := v.attrs["value"]; !ok {
			continue
		}
		if enum != nil {
			enum.Values = append(enum.Values, value(v, extension))
		} else {
			r.Constants = append(r.Constants, value(v, extension))
		}
	}
}

func value(v *node, extension string) Value {
	return Value{v.attrs["name"], v.attrs["value"], v.comment(), v.attrs, extension}
}

func (r *Registry) readExtension(e *node) error {
	ext := Extension{Name: e.attrs["name"]}
	for _, require := range e.all("require") {
		for _, item := range require.children {
			name := item.attrs["name"]
			switch item.tag {
			case "type":
				ext.Types = append(ext.Types, name)
				r.typeExt[name] = ext.Name
			case "command":
				ext.Commands = append(ext.Commands, name)
			case "enum":
				if _, ok := item.attrs["value"]; !ok {
					continue // Its own enum's value, read with it.
				}
				group := item.attrs["extends"]
				if group == "" {
					r.Constants = append(r.Constants, value(item, ext.Name))
					continue
				}
				enum := r.enums[group]
				if enum == nil {
					return fmt.Errorf("%s extends %s, which isn't there", name, group)
				}
				enum.Values = append(enum.Values, value(item, ext.Name))
			}
		}
	}
	r.Extensions = append(r.Extensions, ext)
	return nil
}
