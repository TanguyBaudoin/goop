package winres

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// The .syso the Go linker expects is an ordinary COFF object holding one
// .rsrc section. Inside that section is the resource directory tree,
// three levels deep by definition -- type, then name, then language --
// ending in a data entry that points at the bytes.
//
// The one part that cannot be written as a constant is that pointer. It
// has to be an RVA in the finished executable, and nothing here knows
// where the linker will place the section, so the field holds a
// section-relative offset and carries a relocation that tells the
// linker to add the section's address to it. Getting that wrong does
// not produce a bad version string: it produces a resource directory
// pointing into unrelated memory, and Windows reports no version
// information at all.

const (
	machineAMD64 = 0x8664

	// IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_ALIGN_4BYTES |
	// IMAGE_SCN_MEM_READ
	rsrcCharacteristics = 0x00000040 | 0x00300000 | 0x40000000

	relAMD64Addr32NB = 3 // IMAGE_REL_AMD64_ADDR32NB: an RVA, not an address
	symClassStatic   = 3 // IMAGE_SYM_CLASS_STATIC

	rtVersion = 16 // RT_VERSION

	coffHeaderSize  = 20
	sectionHdrSize  = 40
	dirSize         = 16 // IMAGE_RESOURCE_DIRECTORY
	dirEntrySize    = 8  // IMAGE_RESOURCE_DIRECTORY_ENTRY
	dataEntrySize   = 16 // IMAGE_RESOURCE_DATA_ENTRY
	relocationSize  = 10
	symbolSize      = 18
	subdirectoryBit = 0x80000000
)

// coffObject wraps one resource blob in a COFF object file.
func coffObject(blob []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, fmt.Errorf("refusing to build an object around an empty resource")
	}

	// The tree is a fixed shape for a single resource, so every offset
	// is known up front. Named in order rather than computed inline, so
	// the relocation below can point at one of them by name instead of
	// by an arithmetic expression nobody can check.
	var (
		rootDir     = 0
		rootEntry   = rootDir + dirSize
		typeDir     = rootEntry + dirEntrySize
		typeEntry   = typeDir + dirSize
		nameDir     = typeEntry + dirEntrySize
		nameEntry   = nameDir + dirSize
		dataEntry   = nameEntry + dirEntrySize
		resourceAt  = dataEntry + dataEntrySize
		sectionSize = resourceAt + len(blob)
	)

	rsrc := new(bytes.Buffer)
	writeDir := func() {
		// Characteristics, TimeDateStamp, MajorVersion, MinorVersion are
		// all zero; one ID entry, no named entries.
		rsrc.Write(make([]byte, 12))
		binary.Write(rsrc, binary.LittleEndian, uint16(0)) // NumberOfNamedEntries
		binary.Write(rsrc, binary.LittleEndian, uint16(1)) // NumberOfIdEntries
	}
	writeEntry := func(id uint32, offset int, isDir bool) {
		binary.Write(rsrc, binary.LittleEndian, id)
		target := uint32(offset)
		if isDir {
			target |= subdirectoryBit
		}
		binary.Write(rsrc, binary.LittleEndian, target)
	}

	writeDir()
	writeEntry(rtVersion, typeDir, true)
	writeDir()
	writeEntry(1, nameDir, true) // resource id 1: the one VERSIONINFO
	writeDir()
	writeEntry(langUSEnglish, dataEntry, false)

	// IMAGE_RESOURCE_DATA_ENTRY. OffsetToData is the field the
	// relocation below rewrites; it holds a section-relative offset now
	// and an RVA after linking.
	binary.Write(rsrc, binary.LittleEndian, uint32(resourceAt))
	binary.Write(rsrc, binary.LittleEndian, uint32(len(blob)))
	binary.Write(rsrc, binary.LittleEndian, uint32(0)) // CodePage
	binary.Write(rsrc, binary.LittleEndian, uint32(0)) // Reserved
	rsrc.Write(blob)

	if rsrc.Len() != sectionSize {
		return nil, fmt.Errorf("resource section is %d bytes, expected %d -- the directory layout and the offsets disagree", rsrc.Len(), sectionSize)
	}

	var (
		rawDataAt    = coffHeaderSize + sectionHdrSize
		relocationAt = rawDataAt + sectionSize
		symbolsAt    = relocationAt + relocationSize
	)

	out := new(bytes.Buffer)
	w16 := func(v uint16) { binary.Write(out, binary.LittleEndian, v) }
	w32 := func(v uint32) { binary.Write(out, binary.LittleEndian, v) }

	// IMAGE_FILE_HEADER
	w16(machineAMD64)
	w16(1) // NumberOfSections
	w32(0) // TimeDateStamp: zero, so the object is reproducible
	w32(uint32(symbolsAt))
	w32(1) // NumberOfSymbols: the .rsrc section symbol the reloc names
	w16(0) // SizeOfOptionalHeader: none in an object file
	w16(0) // Characteristics

	// IMAGE_SECTION_HEADER
	out.Write(sectionName(".rsrc"))
	w32(0) // VirtualSize: the linker decides
	w32(0) // VirtualAddress: likewise
	w32(uint32(sectionSize))
	w32(uint32(rawDataAt))
	w32(uint32(relocationAt))
	w32(0) // PointerToLinenumbers
	w16(1) // NumberOfRelocations
	w16(0) // NumberOfLinenumbers
	w32(rsrcCharacteristics)

	out.Write(rsrc.Bytes())

	// The one relocation: rewrite OffsetToData, the first field of the
	// data entry, as an RVA relative to this section's symbol.
	w32(uint32(dataEntry))
	w32(0) // SymbolTableIndex: the .rsrc symbol below
	w16(relAMD64Addr32NB)

	// The section symbol the relocation refers to.
	out.Write(sectionName(".rsrc"))
	w32(0) // Value: the start of the section
	w16(1) // SectionNumber: one-based, so .rsrc
	w16(0) // Type
	out.WriteByte(symClassStatic)
	out.WriteByte(0) // NumberOfAuxSymbols

	// An empty string table is still four bytes holding its own size.
	// Omitting it leaves a reader expecting a length where the file ends.
	w32(4)

	return out.Bytes(), nil
}

// sectionName pads a name into the fixed 8-byte field. Names longer
// than that live in the string table, which this object does not have
// -- and ".rsrc" is the only name it ever writes.
func sectionName(name string) []byte {
	b := make([]byte, 8)
	copy(b, name)
	return b
}
