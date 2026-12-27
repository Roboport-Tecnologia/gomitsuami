// Command docfmt formats the code in the documentation: Go and shell blocks in
// Markdown, and Go blocks in doc comments, which gofmt leaves as they are.
//
//	docfmt [-check] -go <formatter> -sh <formatter> [files]
//
// A formatter is a command that reads code and writes it formatted. Without files, it's
// those Git knows, and new ones it doesn't ignore. A Go block in Markdown must parse,
// and a whole program (one that starts with its package) must build too, as a reader
// may copy it. In a doc comment, a block that isn't Go is left alone.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	check := flag.Bool("check", false, "fail if a block isn't formatted, and write nothing")
	goFormatter := flag.String("go", "gofmt", "the command that formats Go")
	shFormatter := flag.String("sh", "", "the command that formats shell; none leaves it alone")
	flag.Parse()
	files := flag.Args()
	if len(files) == 0 {
		out, err := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "*.md", "*.go").Output()
		if err != nil {
			fmt.Fprintln(os.Stderr, "docfmt: git ls-files:", err)
			os.Exit(1)
		}
		files = strings.Fields(string(out))
	}
	d := docs{format: map[string]formatter{"go": command(*goFormatter)}}
	if *shFormatter != "" {
		d.format["sh"] = command(*shFormatter)
	}
	failed := false
	for _, file := range files {
		if err := d.file(file, *check); err != nil {
			fmt.Fprintln(os.Stderr, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

// formatter gives code formatted.
type formatter func(code string) (string, error)

func command(line string) formatter {
	args := strings.Fields(line)
	return func(code string) (string, error) {
		var out, why bytes.Buffer
		c := exec.Command(args[0], args[1:]...)
		c.Stdin, c.Stdout, c.Stderr = strings.NewReader(code), &out, &why
		if err := c.Run(); err != nil {
			return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(why.String()))
		}
		return out.String(), nil
	}
}

type docs struct{ format map[string]formatter }

func (d docs) file(name string, check bool) error {
	old, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil // Deleted, and Git not told yet.
	}
	if err != nil {
		return err
	}
	var text string
	if filepath.Ext(name) == ".md" {
		text, err = d.markdown(name, string(old))
	} else {
		text, err = d.comments(name, string(old))
	}
	if err != nil || text == string(old) {
		return err
	}
	if check {
		return fmt.Errorf("%s: its code blocks aren't formatted (run scripts/lint.sh -fix)", name)
	}
	fmt.Println(name)
	return os.WriteFile(name, []byte(text), 0o644)
}

var fence = regexp.MustCompile("^( *)```(\\w*)\\s*$")

// markdown is a Markdown file with its blocks formatted.
func (d docs) markdown(name, text string) (string, error) {
	var out strings.Builder
	var problems []error
	lines := strings.SplitAfter(text, "\n")
	for i := 0; i < len(lines); i++ {
		out.WriteString(lines[i])
		open := fence.FindStringSubmatch(strings.TrimRight(lines[i], "\n"))
		if open == nil {
			continue
		}
		indent, language := open[1], open[2]
		start := i + 1
		var code strings.Builder
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "```"; i++ {
			code.WriteString(strings.TrimPrefix(lines[i], indent))
		}
		if i == len(lines) {
			return "", fmt.Errorf("%s:%d: the block doesn't end", name, start)
		}
		formatted := code.String()
		if format := d.format[language]; format != nil {
			got, err := format(formatted)
			if err == nil && language == "go" && strings.HasPrefix(got, "package ") {
				err = build(got)
			}
			if err != nil {
				problems = append(problems, fmt.Errorf("%s:%d: the %s block: %w", name, start, language, err))
			} else {
				formatted = got
			}
		}
		for line := range strings.Lines(formatted) {
			if line != "\n" {
				out.WriteString(indent)
			}
			out.WriteString(line)
		}
		out.WriteString(lines[i])
	}
	return out.String(), errors.Join(problems...)
}

// build builds a whole program, as if it were in a folder of this module.
func build(program string) error {
	folder, err := os.MkdirTemp("", "docfmt")
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	written := filepath.Join(folder, "main.go")
	imagined, err := filepath.Abs("internal/docfmt/program/main.go")
	if err != nil {
		return err
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {imagined: written}})
	if err != nil {
		return err
	}
	list := filepath.Join(folder, "overlay.json")
	if err := errors.Join(os.WriteFile(written, []byte(program), 0o600), os.WriteFile(list, overlay, 0o600)); err != nil {
		return err
	}
	if out, err := exec.Command("go", "build", "-o", os.DevNull, "-overlay", list, "./internal/docfmt/program").CombinedOutput(); err != nil {
		return fmt.Errorf("it doesn't build: %w: %s", err, out)
	}
	return nil
}

// comments is a Go file with the blocks in its doc comments formatted.
func (d docs) comments(name, text string) (string, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, name, text, parser.ParseComments)
	if err != nil {
		return "", err
	}
	if ast.IsGenerated(file) {
		return text, nil
	}
	lines := strings.SplitAfter(text, "\n")
	out := make([]string, len(lines))
	copy(out, lines)
	for _, group := range file.Comments {
		if isC(file, group) || !strings.HasPrefix(group.List[0].Text, "//") {
			continue
		}
		first, last := files.Position(group.Pos()).Line-1, files.Position(group.End()).Line-1
		for i := first; i <= last; i++ {
			indent, _, isCode := strings.Cut(lines[i], "//\t")
			if !isCode || strings.TrimSpace(indent) != "" {
				continue
			}
			// It goes on over blank lines, to the last that's code.
			end := i
			for j := i; j <= last; j++ {
				rest := strings.TrimSpace(strings.TrimPrefix(lines[j], indent))
				if strings.HasPrefix(lines[j], indent+"//\t") {
					end = j
				} else if rest != "//" {
					break
				}
			}
			var code strings.Builder
			for _, line := range lines[i : end+1] {
				line = strings.TrimPrefix(line, indent+"//")
				code.WriteString(strings.TrimPrefix(line, "\t"))
			}
			if isGo(code.String()) {
				formatted, err := d.format["go"](code.String())
				if err != nil {
					return "", fmt.Errorf("%s:%d: the block: %w", name, i+1, err)
				}
				var block strings.Builder
				for line := range strings.Lines(formatted) {
					block.WriteString(indent + "//")
					if line != "\n" {
						block.WriteString("\t")
					}
					block.WriteString(line)
				}
				out[i] = block.String()
				clear(out[i+1 : end+1])
			}
			i = end
		}
	}
	return strings.Join(out, ""), nil
}

// isC says whether a comment is the C before import "C".
func isC(file *ast.File, group *ast.CommentGroup) bool {
	for _, d := range file.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT && g.Doc == group {
			return true
		}
	}
	return false
}

// isGo says whether text is declarations or statements in Go.
func isGo(text string) bool {
	for _, program := range []string{text, "package p\n" + text, "package p\nfunc _() {\n" + text + "\n}"} {
		if _, err := parser.ParseFile(token.NewFileSet(), "", program, parser.SkipObjectResolution); err == nil {
			return true
		}
	}
	return false
}
