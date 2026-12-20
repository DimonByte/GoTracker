package meta

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decode only (to read sizes; WebP files are left as they are)
)

// Image compression (Admin → Storage). When on, downloaded covers, backgrounds
// and cached images are scaled down to a sensible size and re-saved as JPEG/PNG
// at the chosen quality — but only when that makes the file smaller. File names
// and formats stay the same, so nothing that points at an image has to change.

// ImageLimits are the largest widths kept per image kind.
var ImageLimits = map[string]int{"c": 700, "b": 1920, "x": 500, "l": 700, "u": 2400}

// CompressionOn reports whether image compression is enabled (off by default).
func CompressionOn() bool { return setting("image_compress") == "1" }

func compressionQuality() int {
	q, err := strconv.Atoi(setting("image_quality"))
	if err != nil || q < 40 || q > 95 {
		return 82
	}
	return q
}

// MaxImagePixels is the most pixels an image may have to be decoded (or
// accepted as an upload): a small file can claim a huge picture (a
// "decompression bomb") that would take gigabytes of memory to open.
const MaxImagePixels = 64 << 20 // 64 megapixels, e.g. 8192 x 8192

// ImageTooBig reports whether data's header claims more pixels than
// MaxImagePixels (or a side over 32768). Formats it can't read say false.
func ImageTooBig(data []byte) bool {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return false
	}
	return c.Width <= 0 || c.Height <= 0 || c.Width > 32768 || c.Height > 32768 || int64(c.Width)*int64(c.Height) > MaxImagePixels
}

// CompressFile shrinks one image in place. kind is the file-name prefix
// (c cover, b backdrop, x cache, l local, u upload). It returns bytes saved.
func CompressFile(path, kind string) (int64, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		return 0, nil // GIF (may be animated), WebP and AVIF are left alone
	}
	orig, err := os.ReadFile(path) // #nosec G304 -- a file inside GoTracker's images or cache folder
	if err != nil {
		return 0, err
	}
	if ImageTooBig(orig) {
		return 0, nil // too large to open safely; keep it as it is
	}
	img, format, err := image.Decode(bytes.NewReader(orig))
	if err != nil {
		return 0, nil // not something we can improve; keep it
	}
	maxW := ImageLimits[kind]
	if maxW == 0 {
		maxW = 1920
	}
	b := img.Bounds()
	if b.Dx() > maxW {
		h := b.Dy() * maxW / b.Dx()
		dst := image.NewRGBA(image.Rect(0, 0, maxW, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
		img = dst
	}
	var out bytes.Buffer
	switch {
	case format == "jpeg":
		err = jpeg.Encode(&out, flatten(img), &jpeg.Options{Quality: compressionQuality()})
	default: // png keeps transparency
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		err = enc.Encode(&out, img)
	}
	if err != nil || out.Len() == 0 || out.Len() >= len(orig) {
		return 0, err
	}
	tmp := path + ".partial"
	if err := os.WriteFile(tmp, out.Bytes(), 0o600); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	return int64(len(orig) - out.Len()), nil
}

// flatten draws transparent pixels onto white for JPEG.
func flatten(img image.Image) image.Image {
	if _, ok := img.(*image.YCbCr); ok {
		return img
	}
	b := img.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, b, img, b.Min, draw.Over)
	return dst
}

// CompressDir compresses every JPEG/PNG under dir (Admin → "Compress existing
// images"). progress is called after each file.
func CompressDir(dir string, progress func(done int, saved int64)) (files int, saved int64) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, 0
	}
	defer root.Close()
	_ = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		kind := ""
		if len(name) > 1 && name[1] == '-' {
			kind = name[:1]
		}
		n, err := CompressFile(filepath.Join(dir, filepath.FromSlash(rel)), kind)
		if err == nil && n > 0 {
			files++
			saved += n
		}
		if progress != nil {
			progress(files, saved)
		}
		return nil
	})
	return files, saved
}

func init() {
	// make sure GIF is registered for image.Decode (animated GIFs are skipped by extension anyway)
	_ = gif.Decode
}
