package generator

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Roboport-Tecnologia/gomitsuami/internal/registry"
)

// The idiomatic layer's generated half: enums, a type per node kind with that
// kind's properties and events, and every node's layout.
//
// What a type has comes from the registry's facts: a property's kinds and
// default, an event's kinds and what turns it on (enabledby), the kinds a call
// takes (kinds on its node parameter), MimiLayoutInfo's masks. What the
// registry can't say, how a name reads in Go, is the vocabulary below and in
// features.go.

// homeTag is the tag of mitsuami's own extensions, whose names drop it here:
// MimiFileDragROP is FileDrag. Another author's keep theirs.
const homeTag = "ROP"

// Types that differ from the kind's name: rows are generic, so these are what
// the hand-written ListView[T], TableView[T] and TreeView[T] stand on.
var kindTypes = map[string]string{
	"LIST": "ListViewBase", "TABLE": "TableViewBase", "TREE": "TreeViewBase",
	"DRAWN": "DrawnView", "GPU_SURFACE": "GPUSurface",
}

// Property names that differ from the property's, where two families' meet.
var propertyNames = map[string]string{
	"COLOR.TEXT": "TEXT_COLOR", "COLOR.COLOR_WELL": "COLOR", "ENUM.SCROLL_AXES": "AXES",
}

// Events whose handlers need more than a function: what's by hand.
var handWrittenEvents = []string{
	"MimiEventDataNodeDestroyed", "MimiEventDataMenuOpening", "MimiEventDataRowSelectionChanged",
	"MimiEventDataRowActivated", "MimiEventDataRowsMoved", "MimiEventDataTreeRowExpandedChanged",
	"MimiEventDataTableSortChanged",
}

var eventNames = map[string]string{
	"MimiEventDataNodeResized":  "SIZE_CHANGED",
	"MimiEventDataDrawnAction":  "ACCESSIBILITY_ACTION",
	"MimiEventDataDrawnPointer": "POINTER",
}

// C structs passed whole, and their types in values.go.
var valueTypes = map[string]string{
	"MimiOffset2Df": "Point", "MimiExtent2Df": "Size", "MimiRect2Df": "Rect",
	"MimiColor": "Color", "MimiSurfaceSize": "SurfaceSize",
}

var families = []struct{ name, enum, goType, setType string }{
	{"TEXT", "MimiTextProperty", "string", "string"},
	{"BOOL", "MimiBoolProperty", "bool", "bool"},
	{"NUMBER", "MimiNumberProperty", "float64", "float64"},
	{"ENUM", "MimiEnumProperty", "", ""},
	{"COLOR", "MimiColorProperty", "Color", "Colorer"},
	{"STRINGS", "MimiStringsProperty", "[]string", "...string"},
	{"INDEX", "MimiIndexProperty", "int", "int"},
}

type kind struct {
	value   string // MIMI_NODE_KIND_BUTTON
	bare    string // BUTTON
	goType  string
	create  string
	text    string
	comment string
}

type prop struct {
	family, value, name, goType, setType, comment string
	kinds                                         []string
	defaults                                      map[string]string
	path                                          bool // Its text is a path.
	enables                                       bool // An event's switch: its handlers set it.
}

type field struct{ name, goType, read string }

type event struct {
	s        *registry.Struct
	kinds    []string
	enablers []string
	fields   []field
}

type api struct {
	r      *registry.Registry
	raw    *raw
	kinds  []kind
	props  []prop
	events []event
	names  map[string]string // C name to Go name, for the docs.
	heard  map[string]string // An event's C name, whole or short, to its method.
}

func upperSnake(camel string) string {
	var b strings.Builder
	for i, c := range camel {
		if i > 0 && unicode.IsUpper(c) && !unicode.IsUpper(rune(camel[i-1])) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToUpper(c))
	}
	return b.String()
}

// goName is a name from the registry's words: TEST_ID is TestID.
func goName(upper string) string {
	var b strings.Builder
	for _, word := range strings.Split(upper, "_") {
		switch word {
		case "ID", "URL", "GPU":
			b.WriteString(word)
		default:
			b.WriteString(pascal(word))
		}
	}
	return b.String()
}

