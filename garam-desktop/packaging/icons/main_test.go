package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrite_DrawsTheAppsIconForBothSystems(t *testing.T) {
	out := t.TempDir()
	require.NoError(t, write("../garam-desktop.svg", out))

	ico, err := os.ReadFile(filepath.Join(out, "garam.ico"))
	require.NoError(t, err)
	require.Equal(t, []byte{0, 0, 1, 0, 6, 0}, ico[:6])
	for i := range 6 {
		entry := ico[6+16*i:]
		size, at := binary.LittleEndian.Uint32(entry[8:]), binary.LittleEndian.Uint32(entry[12:])
		img, err := png.Decode(bytes.NewReader(ico[at : at+size]))
		require.NoError(t, err)
		assert.Equal(t, int(entry[0]), img.Bounds().Dx()%256)
	}

	icns, err := os.ReadFile(filepath.Join(out, "garam.icns"))
	require.NoError(t, err)
	assert.Equal(t, "icns", string(icns[:4]))
	assert.Equal(t, len(icns), int(binary.BigEndian.Uint32(icns[4:])))
	var kinds []string
	for at := 8; at < len(icns); at += int(binary.BigEndian.Uint32(icns[at+4:])) {
		kinds = append(kinds, string(icns[at:at+4]))
		_, err := png.Decode(bytes.NewReader(icns[at+8 : at+int(binary.BigEndian.Uint32(icns[at+4:]))]))
		require.NoError(t, err)
	}
	assert.Contains(t, kinds, "ic10")
}

func TestResource_IsAnObjectForX8664WindowsHoldingTheIcon(t *testing.T) {
	out := t.TempDir()
	require.NoError(t, write("../garam-desktop.svg", out))
	syso := filepath.Join(out, "rsrc.syso")

	require.NoError(t, resource(filepath.Join(out, "garam.ico"), syso))

	object, err := pe.Open(syso)
	require.NoError(t, err)
	defer func() { _ = object.Close() }()
	assert.Equal(t, uint16(pe.IMAGE_FILE_MACHINE_AMD64), object.Machine)
	section := object.Section(".rsrc")
	require.NotNil(t, section)
	ico, err := os.ReadFile(filepath.Join(out, "garam.ico"))
	require.NoError(t, err)
	assert.Greater(t, int(section.Size), len(ico)/2)
}

func TestDraw_FillsTheSquareAndLeavesTheLetterWhite(t *testing.T) {
	data, err := os.ReadFile("../garam-desktop.svg")
	require.NoError(t, err)
	icon, err := parse(data)
	require.NoError(t, err)

	img := icon.draw(100)

	ink := color.NRGBA{R: 0x16, G: 0x20, B: 0x2e, A: 0xff}
	assert.Equal(t, ink, img.NRGBAAt(8, 50), "the square")
	assert.Equal(t, white, img.NRGBAAt(50, 50), "the letter's stem")
	assert.Equal(t, white, img.NRGBAAt(30, 20), "the letter's top arm")
	assert.Less(t, img.NRGBAAt(0, 0).A, uint8(0xff), "a rounded corner")
	assert.Equal(t, uint8(0xff), img.NRGBAAt(50, 0).A, "a straight edge")
}

func TestParse_RefusesAShapeItDoesNotRead(t *testing.T) {
	_, err := parse([]byte(`<svg viewBox="0 0 10 10"><path fill="#000000" fill-rule="evenodd" d="M0 0L5 5Z"/></svg>`))
	require.ErrorContains(t, err, `"L"`)
}
