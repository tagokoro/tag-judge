package domain

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
)

// tinyWebP is a 4x2 red lossless WebP; the standard library cannot encode one.
const tinyWebP = "UklGRhwAAABXRUJQVlA4TA8AAAAvA0AAAAcQ/Y/+ByKi/wEA"

func TestNormalizeAvatarAcceptsPNGJPEGAndWebP(t *testing.T) {
	webp, err := base64.StdEncoding.DecodeString(tinyWebP)
	if err != nil {
		t.Fatal(err)
	}
	inputs := map[string][]byte{
		"png":  encodeTestImage(t, png.Encode, filled(30, 20, color.RGBA{R: 255, A: 255})),
		"jpeg": encodeTestImage(t, func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) }, filled(30, 20, color.RGBA{G: 255, A: 255})),
		"webp": webp,
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			out, err := NormalizeAvatar(input)
			if err != nil {
				t.Fatalf("NormalizeAvatar returned error: %v", err)
			}
			config, format, err := image.DecodeConfig(bytes.NewReader(out))
			if err != nil || format != "png" || config.Width != AvatarSize || config.Height != AvatarSize {
				t.Fatalf("output = %s %dx%d, err = %v", format, config.Width, config.Height, err)
			}
		})
	}
}

func TestNormalizeAvatarCropsTheCenter(t *testing.T) {
	// Blue in the middle third, red on both sides: only blue should remain.
	source := filled(300, 100, color.RGBA{R: 255, A: 255})
	for x := 100; x < 200; x++ {
		for y := 0; y < 100; y++ {
			source.Set(x, y, color.RGBA{B: 255, A: 255})
		}
	}
	out, err := NormalizeAvatar(encodeTestImage(t, png.Encode, source))
	if err != nil {
		t.Fatalf("NormalizeAvatar returned error: %v", err)
	}
	avatar, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	for _, point := range []image.Point{{0, 0}, {AvatarSize / 2, AvatarSize / 2}, {AvatarSize - 1, AvatarSize - 1}} {
		r, _, b, _ := avatar.At(point.X, point.Y).RGBA()
		if r != 0 || b == 0 {
			t.Fatalf("pixel %v = %v, want blue", point, avatar.At(point.X, point.Y))
		}
	}
}

func TestNormalizeAvatarDropsMetadata(t *testing.T) {
	plain := encodeTestImage(t, func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) }, filled(10, 10, color.White))
	// An APP1 segment right after the SOI marker, as cameras write EXIF.
	payload := []byte("Exif\x00\x00secret-gps-location")
	segment := append([]byte{0xFF, 0xE1, 0, 0}, payload...)
	binary.BigEndian.PutUint16(segment[2:], uint16(len(payload)+2))
	withExif := append(append(append([]byte{}, plain[:2]...), segment...), plain[2:]...)

	out, err := NormalizeAvatar(withExif)
	if err != nil {
		t.Fatalf("NormalizeAvatar returned error: %v", err)
	}
	if bytes.Contains(out, []byte("secret-gps-location")) {
		t.Fatal("output still holds the EXIF payload")
	}
}

func TestNormalizeAvatarRejects(t *testing.T) {
	gifData := encodeTestImage(t, func(w io.Writer, m image.Image) error { return gif.Encode(w, m, nil) }, filled(4, 4, color.Black))
	tests := []struct {
		name string
		data []byte
		want error
	}{
		{name: "empty", data: nil, want: ErrUnsupportedAvatar},
		{name: "html", data: []byte("<html><script>alert(1)</script></html>"), want: ErrUnsupportedAvatar},
		{name: "gif", data: gifData, want: ErrUnsupportedAvatar},
		{name: "truncated png", data: encodeTestImage(t, png.Encode, filled(64, 64, color.White))[:60], want: ErrUnsupportedAvatar},
		{name: "huge dimensions", data: pngClaimingSize(t, 5000, 5000), want: ErrAvatarTooLarge},
		{name: "over 1 MB", data: make([]byte, AvatarMaxBytes+1), want: ErrAvatarTooLarge},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NormalizeAvatar(test.data); !errors.Is(err, test.want) {
				t.Fatalf("err = %v, want %v", err, test.want)
			}
		})
	}
}

func TestValidAvatarID(t *testing.T) {
	if !ValidAvatarID("0123456789abcdef0123456789abcdef") {
		t.Fatal("ValidAvatarID rejected a valid id")
	}
	for _, id := range []string{"", "0123456789ABCDEF0123456789ABCDEF", "../submissions/x", "0123456789abcdef"} {
		if ValidAvatarID(id) {
			t.Fatalf("ValidAvatarID(%q) = true", id)
		}
	}
}

func filled(width, height int, c color.Color) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := 0; x < width; x++ {
		for y := 0; y < height; y++ {
			m.Set(x, y, c)
		}
	}
	return m
}

func encodeTestImage(t *testing.T, encode func(io.Writer, image.Image) error, m image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := encode(&buf, m); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return buf.Bytes()
}

// pngClaimingSize is a 1x1 PNG whose header claims width x height, the shape
// of a decompression bomb.
func pngClaimingSize(t *testing.T, width, height uint32) []byte {
	t.Helper()
	data := encodeTestImage(t, png.Encode, filled(1, 1, color.White))
	// Signature (8), IHDR length (4), "IHDR" (4), then width and height.
	binary.BigEndian.PutUint32(data[16:], width)
	binary.BigEndian.PutUint32(data[20:], height)
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}