func (a *api) typeName(c string) string {
	name := strings.TrimPrefix(c, "Mimi")
	if ext := a.r.TypeExtension(c); ext != "" && strings.Split(ext, "_")[1] == homeTag {
		name = strings.TrimSuffix(name, homeTag)
	}
	return name
}

// flagsOf is the bitmask type of a bits' enum.
func (a *api) flagsOf(e *registry.Enum) string {
	for _, t := range a.r.BaseTypes {
		if t.Bits == e.Name {
			return t.Name
		}
	}
	fail("no flags for %s", e.Name)
	return ""
}

func (a *api) enumType(e *registry.Enum) string {
	if e.Bitmask {
		return a.typeName(a.flagsOf(e))
	}
	return a.typeName(e.Name)
}

// valueName is an enum's value here: SpacingMd, FileDropAnyFile.
func (a *api) valueName(e *registry.Enum, v registry.Value) string {
	name := a.raw.names[v.Name]
	if v.Extension != "" && strings.Split(v.Extension, "_")[1] == homeTag {
		name = strings.TrimSuffix(name, homeTag)
	}
	if e.Bitmask {
		name = strings.TrimSuffix(name, "Bit") + a.flagSuffix(e)
	}
	return name
}

// flagSuffix tells a bitmask's values from those of an enum of the same names:
// ToolkitGtk is a Toolkit, ToolkitGtkFlag a ToolkitFlags.
func (a *api) flagSuffix(bits *registry.Enum) string {
	for _, v := range bits.Values {
		name := strings.Replace(v.Name, "_BIT", "", 1)
		for _, e := range a.r.Enums {
			for _, other := range e.Values {
				if other.Name == name {
					return "Flag"
				}
			}
		}
	}
	return ""
}

// public leaves out the enums this layer's own types replace, a struct's mask,
// which its setters fill, and flags with no bits yet.
func (a *api) public(e *registry.Enum) bool {
	for _, s := range a.r.Structs {
		for _, m := range s.Members {
			if m.Name == "mask" && a.r.Base(m.Type) != nil && a.r.Base(m.Type).Bits == e.Name {
				return false
			}
		}
	}
	return e.Name != "MimiStructureType" && e.Name != "MimiNodeKind" &&
		!strings.HasSuffix(e.Name, "Property") && len(e.Values) > 0
}

// publicType is the type here of a C enum or bitmask, or "".
func (a *api) publicType(c string) string {
	if b := a.r.Base(c); b != nil && b.Bits != "" {
		if e := a.r.Enum(b.Bits); e != nil && a.public(e) {
			return a.typeName(c)
		}
	}
	if e := a.r.Enum(c); e != nil && a.public(e) {
		return a.typeName(c)
	}
	return ""
}

// withoutKind drops a member's first words when every kind that has it ends
// with them, so it's named alike on each: BUTTON_STYLE is STYLE, while
// TEXT_STYLE, which a text input has too, stays.
func withoutKind(name string, kinds []string) string {
	if len(kinds) == 0 || slices.Contains(kinds, "all") {
		return name
	}
	words := strings.Split(name, "_")
	for n := len(words) - 1; n > 0; n-- {
		prefix := strings.Join(words[:n], "_")
		every := true
		for _, k := range kinds {
			bare := strings.TrimPrefix(k, "MIMI_NODE_KIND_")
			if bare != prefix && !strings.HasSuffix(bare, "_"+prefix) {
				every = false
			}
		}
		if every {
			return strings.Join(words[n:], "_")
		}
	}
	return name
}

func writeAPI(r *registry.Registry, files map[string]string) {
	a := &api{r: r, raw: newRaw(r), names: map[string]string{}}
	a.read()
	files["enums.gen.go"] = a.writeEnums()
	files["nodes.gen.go"] = a.writeNodes()
}

