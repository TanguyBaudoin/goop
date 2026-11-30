// Package winres builds the Windows version resource that goop.exe
// carries, as a COFF object file the Go linker merges at build time.
//
// A Go binary has no version resource unless one is handed to the
// linker, so until this existed `goop.exe` reported nothing at all:
//
//	ProductName      (vide)
//	FileVersion      (vide)
//	ProductVersion   (vide)
//
// Three things want it. Windows' own file properties dialog, which is
// where anyone looks first to find out what a stray executable is. An
// AppLocker or WDAC publisher rule, which can name a product rather
// than a hash that changes every release. And SignPath Foundation,
// whose free code-signing programme requires "artifact metadata
// (product name and version) enforced" before it will sign anything.
//
// Written here rather than taken from a dependency. The format is small
// and fully specified, the project has only two dependencies and both
// are golang.org/x, and a build-time code generator for a tool whose
// point is verifiable provenance is exactly the thing not to outsource.
// Correctness is not argued from the spec either: the test builds a real
// binary and has Windows read the resource back, which is the only
// reader whose opinion counts.
package winres

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Info is what the version resource reports.
//
// An empty field is omitted rather than written blank: the properties
// dialog shows an empty row for a present-but-empty string, which reads
// as a defect rather than as "not stated".
type Info struct {
	// FileVersion and ProductVersion are the display strings, so they
	// keep any pre-release suffix ("0.12.0-dev"). The numeric
	// FIXEDFILEINFO fields are derived from them.
	FileVersion    string
	ProductVersion string

	ProductName      string
	FileDescription  string
	CompanyName      string
	LegalCopyright   string
	InternalName     string
	OriginalFilename string
}

const (
	// langUSEnglish and charsetUnicode are the pair every
	// Windows-targeted resource uses: 0x0409 US English, 0x04B0 (1200)
	// Unicode. The StringFileInfo block is keyed by their concatenation.
	langUSEnglish   = 0x0409
	charsetUnicode  = 0x04B0
	stringTableName = "040904B0"
)

// VersionInfoObject returns a COFF object file -- a .syso -- carrying
// info as the executable's VS_VERSIONINFO resource.
func VersionInfoObject(info Info) ([]byte, error) {
	if info.FileVersion == "" {
		return nil, fmt.Errorf("a version resource needs a FileVersion")
	}
	blob, err := versionBlob(info)
	if err != nil {
		return nil, err
	}
	return coffObject(blob)
}

// versionBlob builds the VS_VERSIONINFO tree.
func versionBlob(info Info) ([]byte, error) {
	product := info.ProductVersion
	if product == "" {
		product = info.FileVersion
	}

	var strs []*node
	add := func(key, value string) {
		if value != "" {
			strs = append(strs, textNode(key, value))
		}
	}
	// Written in the order the Windows SDK documents them, which is also
	// the order the properties dialog lists them in.
	add("CompanyName", info.CompanyName)
	add("FileDescription", info.FileDescription)
	add("FileVersion", info.FileVersion)
	add("InternalName", info.InternalName)
	add("LegalCopyright", info.LegalCopyright)
	add("OriginalFilename", info.OriginalFilename)
	add("ProductName", info.ProductName)
	add("ProductVersion", product)
	if len(strs) == 0 {
		return nil, fmt.Errorf("a version resource with no strings would report nothing")
	}

	root := binNode("VS_VERSION_INFO",
		fixedFileInfo(numericVersion(info.FileVersion), numericVersion(product)),
		textNode("StringFileInfo", "", textNode(stringTableName, "", strs...)),
		// The Translation entry is what tells a reader which
		// StringFileInfo block to look in. Without it the strings are
		// present and unreachable.
		textNode("VarFileInfo", "",
			binNode("Translation", le16(langUSEnglish, charsetUnicode))),
	)
	return root.bytes(), nil
}

