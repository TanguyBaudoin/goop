package pwsh

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// psPath quotes a Windows path for a double-quoted PowerShell string.
func psPath(p string) string {
	return `"` + strings.ReplaceAll(p, `\`, `\\`) + `"`
}

// writeZip builds a real zip whose entries are given as path -> content.
func writeZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// mergeFixture lays out the shape that broke a real install: a
// destination that already holds a directory, and an archive whose
// extract_dir contains a directory of the same name with different
// contents under it.
//
// The two have to end up merged. `Move-Item -Destination $dest -Force`
// does not do that -- it raises a non-terminating "Cannot create a file
// when that file already exists", leaves the subtree in the temporary
// directory, and the cleanup that follows deletes it. Only the files
// whose top-level name did not already exist survive, and the extractor
// still reports success.
//
// Measured against the real thing before this was written: python's
// manifest expands eight MSIs into one $dir, and Lib\idlelib,
// Lib\tkinter and Lib\turtledemo (tcltk.msi) arrive under a Lib that
// core.msi and lib.msi already created. The install lost IDLE, tkinter
// and the tcl/tk DLLs; `tcl\`, the one top-level name that was new,
// survived.
func mergeFixture(t *testing.T) (zipPath, dest string) {
	t.Helper()
	tmp := t.TempDir()
	dest = filepath.Join(tmp, "dest")

	// Already there, from an earlier extraction into the same dir.
	if err := os.MkdirAll(filepath.Join(dest, "Lib", "existing"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		filepath.Join(dest, "Lib", "os.py"),
		filepath.Join(dest, "Lib", "existing", "keep.txt"),
	} {
		if err := os.WriteFile(f, []byte("was-already-here"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	zipPath = filepath.Join(tmp, "payload.zip")
	writeZip(t, zipPath, map[string]string{
		"inner/Lib/idlelib/idle.bat":    "@echo idle",
		"inner/Lib/tkinter/__init__.py": "# tkinter",
		"inner/tcl/tk9.0/tk.tcl":        "# tk",
	})
	return zipPath, dest
}

// checkMerged asserts that nothing was lost in either direction.
func checkMerged(t *testing.T, dest string) {
	t.Helper()
	for _, rel := range []string{
		// Arrived under a directory that already existed. These are the
		// files Move-Item dropped.
		`Lib\idlelib\idle.bat`,
		`Lib\tkinter\__init__.py`,
		// Its top-level name was new, so even the broken version kept it.
		// Here to prove the test is not passing because the whole move
		// silently did nothing.
		`tcl\tk9.0\tk.tcl`,
		// Was already there and must not be clobbered by the merge.
		`Lib\os.py`,
		`Lib\existing\keep.txt`,
	} {
		if _, err := os.Stat(filepath.Join(dest, rel)); err != nil {
			t.Errorf("%s is missing after extraction: %v", rel, err)
		}
	}
	// The temporary directory the extractor flattens through must be gone,
	// so a leftover cannot be mistaken for the result.
	for _, leftover := range []string{"_goop_tmp", "SourceDir"} {
		if _, err := os.Stat(filepath.Join(dest, leftover)); err == nil {
			t.Errorf("%s survived the extraction", leftover)
		}
	}
}

func TestExpandZipArchive_ExtractDirMergesIntoWhatIsAlreadyThere(t *testing.T) {
	zipPath, dest := mergeFixture(t)
	out, err := Run(
		`Expand-ZipArchive -Path `+psPath(zipPath)+` -DestinationPath `+psPath(dest)+` -ExtractDir 'inner'`,
		testVars(t))
	if err != nil {
		t.Fatalf("Expand-ZipArchive failed: %v\n%s", err, out)
	}
	checkMerged(t, dest)
}

func TestExpand7zipArchive_ExtractDirMergesIntoWhatIsAlreadyThere(t *testing.T) {
	if _, err := exec.LookPath("7z.exe"); err != nil {
		t.Skip("7z.exe not on PATH")
	}
	zipPath, dest := mergeFixture(t)
	out, err := Run(
		`Expand-7zipArchive -Path `+psPath(zipPath)+` -DestinationPath `+psPath(dest)+` -ExtractDir 'inner'`,
		testVars(t))
	if err != nil {
		t.Fatalf("Expand-7zipArchive failed: %v\n%s", err, out)
	}
	checkMerged(t, dest)
}

// movedir is what makes the merge possible, and before this it was
// defined in the prelude and called from nowhere -- ported from Scoop for
// the manifests that call it directly, while goop's own extractors used
// Move-Item. This pins the behaviour the extractors depend on: merge
// directories, overwrite nothing that was not in the source, and take the
// source directory away.
func TestMovedir_MergesAndLeavesNoSource(t *testing.T) {
	tmp := t.TempDir()
	dest := filepath.Join(tmp, "dest")
	// The MSI case: the source sits *inside* the destination.
	src := filepath.Join(dest, "SourceDir")
	if err := os.MkdirAll(filepath.Join(dest, "Lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "Lib", "os.py"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "Lib", "idlelib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "Lib", "idlelib", "idle.bat"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := Run(`movedir `+psPath(src)+` `+psPath(dest)+` | Out-Null`, testVars(t))
	if err != nil {
		t.Fatalf("movedir failed: %v\n%s", err, out)
	}

	if _, err := os.Stat(filepath.Join(dest, "Lib", "idlelib", "idle.bat")); err != nil {
		t.Errorf("movedir did not merge into the existing Lib: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dest, "Lib", "os.py"))
	if err != nil {
		t.Errorf("movedir removed a file that was already there: %v", err)
	} else if string(body) != "old" {
		t.Errorf("movedir changed a file that was already there: %q", body)
	}
	if entries, err := os.ReadDir(src); err == nil && len(entries) > 0 {
		t.Errorf("movedir left %d entries behind in the source", len(entries))
	}
}
