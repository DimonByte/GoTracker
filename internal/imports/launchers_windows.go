package imports

import (
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// eachKey reads the subkeys of a key under HKLM's 32-bit software.
func eachKey(path string, fn func(id string, val func(string) string)) {
	root := `SOFTWARE\WOW6432Node\` + path
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, root, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, n := range names {
		sk, err := registry.OpenKey(registry.LOCAL_MACHINE, root+`\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		fn(n, func(name string) string {
			v, _, err := sk.GetStringValue(name)
			if err != nil {
				return ""
			}
			return strings.TrimSpace(v)
		})
		_ = sk.Close()
	}
}

func registryGOG() []InstalledGame {
	var out []InstalledGame
	eachKey(`GOG.com\Games`, func(id string, val func(string) string) {
		if val("dependsOn") != "" || val("gameName") == "" { // a DLC
			return
		}
		out = append(out, InstalledGame{Store: "GOG", ID: id, Name: val("gameName"), InstallTo: cleanDir(val("path"))})
	})
	return out
}

func registryUbisoft() []InstalledGame {
	names := map[string]string{}
	eachKey(`Microsoft\Windows\CurrentVersion\Uninstall`, func(key string, val func(string) string) {
		if id, ok := strings.CutPrefix(key, "Uplay Install "); ok {
			names[id] = val("DisplayName")
		}
	})
	var out []InstalledGame
	eachKey(`Ubisoft\Launcher\Installs`, func(id string, val func(string) string) {
		dir := cleanDir(filepath.FromSlash(val("InstallDir")))
		name := names[id]
		if name == "" && dir != "" {
			name = filepath.Base(dir)
		}
		if name != "" {
			out = append(out, InstalledGame{Store: "Ubisoft", ID: id, Name: name, InstallTo: dir})
		}
	})
	return out
}

// fixedDrives are the computer's own drives (not network, USB or disc ones).
func fixedDrives() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []string
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, err := windows.UTF16PtrFromString(root)
		if err == nil && windows.GetDriveType(p) == windows.DRIVE_FIXED {
			out = append(out, root)
		}
	}
	return out
}

// HasDiscDrive reports whether this computer has a drive for discs.
func HasDiscDrive() bool { return len(discDrives()) > 0 }

func discDrives() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []string
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, err := windows.UTF16PtrFromString(root)
		if err == nil && windows.GetDriveType(p) == windows.DRIVE_CDROM {
			out = append(out, root)
		}
	}
	return out
}

// discVolumes lists the drives with a disc in them. An empty drive answers
// with an error at once.
func discVolumes() []discVolume {
	var out []discVolume
	for _, root := range discDrives() {
		p, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		var name [windows.MAX_PATH + 1]uint16
		var serial uint32
		if windows.GetVolumeInformation(p, &name[0], uint32(len(name)), &serial, nil, nil, nil, 0) != nil {
			continue
		}
		out = append(out, discVolume{root, windows.UTF16ToString(name[:]), strconv.FormatUint(uint64(serial), 16)})
	}
	return out
}