func (a *api) read() {
	for _, v := range a.r.Enum("MimiNodeKind").Values {
		create := v.Attrs["create"]
		if create == "extension" {
			continue // An extension's call makes it.
		}
		bare := strings.TrimPrefix(v.Name, "MIMI_NODE_KIND_")
		t := kindTypes[bare]
		if t == "" {
			t = goName(bare)
		}
		a.kinds = append(a.kinds, kind{v.Name, bare, t, create, v.Attrs["text"], v.Comment})
	}
	for _, f := range families {
		for _, v := range a.r.Enum(f.enum).Values {
			bare := strings.TrimPrefix(v.Name, "MIMI_"+f.name+"_PROPERTY_")
			p := prop{
				family: f.name, value: v.Name, name: bare, goType: f.goType, setType: f.setType,
				comment: v.Comment, kinds: v.Kinds(), defaults: map[string]string{},
				path: v.Attrs["path"] == "true",
			}
			if other := propertyNames[f.name+"."+bare]; other != "" {
				p.name = other
			}
			if f.name == "ENUM" {
				p.goType = a.publicType(v.Attrs["enum"])
				p.setType = p.goType
				if p.goType == "" {
					fail("%s: no enum", v.Name)
				}
			}
			value, ok := v.Attrs["default"]
			if !ok {
				fail("%s has no default", v.Name)
			}
			if v.Attrs["encoding"] != "" {
				fail("%s: text in the platform's encoding isn't bound yet", v.Name)
			}
			p.defaults[""] = value
			for _, pair := range strings.Fields(v.Attrs["defaults"]) {
				k, d, _ := strings.Cut(pair, "=")
				p.defaults[k] = d
			}
			a.props = append(a.props, p)
		}
	}
	for _, s := range a.r.Structs {
		if s.Attrs["parentstruct"] != "MimiEventDataNodeHeader" || s.Extension != "" {
			continue
		}
		enabledby := registry.List(s.Attrs["enabledby"])
		byCall := false
		for _, e := range enabledby {
			if strings.HasPrefix(e, "mimi") {
				byCall = true
				continue
			}
			for i := range a.props {
				if a.props[i].value == e {
					a.props[i].enables = true
				}
			}
		}
		if byCall || slices.Contains(handWrittenEvents, s.Name) {
			continue // By hand, with the call that turns it on.
		}
		a.events = append(a.events, event{s, registry.List(s.Attrs["kinds"]), enabledby, a.fields(s)})
	}

	for _, e := range a.r.Enums {
		if a.public(e) {
			a.names[e.Name] = a.enumType(e)
			if e.Bitmask {
				a.names[a.flagsOf(e)] = a.enumType(e)
			}
			for _, v := range e.Values {
				a.names[v.Name] = a.valueName(e, v)
			}
		}
	}
	for c, t := range valueTypes {
		a.names[c] = t
	}
	for _, t := range []string{"Length", "Edges", "Track", "GridPlacement", "Shortcut"} {
		a.names["Mimi"+t] = t
	}
	for _, k := range a.kinds {
		a.names[k.value] = strings.TrimSuffix(k.goType, "Base")
	}
	// The docs name an event whole or by its own words: SURFACE_RESIZED.
	a.heard = map[string]string{}
	for _, e := range a.events {
		whole := e.s.StructureType()
		a.heard[whole] = a.eventName(e)
		a.heard[strings.TrimPrefix(whole, "MIMI_TYPE_EVENT_DATA_")] = a.eventName(e)
	}
	for c, name := range featureDocs {
		a.names[c] = name
	}
}

// fields is an event's members after the header it starts as.
func (a *api) fields(s *registry.Struct) []field {
	own := s.Members[len(a.r.Struct(s.Attrs["parentstruct"]).Members):]
	counts := map[string]bool{}
	for _, m := range own {
		counts[m.Counted()] = true
	}
	var out []field
	for _, m := range own {
		if counts[m.Name] {
			continue
		}
		c := "e." + exported(m.Name)
		t, read := "", ""
		switch {
		case m.IsString():
			t, read = "string", "mimi.GoString("+c+")"
		case m.Pointers > 0:
			fail("%s.%s: no Go type yet", s.Name, m.Name)
		case m.Type == "MimiBool32":
			t, read = "bool", c+".Bool()"
		case m.Type == "int32_t" || m.Type == "uint32_t":
			t, read = "int", "int("+c+")"
		case m.Type == "float" || m.Type == "double":
			t, read = "float64", "float64("+c+")"
		case valueTypes[m.Type] != "":
			t = valueTypes[m.Type]
			read = strings.ToLower(t[:1]) + t[1:] + "From(" + c + ")"
		case a.publicType(m.Type) != "":
			t = a.publicType(m.Type)
			read = t + "(" + c + ")"
		default:
			fail("%s.%s: no Go type for %s", s.Name, m.Name, m.Type)
		}
		out = append(out, field{param(m.Name), t, read})
	}
	return out
}

