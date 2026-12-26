package winres

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

var le = binary.LittleEndian

const manifestText = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="NAME" version="NUMBER.0" processorArchitecture="amd64"/>
  <description>NAME</description>
  <!-- Common controls 6: current visual styles. -->
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <!-- Runs with the rights of the user; never asks for elevation. -->
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <!-- Windows 10 and 11. -->
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <!-- Per-monitor DPI awareness (v2), with the older setting as fallback; long paths. -->
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2, PerMonitor</dpiAwareness>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware>
    </windowsSettings>
  </application>
</assembly>
`

func manifest(s Settings) []byte {
	var name bytes.Buffer
	_ = xml.EscapeText(&name, []byte(s.Name)) // a bytes.Buffer never fails
	return []byte(strings.NewReplacer("NAME", name.String(), "NUMBER", s.Version).Replace(manifestText))
}

// splitIcon takes an .ico file apart into its images and the group that names
// them by their resource IDs, 1 and up.
func splitIcon(ico []byte) (images [][]byte, group []byte, err error) {
	const header, entry = 6, 16
	bad := errors.New("not a valid .ico file")
	if len(ico) < header || le.Uint16(ico) != 0 || le.Uint16(ico[2:]) != 1 {
		return nil, nil, bad
	}
	count := int(le.Uint16(ico[4:]))
	if count == 0 || len(ico) < header+count*entry {
		return nil, nil, bad
	}
	group = append(group, ico[:header]...)
	for i := range count {
		e := ico[header+i*entry:][:entry]
		size, offset := uint64(le.Uint32(e[8:])), uint64(le.Uint32(e[12:]))
		if size == 0 || offset+size > uint64(len(ico)) {
			return nil, nil, bad
		}
		images = append(images, ico[offset:offset+size])
		// As in the file, with the ID in place of the offset.
		group = append(group, e[:12]...)
		group = le.AppendUint16(group, uint16(i+1))
	}
	return images, group, nil
}

// versionInfo is VS_VERSIONINFO: the number of the settings for programs, the
// version of the build as text for people.
func versionInfo(s Settings, version string) ([]byte, error) {
	if version != s.Version && !strings.HasPrefix(version, s.Version+"+") {
		return nil, fmt.Errorf("version %q does not belong to %s of the settings", version, s.Version)
	}
	var n [3]uint32
	for i, part := range numberRE.FindStringSubmatch(s.Version)[1:] {
		v, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return nil, err
		}
		n[i] = uint32(v)
	}
	var fixed []byte
	high, low := n[0]<<16|n[1], n[2]<<16
	for _, v := range []uint32{
		0xFEEF04BD, 0x10000, // signature, version of the structure
		high, low, high, low, // file, product
		0x3F, 0, // mask of the flags, flags
		0x40004, 1, 0, // Windows NT, a program, no subtype
		0, 0, // date
	} {
		fixed = le.AppendUint32(fixed, v)
	}
	var texts [][]byte
	for _, t := range [][2]string{
		{"CompanyName", s.Company},
		{"FileDescription", s.Name},
		{"FileVersion", s.Version},
		{"InternalName", s.Name},
		{"LegalCopyright", s.Copyright},
		{"OriginalFilename", s.Filename},
		{"ProductName", s.Name},
		{"ProductVersion", version},
	} {
		value := utf16z(t[1])
		texts = append(texts, block(t[0], value, len(value)/2, true))
	}
	// 0409 04B0: English (United States), Unicode.
	language := []byte{0x09, 0x04, 0xB0, 0x04}
	return block("VS_VERSION_INFO", fixed, len(fixed), false,
		block("StringFileInfo", nil, 0, true, block("040904B0", nil, 0, true, texts...)),
		block("VarFileInfo", nil, 0, true, block("Translation", language, len(language), false))), nil
}

// block is the structure all parts of VS_VERSIONINFO share. length is that of
// the value, in characters for text and in bytes for anything else.
func block(key string, value []byte, length int, text bool, children ...[]byte) []byte {
	b := make([]byte, 6)
	b = pad4(append(b, utf16z(key)...))
	b = append(b, value...)
	for _, c := range children {
		b = append(pad4(b), c...)
	}
	le.PutUint16(b, uint16(len(b)))
	le.PutUint16(b[2:], uint16(length))
	if text {
		le.PutUint16(b[4:], 1)
	}
	return b
}

func utf16z(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s + "\x00")) {
		b = le.AppendUint16(b, u)
	}
	return b
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}
