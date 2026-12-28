package generator

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Roboport-Tecnologia/gomitsuami/internal/registry"
)

// Extensions that make controls: a package for each, with a type per call that
// makes one without a callback. What its nodes are (kind), which calls set them
// (made) and which property of a part a setter mirrors (mirrors) are the
// fragment's facts.
func writeExtensions(r *registry.Registry, files map[string]string) {
	a := &api{r: r, raw: newRaw(r), names: map[string]string{}}
	a.read()
	for _, e := range r.Extensions {
		var made []*registry.Command
		for _, name := range e.Commands {
			if c := r.Command(name); a.makesControl(c) {
				made = append(made, c)
			}
		}
		if len(made) == 0 {
			continue
		}
		parts := strings.SplitN(strings.TrimPrefix(e.Name, "MIMI_"), "_", 2)
		pkg := parts[1]
		if parts[0] != homeTag {
			pkg = strings.ToLower(parts[0]) + pkg
		}
		files[pkg+"/"+pkg+".gen.go"] = a.writeExtension(e, pkg, made)
	}
}

func createInfo(c *registry.Command) *registry.Variable {
	for i, p := range c.Params {
		if p.Name == "createInfo" {
			return &c.Params[i]
		}
	}
	return nil
}

func outputs(c *registry.Command) []registry.Variable {
	var out []registry.Variable
	for _, p := range c.Params {
		if p.Type == "MimiNode" && p.Pointers == 1 && !p.Const {
			out = append(out, p)
		}
	}
	return out
}

func (a *api) makesControl(c *registry.Command) bool {
	info := createInfo(c)
	if info == nil || len(outputs(c)) == 0 {
		return false
	}
	for _, m := range a.r.Struct(info.Type).Members {
		if a.r.FuncPointer(m.Type) != nil {
			return false // Made with a callback: by hand.
		}
	}
	return true
}

func (a *api) kindType(value string) string {
	for _, k := range a.kinds {
		if k.value == value {
			return k.goType
		}
	}
	fail("no type for %s", value)
	return ""
}

func (a *api) writeExtension(e registry.Extension, pkg string, made []*registry.Command) string {
	extensionName := ""
	for _, v := range a.r.Constants {
		if v.Extension == e.Name && strings.Contains(v.Value, `"`) {
			extensionName = a.raw.names[v.Name]
		}
	}
	var o writer
	o.p("%s// Package %s has the controls of mitsuami's extension %s. Enable it in", header, pkg, e.Name)
	o.p("// [mitsuami.App.Extensions], by [Name].\npackage %s\n", pkg)
	o.p("import (\n\t\"github.com/Roboport-Tecnologia/gomitsuami\"\n\t\"github.com/Roboport-Tecnologia/gomitsuami/internal/bridge\"\n\t\"github.com/Roboport-Tecnologia/gomitsuami/mimi\"\n)\n")
	o.p("// Name is the extension's.\nconst Name = mimi.%s\n", extensionName)

	for _, c := range made {
		t := strings.TrimSuffix(strings.TrimPrefix(c.Name, "mimiCreate"), homeTag)
		info := a.r.Struct(createInfo(c).Type)
		outs := outputs(c)
		self := outs[0]
		base := a.kindType(self.Attrs["kind"])

		var fields, params, sets []string
		keep := map[string]bool{} // The nodes its setters mirror.
		for _, name := range e.Commands {
			for _, p := range a.r.Command(name).Params {
				if part, ok := strings.CutPrefix(p.Attrs["mirrors"], "createInfo."); ok && a.setterOf(name, c, self) {
					keep[strings.Split(part, ".")[0]] = true
				}
			}
		}
		var docs []string
		for _, m := range info.Members[2:] {
			switch {
			case m.Attrs["values"] != "" || m.Name == "flags" || m.Name == "parent" || m.Type == "void":
				continue
			case m.IsString():
				params = append(params, m.Name+" string")
				sets = append(sets, fmt.Sprintf("%s: c.String(%s)", exported(m.Name), m.Name))
			case m.Type == "MimiNode" && m.Pointers == 0:
				params = append(params, m.Name+" mitsuami.Node")
				sets = append(sets, fmt.Sprintf("%s: %s.Base().Handle()", exported(m.Name), m.Name))
				if keep[m.Name] {
					fields = append(fields, m.Name+" mitsuami.Node")
				}
			default:
				fail("%s.%s: no Go type for it in a control's constructor", info.Name, m.Name)
			}
			if m.Comment != "" {
				docs = append(docs, m.Name+": "+a.extDocs(m.Comment))
			}
		}
		for _, p := range outs[1:] {
			fields = append(fields, fmt.Sprintf("%s *mitsuami.%s", p.Name, a.kindType(p.Attrs["kind"])))
		}

		o.doc("", t+": "+a.extDocs(info.Comment))
		o.p("type %s struct {\n\t*mitsuami.%s\n\t%s\n}\n", t, base, strings.Join(fields, "\n\t"))
		o.p("// New%s makes one, in no tree until it's put in one.", t)
		for _, d := range docs {
			o.p("//")
			o.doc("", d)
		}
		o.p("func New%s(%s) *%s {", t, strings.Join(params, ", "), t)
		o.p("\tinstance := mitsuami.Instance()\n\tvar c mimi.Arena\n\tdefer c.Free()")
		var vars, refs []string
		for _, p := range outs {
			vars = append(vars, p.Name)
			refs = append(refs, "&"+p.Name)
		}
		o.p("\tvar %s mimi.Node", strings.Join(vars, ", "))
		o.p("\tbridge.Check(mimi.%s(instance, &mimi.%s{\n\t\tType: mimi.%s,\n\t\t%s,\n\t}, %s), %q)",
			a.raw.names[c.Name], a.raw.names[info.Name], a.raw.names[info.StructureType()],
			strings.Join(sets, ",\n\t\t"), strings.Join(refs, ", "), c.Name)
		o.p("\treturn &%s{\n\t\t%s: mitsuami.Adopt(%s).(*mitsuami.%s),", t, base, self.Name, base)
		for _, m := range info.Members {
			if keep[m.Name] {
				o.p("\t\t%s: %s,", m.Name, m.Name)
			}
		}
		for _, p := range outs[1:] {
			o.p("\t\t%s: mitsuami.Adopt(%s).(*mitsuami.%s),", p.Name, p.Name, a.kindType(p.Attrs["kind"]))
		}
		o.p("\t}\n}\n")

		for _, p := range outs[1:] {
			o.p("// %s is its %s.", exported(p.Name), p.Name)
			o.p("func (n *%s) %s() *mitsuami.%s { return n.%s }\n", t, exported(p.Name), a.kindType(p.Attrs["kind"]), p.Name)
		}
		for _, name := range e.Commands {
			if a.setterOf(name, c, self) {
				a.writeSetter(&o, t, a.r.Command(name))
			}
		}
	}
	return o.String()
}