// docs turns the registry's C names into this layer's.
func (a *api) docs(text string) string {
	return cName.ReplaceAllStringFunc(text, func(s string) string {
		m := cName.FindStringSubmatch(s)
		switch m[1] {
		case "MIMI_TRUE":
			return "true"
		case "MIMI_FALSE":
			return "false"
		case "NULL", "MIMI_NULL_HANDLE":
			return "nil"
		}
		if name, ok := a.heard[m[1]]; ok && m[2] == "" {
			return name
		}
		if name, ok := a.names[m[1]]; ok {
			if m[2] != "" {
				return "[" + name + "]" + m[2]
			}
			return "[" + name + "]"
		}
		if name, ok := a.raw.names[m[1]]; ok {
			return "[mimi." + name + "]"
		}
		return s
	})
}

// ── Enums ───────────────────────────────────────────────────────────────────

func (a *api) writeEnums() string {
	var o writer
	o.p("%spackage mitsuami\n", header)
	owner := map[string]string{}
	claim := func(name, c string) {
		if other, taken := owner[name]; taken {
			fail("%s and %s are both %s", other, c, name)
		}
		owner[name] = c
	}
	for _, k := range a.kinds {
		claim(k.goType, k.value)
	}
	for _, e := range a.r.Enums {
		if !a.public(e) {
			continue
		}
		t := a.enumType(e)
		claim(t, e.Name)
		under, format := "int32", "enumString"
		if e.Bitmask {
			under, format = "uint64", "flagsString"
		}
		if comment := a.docs(e.Comment); comment != "" {
			o.doc("", comment)
		} else {
			o.doc("", fmt.Sprintf("%s is mitsuami's %s.", t, e.Name))
		}
		o.p("type %s %s\n\nconst (", t, under)
		for _, v := range e.Values {
			name := a.valueName(e, v)
			claim(name, v.Name)
			o.doc("\t", a.docs(v.Comment))
			o.p("\t%s %s = %s", name, t, v.Value)
		}
		o.p(")\n")
		o.p("var names%s = map[%s]string{", t, t)
		for _, v := range e.Values {
			name := a.valueName(e, v)
			o.p("\t%s: %q,", name, name)
		}
		o.p("}\n")
		o.p("func (v %s) String() string { return %s(%q, v, names%s) }\n", t, format, t, t)
	}
	return o.String()
}

// ── Nodes ───────────────────────────────────────────────────────────────────

var methodPattern = regexp.MustCompile(`(?m)^func \(n \$T\) (\w+)\(`)

func (a *api) here(p registry.Variable, k *kind) bool {
	kinds := p.Kinds()
	if k == nil {
		return slices.Contains(kinds, "all")
	}
	return slices.Contains(kinds, k.value)
}

func (a *api) propsOf(k *kind) []prop {
	var out []prop
	for _, p := range a.props {
		all := slices.Contains(p.kinds, "all")
		if p.enables || (k == nil) != all || k != nil && !slices.Contains(p.kinds, k.value) {
			continue
		}
		// A kind's own text is its Text where it's a label or a field's value.
		if k != nil && p.value == k.text &&
			(p.value == "MIMI_TEXT_PROPERTY_LABEL" || p.value == "MIMI_TEXT_PROPERTY_VALUE") {
			p.name = "TEXT"
		} else {
			p.name = withoutKind(p.name, p.kinds)
		}
		out = append(out, p)
	}
	return out
}

