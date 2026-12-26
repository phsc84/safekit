package winres

// Types of resources (RT_*).
const (
	typeIcon      = 3
	typeIconGroup = 14
	typeVersion   = 16
	typeManifest  = 24
)

const languageEnglish = 0x409

// resource is one resource. They are sorted by type, then ID.
type resource struct {
	kind, id uint32
	data     []byte
}

// object returns a COFF object file for amd64 with one section, .rsrc: the
// directory of three levels (type, ID, language), the data entries, the data.
// Each entry holds the address of its data, which only the linker knows, so
// each has a relocation. Nothing in the file depends on the time.
func object(rs []resource) []byte {
	section, relocations := resourceSection(rs)
	const header, sectionHeader = 20, 40
	const start = header + sectionHeader
	relocStart := start + len(section)
	symbolStart := relocStart + 10*len(relocations)

	// File header: machine, sections, time, symbols, optional header, flags.
	b := le.AppendUint16(nil, 0x8664)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, uint32(symbolStart))
	b = le.AppendUint32(b, 1)
	b = le.AppendUint32(b, 0)

	// Section header.
	b = append(b, ".rsrc\x00\x00\x00"...)
	b = le.AppendUint32(b, 0) // virtual size and address: set by the linker
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, uint32(len(section)))
	b = le.AppendUint32(b, start)
	b = le.AppendUint32(b, uint32(relocStart))
	b = le.AppendUint32(b, 0) // line numbers
	b = le.AppendUint16(b, uint16(len(relocations)))
	b = le.AppendUint16(b, 0)
	b = le.AppendUint32(b, 0x40000040) // initialized data, readable

	b = append(b, section...)
	for _, offset := range relocations {
		b = le.AppendUint32(b, offset)
		b = le.AppendUint32(b, 0) // the symbol below
		b = le.AppendUint16(b, 3) // IMAGE_REL_AMD64_ADDR32NB: relative to the image
	}

	// The symbol of the section, then an empty string table.
	b = append(b, ".rsrc\x00\x00\x00"...)
	b = le.AppendUint32(b, 0)
	b = le.AppendUint16(b, 1) // section 1
	b = le.AppendUint16(b, 0)
	b = append(b, 3, 0) // static, no further entries
	return le.AppendUint32(b, 4)
}

// resourceSection returns the section and the places in it that need a
// relocation.
func resourceSection(rs []resource) (section []byte, relocations []uint32) {
	const directory, entry, dataEntry = 16, 8, 16
	const subdirectory = 0x80000000
	var kinds [][]resource
	for _, r := range rs {
		if n := len(kinds); n == 0 || kinds[n-1][0].kind != r.kind {
			kinds = append(kinds, nil)
		}
		kinds[len(kinds)-1] = append(kinds[len(kinds)-1], r)
	}
	// The levels follow each other; every resource has one language.
	ids := uint32(directory + entry*len(kinds))
	languages := ids + uint32(directory*len(kinds)+entry*len(rs))
	entries := languages + uint32((directory+entry)*len(rs))
	data := entries + uint32(dataEntry*len(rs))

	open := func(count int) {
		section = append(section, make([]byte, 14)...)
		section = le.AppendUint16(section, uint16(count))
	}
	add := func(id, target uint32) {
		section = le.AppendUint32(section, id)
		section = le.AppendUint32(section, target)
	}
	open(len(kinds))
	next := ids
	for _, k := range kinds {
		add(k[0].kind, subdirectory|next)
		next += uint32(directory + entry*len(k))
	}
	next = languages
	for _, k := range kinds {
		open(len(k))
		for _, r := range k {
			add(r.id, subdirectory|next)
			next += directory + entry
		}
	}
	for i := range rs {
		open(1)
		add(languageEnglish, entries+uint32(dataEntry*i))
	}
	var bodies []byte
	for _, r := range rs {
		relocations = append(relocations, uint32(len(section)))
		add(data+uint32(len(bodies)), uint32(len(r.data)))
		add(0, 0) // code page, reserved
		bodies = append(bodies, r.data...)
		for len(bodies)%8 != 0 {
			bodies = append(bodies, 0)
		}
	}
	return append(section, bodies...), relocations
}
