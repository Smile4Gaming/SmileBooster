// mkres builds a Windows resource object (.syso) with the manifest, the icon
// and the version information, so the .exe looks like a normal program
// (icon in Explorer, details in Properties, UAC behaviour from the manifest).
//
//	go run ./tools/mkres -manifest m.xml -ico icon.ico -name "Smile Booster" -file SmileBooster.exe -version 2.1.0 -out rsrc.syso
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/akavel/rsrc/binutil"
	"github.com/akavel/rsrc/coff"
	"github.com/akavel/rsrc/ico"
)

type grpIconDir struct {
	ico.ICONDIR
	Entries []grpIconDirEntry
}

type grpIconDirEntry struct {
	ico.IconDirEntryCommon
	ID uint16
}

func (g grpIconDir) Size() int64 {
	return int64(binary.Size(g.ICONDIR) + len(g.Entries)*binary.Size(g.Entries[0]))
}

func raw(b []byte) *io.SectionReader {
	return io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b)))
}

// ---------------------------------------------------------------- VS_VERSIONINFO

func u16z(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2+2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return append(b, 0, 0)
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// block builds one version-info node: header, key, value, children.
func block(key string, value []byte, valueLen uint16, typ uint16, children ...[]byte) []byte {
	b := make([]byte, 6)
	b = append(b, u16z(key)...)
	b = pad4(b)
	b = append(b, value...)
	for _, c := range children {
		b = pad4(b)
		b = append(b, c...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], valueLen)
	binary.LittleEndian.PutUint16(b[4:], typ)
	return b
}

func str(key, val string) []byte {
	v := u16z(val)
	return block(key, v, uint16(len(v)/2), 1)
}

func versionParts(v string) [4]uint16 {
	var p [4]uint16
	for i, s := range strings.SplitN(v, ".", 4) {
		n, _ := strconv.Atoi(s)
		p[i] = uint16(n)
	}
	return p
}

func versionInfo(name, desc, file, version string) []byte {
	p := versionParts(version)
	fixed := make([]byte, 52)
	le := binary.LittleEndian
	le.PutUint32(fixed[0:], 0xFEEF04BD)
	le.PutUint32(fixed[4:], 0x00010000)
	le.PutUint32(fixed[8:], uint32(p[0])<<16|uint32(p[1]))
	le.PutUint32(fixed[12:], uint32(p[2])<<16|uint32(p[3]))
	le.PutUint32(fixed[16:], uint32(p[0])<<16|uint32(p[1]))
	le.PutUint32(fixed[20:], uint32(p[2])<<16|uint32(p[3]))
	le.PutUint32(fixed[24:], 0x3F)
	le.PutUint32(fixed[28:], 0)
	le.PutUint32(fixed[32:], 0x40004) // VOS_NT_WINDOWS32
	le.PutUint32(fixed[36:], 1)       // VFT_APP
	full := fmt.Sprintf("%d.%d.%d.%d", p[0], p[1], p[2], p[3])
	table := block("040904B0", nil, 0, 1,
		str("CompanyName", name),
		str("FileDescription", desc),
		str("FileVersion", full),
		str("InternalName", strings.TrimSuffix(file, ".exe")),
		str("LegalCopyright", name),
		str("OriginalFilename", file),
		str("ProductName", name),
		str("ProductVersion", full),
	)
	strings := block("StringFileInfo", nil, 0, 1, table)
	trans := make([]byte, 4)
	le.PutUint16(trans[0:], 0x0409)
	le.PutUint16(trans[2:], 0x04B0)
	vars := block("VarFileInfo", nil, 0, 1, block("Translation", trans, 4, 0))
	return block("VS_VERSION_INFO", fixed, 52, 0, strings, vars)
}

// ---------------------------------------------------------------- main

func main() {
	manifest := flag.String("manifest", "", "manifest file")
	icon := flag.String("ico", "", "icon file")
	name := flag.String("name", "Smile Booster", "product name")
	desc := flag.String("desc", "", "file description")
	file := flag.String("file", "SmileBooster.exe", "original file name")
	version := flag.String("version", "1.0.0", "version")
	out := flag.String("out", "rsrc_windows_amd64.syso", "output")
	flag.Parse()
	if *desc == "" {
		*desc = *name
	}

	c := coff.NewRSRC()
	if err := c.Arch("amd64"); err != nil {
		panic(err)
	}
	m, err := os.ReadFile(*manifest)
	if err != nil {
		panic(err)
	}
	c.AddResource(coff.RT_MANIFEST, 1, raw(m))

	f, err := os.Open(*icon)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	icons, err := ico.DecodeHeaders(f)
	if err != nil {
		panic(err)
	}
	group := grpIconDir{ICONDIR: ico.ICONDIR{Reserved: 0, Type: 1, Count: uint16(len(icons))}}
	id := uint16(3)
	for _, ic := range icons {
		c.AddResource(coff.RT_ICON, id, io.NewSectionReader(f, int64(ic.ImageOffset), int64(ic.BytesInRes)))
		group.Entries = append(group.Entries, grpIconDirEntry{ic.IconDirEntryCommon, id})
		id++
	}
	c.AddResource(coff.RT_GROUP_ICON, 2, group)
	c.AddResource(16, 1, raw(versionInfo(*name, *desc, *file, *version))) // RT_VERSION
	c.Freeze()

	o, err := os.Create(*out)
	if err != nil {
		panic(err)
	}
	defer o.Close()
	w := binutil.Writer{W: o}
	binutil.Walk(c, func(v reflect.Value, path string) error {
		if binutil.Plain(v.Kind()) {
			w.WriteLE(v.Interface())
			return nil
		}
		if vv, ok := v.Interface().(binutil.SizedReader); ok {
			w.WriteFromSized(vv)
			return binutil.WALK_SKIP
		}
		return nil
	})
	if w.Err != nil {
		panic(w.Err)
	}
	fmt.Println("wrote", *out)
}