// eventsOf is the events a kind's type has, each with the property that turns
// it on there, or "".
func (a *api) eventsOf(k *kind) (events []event, enablers []string) {
	kindsOf := func(value string) []string {
		for _, p := range a.props {
			if p.value == value {
				return p.kinds
			}
		}
		return nil
	}
	for _, e := range a.events {
		everywhere, enabler := slices.Contains(e.kinds, "all"), ""
		if !everywhere {
			for _, by := range e.enablers {
				if slices.Contains(kindsOf(by), "all") {
					everywhere, enabler = true, by
				}
			}
		}
		if k == nil || everywhere {
			if k == nil && everywhere {
				events, enablers = append(events, e), append(enablers, enabler)
			}
			continue
		}
		if slices.Contains(e.kinds, k.value) {
			events, enablers = append(events, e), append(enablers, "")
			continue
		}
		for _, by := range e.enablers {
			if slices.Contains(kindsOf(by), k.value) {
				events, enablers = append(events, e), append(enablers, by)
				break
			}
		}
	}
	return events, enablers
}

func (a *api) eventName(e event) string {
	if name := eventNames[e.s.Name]; name != "" {
		return "On" + goName(name)
	}
	kinds := slices.Clone(e.kinds)
	for _, by := range e.enablers {
		for _, p := range a.props {
			if p.value == by {
				kinds = append(kinds, p.kinds...)
			}
		}
	}
	return "On" + goName(withoutKind(upperSnake(strings.TrimPrefix(e.s.Name, "MimiEventData")), kinds))
}

func (a *api) writeNodes() string {
	var o writer
	o.p("%spackage mitsuami\n\nimport (\n\t\"unsafe\"\n\n\t\"github.com/Roboport-Tecnologia/gomitsuami/mimi\"\n)\n", header)

	base := a.writeMembers(&o, nil, nil)
	a.writeLayout(&o, base)
	a.writeLayoutStruct(&o)
	for i := range a.kinds {
		k := &a.kinds[i]
		comment := a.docs(k.comment)
		if comment == "" {
			comment = "A " + strings.ToLower(strings.ReplaceAll(k.bare, "_", " ")) + "."
		}
		if strings.HasSuffix(k.goType, "Base") {
			comment = strings.TrimSuffix(k.goType, "Base") + "'s part that doesn't depend on its items' type. " + comment
		}
		o.doc("", k.goType+": "+comment)
		o.p("type %s struct{ NodeBase }\n", k.goType)
		if k.create == "mimiCreateNode" {
			a.writeConstructor(&o, k)
		}
		a.writeMembers(&o, k, base)
	}

	o.p("// newOfKind is an empty node of a kind's type, for one the library made.")
	o.p("func newOfKind(kind mimi.NodeKind) Node {\n\tswitch kind {")
	for _, k := range a.kinds {
		o.p("\tcase mimi.%s:\n\t\treturn &%s{}", a.raw.names[k.value], k.goType)
	}
	o.p("\t}\n\treturn &NodeBase{}\n}\n")

	o.p("// dispatch gives an event to its node's handlers.")
	o.p("func (n *NodeBase) dispatch(event *mimi.EventDataBaseHeader) {\n\tswitch event.Type {")
	for _, e := range a.events {
		var types, reads []string
		for _, f := range e.fields {
			types = append(types, f.goType)
			reads = append(reads, f.read)
		}
		o.p("\tcase mimi.%s:", a.raw.names[e.s.StructureType()])
		if len(e.fields) > 0 {
			o.p("\t\te := (*mimi.%s)(unsafe.Pointer(event))", a.raw.names[e.s.Name])
			var vars []string
			for i := range reads {
				vars = append(vars, "v"+strconv.Itoa(i))
			}
			o.p("\t\t%s := %s", strings.Join(vars, ", "), strings.Join(reads, ", "))
			reads = vars
		}
		o.p("\t\tfor _, f := range n.handlers[event.Type] {\n\t\t\tf.call.(func(%s))(%s)\n\t\t}",
			strings.Join(types, ", "), strings.Join(reads, ", "))
	}
	o.p("\tdefault:\n\t\tn.dispatchByHand(event)\n\t}\n}")
	return o.String()
}

