// Command mkversioninfo writes the .syso carrying goop's Windows
// version resource, for scripts/build.ps1 to run before `go build`.
//
// Generated at build time rather than committed, because the version it
// carries is the version being built. A committed .syso would be a
// second place a release number lives, and the one place nobody would
// think to look when it goes stale -- the properties dialog would then
// confidently report the previous release.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/TanguyBaudoin/goop/internal/winres"
)

func main() {
	version := flag.String("version", "", "the version to stamp, e.g. 0.11.0")
	out := flag.String("out", "", "the .syso file to write")
	flag.Parse()

	if *version == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: mkversioninfo -version <x.y.z> -out <file.syso>")
		os.Exit(2)
	}

	obj, err := winres.VersionInfoObject(winres.Info{
		FileVersion:     *version,
		ProductVersion:  *version,
		ProductName:     "goop",
		FileDescription: "goop package manager",
		// Taken from the LICENSE file rather than written here, so the
		// two cannot drift and this introduces nothing the repository
		// does not already state.
		CompanyName:      "Tanguy Baudoin",
		LegalCopyright:   "Copyright (c) 2026 Tanguy Baudoin. MIT License.",
		InternalName:     "goop",
		OriginalFilename: "goop.exe",
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "mkversioninfo: %v\n", err)
		os.Exit(1)
	}

	if dir := filepath.Dir(*out); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "mkversioninfo: %v\n", err)
			os.Exit(1)
		}
	}
	if err := os.WriteFile(*out, obj, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "mkversioninfo: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes, version %s)\n", *out, len(obj), *version)
}
