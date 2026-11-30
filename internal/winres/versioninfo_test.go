package winres

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestVersionResource_WindowsReadsItBack is the test that matters.
//
// Every other test here checks bytes against the specification, which
// proves only that the writer agrees with my reading of it. This one
// links a real executable with the generated .syso and asks Windows
// itself what the resource says, through the same API the properties
// dialog and an AppLocker publisher rule use. A resource that this
// accepts is correct by the only definition that counts; one that it
// reads as empty is broken however well it matches the documentation.
func TestVersionResource_WindowsReadsItBack(t *testing.T) {
	info := Info{
		FileVersion:      "1.2.3-rc4",
		ProductVersion:   "1.2.3-rc4",
		ProductName:      "goop",
		FileDescription:  "goop package manager",
		CompanyName:      "Tanguy Baudoin",
		LegalCopyright:   "Copyright (c) 2026 Tanguy Baudoin. MIT License.",
		InternalName:     "goop",
		OriginalFilename: "goop.exe",
	}
	exe := buildWithResource(t, info)

	for _, c := range []struct{ field, want string }{
		{"ProductName", info.ProductName},
		{"FileDescription", info.FileDescription},
		{"FileVersion", info.FileVersion},
		{"ProductVersion", info.ProductVersion},
		{"CompanyName", info.CompanyName},
		{"LegalCopyright", info.LegalCopyright},
		{"InternalName", info.InternalName},
		{"OriginalFilename", info.OriginalFilename},
	} {
		got, err := queryString(exe, c.field)
		if err != nil {
			t.Errorf("%s: %v", c.field, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.field, got, c.want)
		}
	}

	// The machine-readable half, which is what a publisher rule
	// compares and what a display string cannot substitute for. The
	// pre-release suffix has no numeric form and must not appear here.
	// The table the Translation entry names has to be the one the
	// strings were written under, or a reader following it finds
	// nothing.
	if block, err := versionBlock(exe); err != nil {
		t.Errorf("version block: %v", err)
	} else if got, err := translation(block); err != nil {
		t.Errorf("Translation: %v", err)
		// Case-insensitively: the sub-block path is hex, Windows accepts
		// either spelling, and %04x prints lower case.
	} else if !strings.EqualFold(got, stringTableName) {
		t.Errorf("Translation points at table %q, but the strings are under %q", got, stringTableName)
	}

	fixed, err := queryFixed(exe)
	if err != nil {
		t.Fatalf("VS_FIXEDFILEINFO: %v", err)
	}
	if got := [4]uint16{
		uint16(fixed.FileVersionMS >> 16), uint16(fixed.FileVersionMS & 0xFFFF),
		uint16(fixed.FileVersionLS >> 16), uint16(fixed.FileVersionLS & 0xFFFF),
	}; got != [4]uint16{1, 2, 3, 0} {
		t.Errorf("numeric file version = %v, want [1 2 3 0]", got)
	}
}

// A field left empty must be absent, not present and blank: the
// properties dialog shows a blank row for the latter, which reads as a
// defect rather than as "not stated".
func TestVersionResource_EmptyFieldsAreOmitted(t *testing.T) {
	exe := buildWithResource(t, Info{
		FileVersion: "0.1.0",
		ProductName: "goop",
	})

	if got, err := queryString(exe, "ProductName"); err != nil || got != "goop" {
		t.Fatalf("ProductName = %q (err %v), want goop", got, err)
	}
	if got, err := queryString(exe, "CompanyName"); err == nil {
		t.Errorf("CompanyName is present as %q; an unset field should be absent", got)
	}
}

// ProductVersion defaults to FileVersion rather than to nothing: a
// resource reporting a file version and no product version is the shape
// SignPath's metadata requirement rejects.
func TestVersionResource_ProductVersionDefaultsToFileVersion(t *testing.T) {
	exe := buildWithResource(t, Info{FileVersion: "2.5.0", ProductName: "goop"})
	got, err := queryString(exe, "ProductVersion")
	if err != nil {
		t.Fatalf("ProductVersion: %v", err)
	}
	if got != "2.5.0" {
		t.Errorf("ProductVersion = %q, want 2.5.0", got)
	}
}

