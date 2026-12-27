package registry

import (
	"fmt"
	"regexp"
)

var (
	namePattern      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	lengthPattern    = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*|[0-9]+)$`)
	valuePattern     = regexp.MustCompile(`^(-?(0x[0-9A-Fa-f]+|[0-9]+)|"[A-Za-z0-9_.-]*")$`)
	extensionPattern = regexp.MustCompile(`^MIMI_[A-Z0-9]+_[A-Za-z0-9_]+$`)
)

// validate refuses what isn't a name, a number or a plain string where one goes. A
// fragment is another author's, and what's generated from it is an app's code: its
// text may not be more of that than it says, nor say where the file goes. Comments may
// say anything: they're written word by word.
func (r *Registry) validate() error {
	var err error
	check := func(pattern *regexp.Regexp, what, text string) {
		if err == nil && !pattern.MatchString(text) {
			err = fmt.Errorf("%q isn't %s", text, what)
		}
	}
	name := func(text string) { check(namePattern, "a name", text) }
	variables := func(list []Variable) {
		for _, v := range list {
			name(v.Name)
			name(v.Type)
			if v.Array != "" {
				check(lengthPattern, "an array's length", v.Array)
			}
		}
	}
	values := func(list []Value) {
		for _, v := range list {
			name(v.Name)
			check(valuePattern, "a value", v.Value)
		}
	}
	for _, t := range r.BaseTypes {
		name(t.Name)
		name(t.C)
	}
	for _, h := range r.Handles {
		name(h.Name)
	}
	for _, f := range r.FuncPointers {
		name(f.Name)
		name(f.Returns.Type)
		variables(f.Params)
	}
	for _, s := range r.Structs {
		name(s.Name)
		variables(s.Members)
	}
	for _, e := range r.Enums {
		name(e.Name)
		values(e.Values)
	}
	values(r.Constants)
	for _, c := range r.Commands {
		name(c.Name)
		name(c.Returns)
		variables(c.Params)
	}
	for _, e := range r.Extensions {
		check(extensionPattern, "an extension's name", e.Name)
		for _, c := range e.Commands {
			name(c)
		}
	}
	return err
}