func (a *api) writeConstructor(o *writer, k *kind) {
	holds := a.here(a.r.Command("mimiAppendChildren").Params[0], k)
	var params []string
	text, doc := `""`, "makes one"
	if k.text != "" {
		name := strings.ToLower(strings.TrimPrefix(k.text, "MIMI_TEXT_PROPERTY_"))
		if name == "label" || name == "value" {
			name = "text"
		}
		params = append(params, name+" string")
		text = name
		doc += " with its " + name
	}
	if holds {
		params = append(params, "children ...Node")
		doc += ", holding children"
	}
	doc = strings.Replace(doc, "makes one, holding", "makes one holding", 1)
	o.p("// New%s %s. It's in no tree until it's put in one.", k.goType, doc)
	o.p("func New%s(%s) *%s {\n\tn := &%s{}", k.goType, strings.Join(params, ", "), k.goType, k.goType)
	for _, p := range a.props {
		if p.value == k.text && p.path {
			o.p("\tmustNotNUL(\"New%s\", %s)", k.goType, text)
		}
	}
	o.p("\tn.create(n, mimi.%s, %s)", a.raw.names[k.value], text)
	if holds {
		o.p("\tn.Add(children...)")
	}
	o.p("\treturn n\n}\n")
}

// writeMembers writes a kind's members, or every node's (nil). It gives their
// names; taken are the base's, which none may hide.
func (a *api) writeMembers(o *writer, k *kind, taken map[string]string) map[string]string {
	t, value := "NodeBase", ""
	if k != nil {
		t, value = k.goType, k.value
	}
	names := map[string]string{}
	claim := func(name, what string) {
		if other := names[name] + taken[name]; other != "" {
			fail("%s.%s is both %s and %s", t, name, other, what)
		}
		names[name] = what
	}
	receiver := "func (n *" + t + ") "

	for _, p := range a.propsOf(k) {
		name := goName(p.name)
		claim(name, p.value)
		claim("Set"+name, p.value)
		constant := "mimi." + a.raw.names[p.value]
		def, own := p.defaults[value]
		if !own {
			def = p.defaults[""]
		}
		family := pascal(p.family)
		ret, call := p.goType, fmt.Sprintf("n.get%s(%s)", family, constant)
		if p.family == "ENUM" {
			call = fmt.Sprintf("getEnum[%s](n.Base(), %s)", p.goType, constant)
		}
		doc := a.docs(p.comment)
		if doc == "" {
			doc = "its " + strings.ToLower(strings.ReplaceAll(p.name, "_", " ")) + "."
		}
		o.doc("", name+": "+doc)
		if def == "platform" {
			o.p("//\n// It's the platform's own, and false, until something sets it.")
			ret = "(value " + p.goType + ", set bool)"
		} else if p.family != "TEXT" && p.family != "STRINGS" {
			call = "first(" + call + ")"
		}
		o.p("%s%s() %s { return %s }\n", receiver, name, ret, call)

		o.p("// Set%s sets [%s.%s].", name, t, name)
		setter := family
		if p.path {
			setter = "Path"
		}
		switch {
		case p.family == "ENUM":
			o.p("%sSet%s(value %s) { setEnum(n.Base(), %s, value) }\n", receiver, name, p.setType, constant)
		default:
			o.p("%sSet%s(value %s) { n.set%s(%s, value) }\n", receiver, name, p.setType, setter, constant)
		}
	}

	events, enablers := a.eventsOf(k)
	for i, e := range events {
		name := a.eventName(e)
		claim(name, e.s.Name)
		var params []string
		for _, f := range e.fields {
			params = append(params, f.name+" "+f.goType)
		}
		enabler := "0"
		if enablers[i] != "" {
			enabler = "mimi." + a.raw.names[enablers[i]]
		}
		o.doc("", name+": "+a.docs(e.s.Comment))
		o.p("//\n// It adds a handler, and gives what takes it away again.")
		o.p("%s%s(handler func(%s)) (remove func()) {\n\treturn n.on(mimi.%s, %s, handler)\n}\n",
			receiver, name, strings.Join(params, ", "), a.raw.names[e.s.StructureType()], enabler)
	}

	for _, v := range a.r.Enum("MimiMenuTarget").Values {
		if !a.here(registry.Variable{Attrs: v.Attrs}, k) {
			continue
		}
		bare := strings.TrimPrefix(v.Name, "MIMI_MENU_TARGET_")
		name := goName(withoutKind(bare, v.Kinds()))
		target := "MenuTarget" + pascal(bare)
		claim("Set"+name, v.Name)
		o.p("// Set%s sets its %s: choosing an item calls its action.", name,
			strings.ToLower(strings.ReplaceAll(withoutKind(bare, v.Kinds()), "_", " ")))
		o.p("// No entries: none.")
		o.p("%sSet%s(entries ...MenuEntry) { n.setMenu(%s, entries) }\n", receiver, name, target)
		// The property that has it built as it opens names it as its target.
		for _, p := range a.r.Enum("MimiBoolProperty").Values {
			if p.Attrs["target"] != v.Name || k != nil && !slices.Contains(p.Kinds(), k.value) {
				continue
			}
			claim("Build"+name, p.Name)
			o.p("// Build%s has it built each time it opens, for one that depends on what's", name)
			o.p("// selected then; nil stops it.")
			o.p("%sBuild%s(build func() []MenuEntry) {\n\tn.buildMenu(%s, mimi.%s, build)\n}\n",
				receiver, name, target, a.raw.names[p.Name])
		}
	}

	for _, f := range features {
		command := a.r.Command(f.command)
		if command == nil {
			fail("no %s in the registry", f.command)
		}
		if !a.here(command.Params[0], k) {
			continue
		}
		for _, m := range methodPattern.FindAllStringSubmatch(f.code, -1) {
			claim(m[1], f.command)
		}
		o.p("%s", strings.ReplaceAll(f.code, "$T", "*"+t))
	}
	return names
}