// fixedFileInfo is the 52-byte VS_FIXEDFILEINFO at the root of the
// resource: the machine-readable half, which is what a publisher rule
// and an installer compare against rather than the display strings.
func fixedFileInfo(file, product [4]uint16) []byte {
	b := new(bytes.Buffer)
	w := func(v uint32) { binary.Write(b, binary.LittleEndian, v) }
	w(0xFEEF04BD)                            // dwSignature
	w(0x00010000)                            // dwStrucVersion: 1.0
	w(uint32(file[0])<<16 | uint32(file[1])) // dwFileVersionMS
	w(uint32(file[2])<<16 | uint32(file[3])) // dwFileVersionLS
	w(uint32(product[0])<<16 | uint32(product[1]))
	w(uint32(product[2])<<16 | uint32(product[3]))
	w(0x0000003F) // dwFileFlagsMask: VS_FFI_FILEFLAGSMASK
	w(0)          // dwFileFlags: not a debug/prerelease/patched build
	w(0x00000004) // dwFileOS: VOS__WINDOWS32
	w(0x00000001) // dwFileType: VFT_APP
	w(0)          // dwFileSubtype: none for an application
	w(0)          // dwFileDateMS
	w(0)          // dwFileDateLS
	return b.Bytes()
}

// numericVersion turns a display version into the four 16-bit fields
// FILEVERSION needs.
//
// A pre-release suffix is dropped for these, because they are numbers
// and "0.12.0-dev" has no numeric form -- the suffix survives in the
// FileVersion string, where a reader can see it. Missing components are
// zero, so "0.11" is 0.11.0.0, and anything that is not a number is
// zero rather than an error: a build must not fail because someone
// stamped a version this function did not anticipate.
func numericVersion(s string) [4]uint16 {
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	var out [4]uint16
	// Split fully, then take the first four. SplitN with a limit of 4
	// would leave the remainder glued to the fourth component -- "1.2.3.4.5"
	// came out as 1.2.3.0, because "4.5" is not a number and fell to zero.
	for i, part := range strings.Split(s, ".") {
		if i >= 4 {
			break
		}
		if n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 16); err == nil {
			out[i] = uint16(n)
		}
	}
	return out
}

// node is one VS_VERSIONINFO structure: a header, a key, an optional
// value, and children. They all share this shape, which is the only
// reason the format is manageable by hand.
type node struct {
	key      string
	text     bool // wType: 1 for a string value, 0 for binary
	value    []byte
	valueLen int // wValueLength: bytes for binary, WCHARs incl. NUL for text
	children []*node
}

func textNode(key, value string, children ...*node) *node {
	n := &node{key: key, text: true, children: children}
	if value != "" {
		units := utf16.Encode([]rune(value))
		n.value = utf16z(value)
		// WCHARs including the terminator, not bytes and not runes --
		// a character outside the BMP is two units, and counting runes
		// would under-report it.
		n.valueLen = len(units) + 1
	}
	return n
}

func binNode(key string, value []byte, children ...*node) *node {
	return &node{key: key, value: value, valueLen: len(value), children: children}
}

// bytes encodes the node and its children.
//
// Every member is 4-byte aligned, so padding goes after the key and
// before each child. The returned length is what wLength reports, with
// no trailing padding: a reader rounds up to reach the next sibling,
// and including the padding here would make a parent's length disagree
// with the sum of its children's.
func (n *node) bytes() []byte {
	b := new(bytes.Buffer)
	b.Write([]byte{0, 0}) // wLength, back-filled once the length is known
	binary.Write(b, binary.LittleEndian, uint16(n.valueLen))
	var kind uint16
	if n.text {
		kind = 1
	}
	binary.Write(b, binary.LittleEndian, kind)
	b.Write(utf16z(n.key))
	pad4(b)
	b.Write(n.value)
	for _, c := range n.children {
		pad4(b)
		b.Write(c.bytes())
	}
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out[0:2], uint16(len(out)))
	return out
}

func utf16z(s string) []byte {
	buf := make([]byte, 0, (len(s)+1)*2)
	for _, u := range utf16.Encode([]rune(s)) {
		buf = binary.LittleEndian.AppendUint16(buf, u)
	}
	return binary.LittleEndian.AppendUint16(buf, 0)
}

func le16(low, high uint16) []byte {
	b := binary.LittleEndian.AppendUint16(nil, low)
	return binary.LittleEndian.AppendUint16(b, high)
}

func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}
