// Command mitsuami-gen writes the raw layer of an extension of mitsuami's C API that
// package mimi doesn't have, one that isn't libmitsuami's, for the app that uses it.
//
//	mitsuami-gen [-package name] [-check] <fragment.xml> <folder>
//
// The fragment is the extension's part of mitsuami's registry, which its author gives
// with it. The folder gets one Go file, of the package it's named as: the extension's
// types, functions and callbacks, as package mimi has libmitsuami's own. Building it
// needs a C compiler, as mitsuami does, and none of the extension's headers.
//
// Run it by hand or with go generate, and commit what it writes. -check fails if
// that's stale. It must be of the version of this module that the app uses: run it
// from the app's module.
//
// The app's own type for the extension's control goes on top of it, by what package
// mitsuami opens: Adopt, Check, NodeBase.OnEvent, OnEvent, Ask and Guard. This module's
// internal/meter is a small one, whole.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Roboport-Tecnologia/gomitsuami/internal/generator"
)

func main() {
	pkg := flag.String("package", "", "the package's name (default: the folder's)")
	check := flag.Bool("check", false, "fail if the file is stale, and write nothing")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: mitsuami-gen [-package name] [-check] <fragment.xml> <folder>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 2 {
		flag.Usage()
		os.Exit(2)
	}
	file, err := generator.Extension(flag.Arg(0), flag.Arg(1), *pkg, *check, "mitsuami-gen without -check")
	if err != nil {
		fmt.Fprintln(os.Stderr, "mitsuami-gen:", err)
		os.Exit(1)
	}
	if !*check {
		fmt.Println(file)
	}
}
