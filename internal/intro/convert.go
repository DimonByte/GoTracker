package intro

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// SegSecs is the length of one piece of a converted video, in seconds.
const SegSecs = 6

// Quality is one of the sizes a video can be converted to.
type Quality struct {
	Height int // of a 16:9 picture; wider or taller ones fit inside that box
	Kbps   int // the most the picture may use
}

// Qualities are the sizes offered, largest first.
var Qualities = []Quality{{2160, 28000}, {1440, 14000}, {1080, 8000}, {720, 4000}, {480, 1800}, {360, 900}}

// QualityOf finds one of Qualities by its height.
func QualityOf(height int) (Quality, bool) {
	for _, q := range Qualities {
		if q.Height == height {
			return q, true
		}
	}
	return Quality{}, false
}

// QualitiesFor are the sizes a video of w×h can be converted to: its own size
// (for a browser that can't play the file itself) and the smaller ones.
func QualitiesFor(w, h int) []Quality {
	box := max(h, w*9/16) // a 1920×800 film is a 1080p one
	var out []Quality
	for _, q := range Qualities {
		if box == 0 || q.Height <= box+box/8 {
			out = append(out, q)
		}
	}
	if len(out) == 0 {
		out = append(out, Qualities[len(Qualities)-1])
	}
	return out
}

// Encoders are ffmpeg's H.264 encoders on offer ("" is the processor's).
var Encoders = []string{"", "h264_nvenc", "h264_qsv", "h264_amf", "h264_videotoolbox"}

// Convert is one run of ffmpeg that writes a video's pieces from piece First on.
type Convert struct {
	Path    string
	Dir     string // where init.mp4 and 00000.m4s… go
	First   int
	Quality Quality // the zero Quality is sound only
	Audio   int     // which audio track, from 0
	HDR     bool    // turn HDR into normal colours
	Encoder string  // one of Encoders
}

// toSDR says whether this ffmpeg can turn HDR colours into normal ones properly.
var toSDR = sync.OnceValue(func() bool {
	ff := FFmpeg()
	if ff == "" {
		return false
	}
	cmd := exec.Command(ff, "-hide_banner", "-filters") // #nosec G204 -- the ffmpeg program found on PATH, fixed arguments
	hide(cmd)
	b, _ := cmd.Output()
	return bytes.Contains(b, []byte(" zscale ")) && bytes.Contains(b, []byte(" tonemap "))
})

// Args are ffmpeg's arguments for the run: H.264 and AAC in fragmented MP4, cut
// into pieces of the same length, so the list of them is known beforehand and
// any piece can be made on its own.
func (c Convert) Args() []string {
	n := strconv.Itoa
	from := n(c.First * SegSecs)
	// with forward slashes, also on Windows: ffmpeg looks for one to find the
	// list's folder, and without it init.mp4 ends up in the current folder
	out := filepath.ToSlash(c.Dir) + "/"
	a := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-ss", from, "-i", c.Path,
		"-map", "0:a:" + n(c.Audio) + "?", "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1"}
	if c.Quality.Height > 0 {
		a = append(a, c.picture()...)
	}
	return append(a, "-c:a", "aac", "-b:a", "192k", "-ac", "2", "-ar", "48000",
		"-output_ts_offset", from,
		"-f", "hls", "-hls_time", n(SegSecs), "-hls_list_size", "0", "-hls_segment_type", "fmp4",
		"-hls_flags", "temp_file+independent_segments", // a piece gets its name when it's complete
		"-hls_segment_options", "movflags=+frag_discont+negative_cts_offsets", // its times count from the start of the video
		"-start_number", n(c.First), "-hls_fmp4_init_filename", "init.mp4",
		"-hls_segment_filename", strings.ReplaceAll(out, "%", "%%")+"%05d.m4s", out+"list.m3u8")
}

// picture are the arguments that convert the video track.
func (c Convert) picture() []string {
	n := strconv.Itoa
	w, h := c.Quality.Height*16/9, c.Quality.Height
	w -= w % 2
	vf := fmt.Sprintf("scale=w='min(%d,iw)':h='min(%d,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2", w, h)
	if c.HDR && toSDR() {
		vf += ",zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv"
	}
	vf += ",format=yuv420p"
	level := "4.2"
	if h > 1080 {
		level = "5.2"
	}
	a := []string{"-map", "0:v:0", "-vf", vf}
	enc := c.Encoder
	if enc == "" {
		a = append(a, "-c:v", "libx264", "-preset", "veryfast", "-crf", "22", "-sc_threshold", "0")
	} else {
		a = append(a, "-c:v", enc, "-b:v", n(c.Quality.Kbps)+"k")
		if enc == "h264_nvenc" {
			a = append(a, "-forced-idr", "1")
		}
	}
	return append(a, "-profile:v", "high", "-level:v", level, "-maxrate", n(c.Quality.Kbps)+"k", "-bufsize", n(c.Quality.Kbps*2)+"k",
		"-force_key_frames", "expr:gte(t,n_forced*"+n(SegSecs)+")")
}

// Run converts until the end of the video or until ctx ends.
func (c Convert) Run(ctx context.Context) error {
	ff := FFmpeg()
	if ff == "" {
		return errors.New("ffmpeg isn't installed")
	}
	cmd := exec.CommandContext(ctx, ff, c.Args()...) // #nosec G204 -- the ffmpeg program found on PATH, run without a shell; the paths are single arguments
	hide(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("ffmpeg: " + lastLine(strings.TrimSpace(stderr.String())))
	}
	return nil
}

// PlainInit blanks the edit lists of an init.mp4. ffmpeg writes the moment a
// run started into them, which would move every piece by that much.
func PlainInit(b []byte) []byte {
	b = bytes.Clone(b)
	var walk func(b []byte)
	walk = func(b []byte) {
		for len(b) >= 8 {
			n := int(binary.BigEndian.Uint32(b))
			if n < 8 || n > len(b) {
				return
			}
			switch string(b[4:8]) {
			case "moov", "trak":
				walk(b[8:n])
			case "edts":
				copy(b[4:8], "free")
			}
			b = b[n:]
		}
	}
	walk(b)
	return b
}