func TestVersionInfoObject_RefusesNothingToSay(t *testing.T) {
	if _, err := VersionInfoObject(Info{}); err == nil {
		t.Error("a resource with no version was accepted")
	}
	if _, err := VersionInfoObject(Info{FileVersion: "1.0.0"}); err != nil {
		t.Errorf("a version alone should be enough: %v", err)
	}
}

func TestNumericVersion(t *testing.T) {
	cases := []struct {
		in   string
		want [4]uint16
	}{
		{"0.11.0", [4]uint16{0, 11, 0, 0}},
		{"1.2.3.4", [4]uint16{1, 2, 3, 4}},
		{"0.11", [4]uint16{0, 11, 0, 0}},
		{"0.12.0-dev", [4]uint16{0, 12, 0, 0}}, // suffix dropped for the numbers
		{"1.0.0-rc1+build7", [4]uint16{1, 0, 0, 0}},
		{"1.2.3.4.5", [4]uint16{1, 2, 3, 4}}, // a fifth component has nowhere to go
		{"65535.65535", [4]uint16{65535, 65535, 0, 0}},
		{"65536.0", [4]uint16{0, 0, 0, 0}}, // out of range, not truncated to 0 by wrapping
		{"", [4]uint16{0, 0, 0, 0}},
		{"nonsense", [4]uint16{0, 0, 0, 0}}, // a build must not fail over this
	}
	for _, c := range cases {
		if got := numericVersion(c.in); got != c.want {
			t.Errorf("numericVersion(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// The header fields every node shares, checked on the root because
// getting wValueLength's unit wrong is the classic way to produce a
// resource that reads as empty: bytes for a binary value, WCHARs
// including the terminator for a string.
func TestNodeHeader(t *testing.T) {
	n := textNode("FileVersion", "1.0")
	b := n.bytes()

	if got := binary.LittleEndian.Uint16(b[0:2]); int(got) != len(b) {
		t.Errorf("wLength = %d, want %d (the node's own length)", got, len(b))
	}
	if got := binary.LittleEndian.Uint16(b[2:4]); got != 4 {
		t.Errorf("wValueLength = %d, want 4 WCHARs for \"1.0\" plus its NUL", got)
	}
	if got := binary.LittleEndian.Uint16(b[4:6]); got != 1 {
		t.Errorf("wType = %d, want 1 for a string value", got)
	}

	bin := binNode("Translation", []byte{1, 2, 3, 4})
	bb := bin.bytes()
	if got := binary.LittleEndian.Uint16(bb[2:4]); got != 4 {
		t.Errorf("wValueLength = %d, want 4 bytes for a binary value", got)
	}
	if got := binary.LittleEndian.Uint16(bb[4:6]); got != 0 {
		t.Errorf("wType = %d, want 0 for a binary value", got)
	}
}

// A character outside the BMP is two UTF-16 units. Counting runes would
// under-report wValueLength and truncate the string Windows reads.
func TestNodeHeader_SurrogatePairCountsAsTwo(t *testing.T) {
	n := textNode("k", "a\U0001F600") // one letter, one emoji
	if got := binary.LittleEndian.Uint16(n.bytes()[2:4]); got != 4 {
		t.Errorf("wValueLength = %d, want 4: one BMP unit, two surrogate units, one NUL", got)
	}
}

// Every member is 4-byte aligned. A child starting on an odd boundary
// is where a reader loses the tree.
func TestNodeChildrenAre4ByteAligned(t *testing.T) {
	// "k" is one character, so the key is 4 bytes and the header 6:
	// without padding the child would start at 10.
	n := textNode("k", "", textNode("child", "v"))
	b := n.bytes()
	child := strings.Index(string(b), "c\x00h\x00i\x00l\x00d\x00")
	if child < 0 {
		t.Fatal("the child's key is not in the encoded node at all")
	}
	// The child's key sits 6 bytes into the child node, after its own
	// header, so the node itself starts there.
	if start := child - 6; start%4 != 0 {
		t.Errorf("the child node starts at %d, which is not 4-byte aligned", start)
	}
}

func TestCoffObject_RefusesAnEmptyResource(t *testing.T) {
	if _, err := coffObject(nil); err == nil {
		t.Error("coffObject accepted an empty resource")
	}
}

// buildWithResource links a throwaway executable with info's resource
// and returns its path.
//
// A real `go build`, not a hand-assembled PE: the question is whether
// the Go linker accepts this object and places the section where the
// relocation says, and only the linker can answer it.
func buildWithResource(t *testing.T, info Info) string {
	t.Helper()
	obj, err := VersionInfoObject(info)
	if err != nil {
		t.Fatalf("VersionInfoObject: %v", err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module probe\n\ngo 1.25.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "versioninfo_windows_amd64.syso"), obj, 0o644); err != nil {
		t.Fatal(err)
	}

	exe := filepath.Join(dir, "probe.exe")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("linking an executable with the generated .syso failed: %v\n%s", err, out)
	}
	return exe
}

// queryString asks Windows for one StringFileInfo field, reaching it
// the way a real reader does.
//
// The table name is read from the resource's own Translation entry
// rather than hardcoded. That entry is what the properties dialog uses
// to find the string block, and hardcoding the path here bypassed it
// entirely: a mutation that swapped the language and charset words --
// leaving every string present and unreachable in the UI -- did not
// fail a single test.
func queryString(exe, field string) (string, error) {
	block, err := versionBlock(exe)
	if err != nil {
		return "", err
	}
	table, err := translation(block)
	if err != nil {
		return "", err
	}
	var ptr unsafe.Pointer
	var size uint32
	sub := `\StringFileInfo\` + table + `\` + field
	if err := windows.VerQueryValue(unsafe.Pointer(&block[0]), sub, unsafe.Pointer(&ptr), &size); err != nil {
		return "", err
	}
	if size == 0 {
		return "", windows.ERROR_RESOURCE_TYPE_NOT_FOUND
	}
	// size is in WCHARs and includes the terminator.
	units := unsafe.Slice((*uint16)(ptr), size)
	return string(utf16.Decode(units[:size-1])), nil
}

// translation returns the StringFileInfo table name the resource's own
// VarFileInfo\Translation entry points at, as "<lang><charset>" in the
// hex spelling Windows expects in a sub-block path.
func translation(block []byte) (string, error) {
	var ptr unsafe.Pointer
	var size uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&block[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&ptr), &size); err != nil {
		return "", err
	}
	if size < 4 {
		return "", fmt.Errorf("Translation is %d bytes, want at least 4 -- the strings are unreachable without it", size)
	}
	pair := unsafe.Slice((*uint16)(ptr), 2)
	return fmt.Sprintf("%04x%04x", pair[0], pair[1]), nil
}

func queryFixed(exe string) (*windows.VS_FIXEDFILEINFO, error) {
	block, err := versionBlock(exe)
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var size uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&block[0]), `\`, unsafe.Pointer(&ptr), &size); err != nil {
		return nil, err
	}
	// Copied out rather than returned as a pointer into block, which
	// stops being live the moment the caller drops it.
	fixed := *(*windows.VS_FIXEDFILEINFO)(ptr)
	return &fixed, nil
}

func versionBlock(exe string) ([]byte, error) {
	size, err := windows.GetFileVersionInfoSize(exe, nil)
	if err != nil {
		return nil, err
	}
	if size == 0 {
		return nil, windows.ERROR_RESOURCE_DATA_NOT_FOUND
	}
	block := make([]byte, size)
	if err := windows.GetFileVersionInfo(exe, 0, size, unsafe.Pointer(&block[0])); err != nil {
		return nil, err
	}
	return block, nil
}
