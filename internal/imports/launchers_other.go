//go:build !windows

package imports

import (
	"os"
	"path/filepath"
	"strings"
)

func registryGOG() []InstalledGame     { return nil }
func registryUbisoft() []InstalledGame { return nil }
func fixedDrives() []string            { return nil }

// HasDiscDrive reports whether this computer has a drive for discs.
func HasDiscDrive() bool {
	if len(discVolumes()) > 0 {
		return true
	}
	m, _ := filepath.Glob("/dev/sr[0-9]*")
	return len(m) > 0
}

// discVolumes lists the discs that are mounted: on Linux the ones with a
// disc's file system, on macOS the volumes laid out like a DVD or Blu-ray.
func discVolumes() []discVolume {
	var out []discVolume
	if b, err := os.ReadFile("/proc/mounts"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Fields(l)
			if len(f) < 3 || !strings.HasPrefix(f[0], "/dev/sr") {
				continue
			}
			root := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`).Replace(f[1])
			out = append(out, discVolume{root: root, label: filepath.Base(root)})
		}
		return out
	}
	vols, _ := filepath.Glob("/Volumes/*")
	for _, v := range vols {
		if isDirAt(v, "VIDEO_TS") || isDirAt(v, "BDMV") {
			out = append(out, discVolume{root: v, label: filepath.Base(v)})
		}
	}
	return out
}