func (a *api) writeLayout(o *writer, names map[string]string) {
	info := a.r.Struct("MimiLayoutInfo")
	counts := map[string]bool{}
	shared := map[string]int{}
	for _, m := range info.Members {
		counts[m.Counted()] = true
	}
	for _, m := range info.Members {
		if !counts[m.Name] {
			shared[m.Attrs["mask"]]++
		}
	}
	for _, m := range info.Members {
		mask := m.Attrs["mask"]
		if mask == "" || counts[m.Name] {
			continue
		}
		name := exported(m.Name)
		for _, n := range []string{name, "Set" + name} {
			if other := names[n]; other != "" {
				fail("NodeBase.%s is both %s and MimiLayoutInfo.%s", n, other, m.Name)
			}
			names[n] = "MimiLayoutInfo." + m.Name
		}
		t, set, read, write := "", "", "", ""
		switch m.Type {
		case "MimiLength":
			t, set, read, write = "Length", "Lengther", "lengthFrom(i.%s)", "value.Length().c()"
		case "MimiEdges":
			t, set, read, write = "Edges", "Edger", "edgesFrom(i.%s)", "value.Edges().c()"
		case "MimiGridPlacement":
			t, set = "GridPlacement", "GridPlacement"
			read, write = "gridPlacementFrom(i.%s)", "value.c()"
		case "MimiBool32":
			t, set, read, write = "bool", "bool", "i.%s.Bool()", "mimi.FromBool(value)"
		case "float":
			t, set, read, write = "float64", "float64", "float64(i.%s)", "float32(value)"
		case "MimiTrack":
			doc := a.docs(m.Comment)
			o.doc("", strings.TrimSpace(name+": its tracks, of a grid. "+doc))
			o.p("func (n *NodeBase) %s() []Track { return n.gridTracks(mimi.%s) }\n", name, a.raw.names[mask])
			o.p("// Set%s sets [NodeBase.%s].", name, name)
			o.p("func (n *NodeBase) Set%s(tracks ...Tracker) {", name)
			o.p("\tvar c mimi.Arena\n\tdefer c.Free()")
			o.p("\tn.setLayout(mimi.LayoutInfo{Mask: mimi.%s, %s: uint32(len(tracks)), %s: tracksC(&c, tracks)})\n}\n",
				a.raw.names[mask], exported(m.Counted()), name)
			continue
		default:
			t = a.publicType(m.Type)
			if t == "" {
				fail("MimiLayoutInfo.%s: no Go type for %s", m.Name, m.Type)
			}
			set, read, write = t, t+"(i.%s)", "mimi."+a.raw.names[m.Type]+"(value)"
		}
		doc := a.docs(m.Comment)
		if doc == "" {
			doc = "its layout's " + strings.ToLower(strings.ReplaceAll(upperSnake(m.Name), "_", " ")) + "."
		}
		o.doc("", name+": "+doc)
		o.p("func (n *NodeBase) %s() %s {\n\ti := n.layout()\n\treturn %s\n}\n", name, t, fmt.Sprintf(read, name))
		o.p("// Set%s sets [NodeBase.%s].", name, name)
		o.p("func (n *NodeBase) Set%s(value %s) {", name, set)
		if shared[mask] > 1 {
			// Its bit applies others too: as they are.
			o.p("\ti := n.layout()\n\ti.Mask = mimi.%s\n\ti.%s = %s\n\tn.setLayout(i)\n}\n", a.raw.names[mask], name, write)
		} else {
			o.p("\tn.setLayout(mimi.LayoutInfo{Mask: mimi.%s, %s: %s})\n}\n", a.raw.names[mask], name, write)
		}
	}
}

