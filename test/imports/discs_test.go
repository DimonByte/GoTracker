package imports_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"gotracker/internal/imports"
)

func TestCleanDiscName(t *testing.T) {
	for label, want := range map[string]struct {
		title     string
		season, n int
	}{
		"VIOLET_EVERGARDEN_D1":            {"Violet Evergarden", 0, 1},
		"VIOLET_EVERGARDEN":               {"Violet Evergarden", 0, 0},
		"Violet Evergarden: Blu-ray Disc": {"Violet Evergarden", 0, 0},
		"BREAKING_BAD_S2_D3":              {"Breaking Bad", 2, 3},
		"BREAKING_BAD_S2D3":               {"Breaking Bad", 2, 3},
		"THE_LORD_OF_THE_RINGS":           {"The Lord of the Rings", 0, 0},
		"ROCKY_II":                        {"Rocky II", 0, 0},
		"Planet Earth II - Disc 2":        {"Planet Earth II", 0, 2},
		"BLADE_RUNNER_2049":               {"Blade Runner 2049", 0, 0},
		"1917":                            {"1917", 0, 0},
		"DVD_VIDEO":                       {"", 0, 0},
		"Audio CD":                        {"", 0, 0},
		"LOGICAL_VOLUME_ID":               {"", 0, 0},
		"":                                {"", 0, 0},
	} {
		title, s, n := imports.CleanDiscName(label)
		if title != want.title || s != want.season || n != want.n {
			t.Errorf("%q: %q season %d disc %d, want %+v", label, title, s, n, want)
		}
	}
}

func TestReadDisc(t *testing.T) {
	bd := t.TempDir()
	meta := filepath.Join(bd, "BDMV", "META", "DL")
	_ = os.MkdirAll(meta, 0o750)
	_ = os.WriteFile(filepath.Join(meta, "bdmt_eng.xml"), []byte(`<?xml version="1.0" encoding="utf-8"?><disclib xmlns="urn:BDA:bdmv;disclib"><di:discinfo xmlns:di="urn:BDA:bdmv;discinfo"><di:title><di:name>Violet Evergarden</di:name></di:title></di:discinfo></disclib>`), 0o600)
	if d := imports.ReadDisc(bd, "VE_D2"); d.Kind != "bluray" || d.Title != "Violet Evergarden" || d.Number != 2 {
		t.Errorf("blu-ray: %+v", d)
	}
	dvd := t.TempDir()
	_ = os.Mkdir(filepath.Join(dvd, "VIDEO_TS"), 0o750)
	if d := imports.ReadDisc(dvd, "SPIRITED_AWAY"); d.Kind != "dvd" || d.Title != "Spirited Away" {
		t.Errorf("dvd: %+v", d)
	}
	cd := t.TempDir()
	at := 0
	for n, length := range []int{1000, 2000} {
		b := make([]byte, 44)
		copy(b, "RIFF")
		copy(b[8:], "CDDAfmt ")
		binary.LittleEndian.PutUint16(b[22:], uint16(n+1))
		binary.LittleEndian.PutUint32(b[28:], uint32(at))
		binary.LittleEndian.PutUint32(b[32:], uint32(length))
		_ = os.WriteFile(filepath.Join(cd, "Track0"+strconv.Itoa(n+1)+".cda"), b, 0o600)
		at += length
	}
	if d := imports.ReadDisc(cd, "Audio CD"); d.Kind != "cd" || !slices.Equal(d.TOC, []int{150, 1150, 3150}) {
		t.Errorf("cd: %+v", d)
	}
	if d := imports.ReadDisc(t.TempDir(), "SETUP"); d.Kind != "data" {
		t.Errorf("data: %+v", d)
	}
}
