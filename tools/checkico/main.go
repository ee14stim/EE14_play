// Command checkico verifies that a Windows exe carries an embedded icon
// resource (RT_GROUP_ICON, type 14) by walking the .rsrc section's resource
// directory tree. Usage: go run ./tools/checkico ee14play.exe
package main

import (
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
)

// Resource type IDs we report on.
const (
	rtIcon      = 3  // RT_ICON: single icon images
	rtGroupIcon = 14 // RT_GROUP_ICON: the icon group Explorer uses
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: checkico <exe>")
		os.Exit(2)
	}
	f, err := pe.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()

	var rsrc *pe.Section
	for _, s := range f.Sections {
		if s.Name == ".rsrc" {
			rsrc = s
			break
		}
	}
	if rsrc == nil {
		fmt.Println("no .rsrc section: exe has no embedded resources")
		os.Exit(1)
	}
	raw, err := rsrc.Data()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data := raw
	rva := uint64(rsrc.VirtualAddress)
	u16 := func(off uint64) uint16 { return binary.LittleEndian.Uint16(data[off-rva:]) }
	u32 := func(off uint64) uint32 { return binary.LittleEndian.Uint32(data[off-rva:]) }

	found := map[uint32]int{}
	// walk descends the directory tree; at depth 0 entries are resource
	// types, at depth 1 names, at depth 2 languages with data entries.
	var walk func(dir uint64, typ uint32, depth int)
	walk = func(dir uint64, typ uint32, depth int) {
		named, id := u16(dir+12), u16(dir+14)
		for i := uint16(0); i < named+id; i++ {
			e := dir + 16 + uint64(i)*8
			key, off := uint64(u32(e)), uint64(u32(e+4))
			// The high bit of OffsetToData marks a subdirectory; the low 31
			// bits are its offset from the .rsrc section's RVA base.
			isDir := off&0x80000000 != 0
			name := uint32(key)
			switch {
			case isDir && depth == 0:
				walk(rva+(off&0x7fffffff), name, 1)
			case isDir:
				walk(rva+(off&0x7fffffff), typ, depth+1)
			case depth >= 2 && (typ == rtIcon || typ == rtGroupIcon):
				found[typ]++
			}
		}
	}
	walk(rva, 0, 0)

	if g := found[rtGroupIcon]; g > 0 {
		fmt.Printf("OK: %d RT_GROUP_ICON resource(s), %d RT_ICON image(s) embedded\n", g, found[rtIcon])
		return
	}
	fmt.Println("no icon resource found")
	os.Exit(1)
}