// writeLayoutStruct writes Layout: the layout's members in one struct, whose
// zero fields are left as they are.
func (a *api) writeLayoutStruct(o *writer) {
	info := a.r.Struct("MimiLayoutInfo")
	counts := map[string]bool{}
	bits := map[string][]registry.Variable{}
	for _, m := range info.Members {
		counts[m.Counted()] = true
	}
	var members []registry.Variable
	for _, m := range info.Members {
		if mask := m.Attrs["mask"]; mask != "" && !counts[m.Name] {
			members = append(members, m)
			bits[mask] = append(bits[mask], m)
		}
	}
	o.p("// Layout is several of a node's layout's fields, to set at once by")
	o.p("// [NodeBase.SetLayout]. One left zero stays as it is: to set a field back to")
	o.p("// zero, use its own setter.")
	o.p("type Layout struct {")
	var body strings.Builder
	for _, m := range members {
		name := exported(m.Name)
		t, given, value := "", "l."+name+" != 0", "l."+name
		switch m.Type {
		case "MimiLength":
			t, given, value = "Lengther", "l."+name+" != nil", "l."+name+".Length().c()"
		case "MimiEdges":
			t, given, value = "Edger", "l."+name+" != nil", "l."+name+".Edges().c()"
		case "MimiTrack":
			t, given, value = "[]Tracker", "l."+name+" != nil", "tracksC(&c, l."+name+")"
		case "MimiGridPlacement":
			t, given, value = "GridPlacement", "l."+name+" != (GridPlacement{})", "l."+name+".c()"
		case "MimiBool32":
			t, given, value = "bool", "l."+name, "mimi.True"
		case "float":
			t, value = "float64", "float32(l."+name+")"
		default:
			t = a.publicType(m.Type)
			value = "mimi." + a.raw.names[m.Type] + "(l." + name + ")"
		}
		o.p("\t%s %s", name, t)
		fmt.Fprintf(&body, "\tif %s {\n\t\tinfo.Mask |= mimi.%s\n\t\tinfo.%s = %s\n", given, a.raw.names[m.Attrs["mask"]], name, value)
		if m.Type == "MimiTrack" {
			fmt.Fprintf(&body, "\t\tinfo.%s = uint32(len(l.%s))\n", exported(m.Counted()), name)
		}
		body.WriteString("\t}\n")
	}
	o.p("}\n")
	o.p("// SetLayout sets the layout's fields that aren't zero.")
	o.p("func (n *NodeBase) SetLayout(l Layout) {")
	o.p("\tvar c mimi.Arena\n\tdefer c.Free()\n\tvar info mimi.LayoutInfo")
	for _, shared := range bits {
		if len(shared) < 2 {
			continue
		}
		o.p("\t// Fields that share a bit are set together: those not given, as they are.")
		o.p("\tnow := n.layout()")
		break
	}
	for _, m := range members {
		if shared := bits[m.Attrs["mask"]]; len(shared) > 1 {
			o.p("\tinfo.%s = now.%s", exported(m.Name), exported(m.Name))
		}
	}
	o.p("%s\tif info.Mask != 0 {\n\t\tn.setLayout(info)\n\t}\n}\n", body.String())
}