// setterOf says whether a command takes the node a call makes.
func (a *api) setterOf(name string, made *registry.Command, self registry.Variable) bool {
	c := a.r.Command(name)
	return len(c.Params) == 2 && c.Params[0].Attrs["made"] == made.Name+"."+self.Name
}

func (a *api) writeSetter(o *writer, t string, c *registry.Command) {
	value := c.Params[1]
	if !value.IsString() || value.Attrs["mirrors"] == "" {
		fail("%s: a setter this generator doesn't bind yet", c.Name)
	}
	at := strings.Split(strings.TrimPrefix(value.Attrs["mirrors"], "createInfo."), ".")
	name := exported(value.Name)
	o.p("// %s is its %s, as it is now.", name, value.Name)
	o.p("func (n *%s) %s() string {", t, name)
	o.p("\tnode := n.%s.Base().Handle()", at[0])
	o.p("\ttext, result := mimi.ReadString(func(capacity uint32, count *uint32, buffer *byte) mimi.Result {")
	o.p("\t\treturn mimi.GetTextProperty(node, mimi.%s, capacity, count, buffer)\n\t})", a.raw.names[at[1]])
	o.p("\tbridge.Check(result, \"mimiGetTextProperty\")\n\treturn text\n}\n")
	o.doc("", "Set"+name+": "+a.extDocs(c.Comment))
	o.p("func (n *%s) Set%s(value string) {\n\tvar c mimi.Arena\n\tdefer c.Free()", t, name)
	o.p("\tbridge.Check(mimi.%s(n.Handle(), c.String(value)), %q)\n}\n", a.raw.names[c.Name], c.Name)
}

// What a C comment says of its pointers, which Go's strings aren't.
var (
	orNull  = regexp.MustCompile(`; NULL: [^.;]*`)
	pointer = regexp.MustCompile("(?:^|\\n+)`\\w+` is (?:null (?:\\([^)]*\\) )?or )?a NUL-terminated string\\.")
)

// extDocs is docs from a package beside mitsuami.
func (a *api) extDocs(text string) string {
	text = pointer.ReplaceAllString(orNull.ReplaceAllString(text, ""), "")
	text = strings.ReplaceAll(text, "NULL or empty", "empty")
	return strings.ReplaceAll(strings.ReplaceAll(a.docs(text), "[", "[mitsuami."), "[mitsuami.mimi.", "[mimi.")
}
