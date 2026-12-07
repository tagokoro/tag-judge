package domain

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg" // registers the JPEG decoder
	"image/png"
	"regexp"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registers the WebP decoder
)

const (
	// AvatarMaxBytes caps an uploaded picture before it is decoded.
	AvatarMaxBytes = 1 << 20
	// AvatarSize is the side of the stored square PNG.
	AvatarSize = 256
	// avatarMaxPixels stops a small file that decodes to a huge image.
	avatarMaxPixels = 4096 * 4096
)

var (
	ErrUnsupportedAvatar = errors.New("avatar must be a PNG, JPEG, or WebP image")
	ErrAvatarTooLarge    = errors.New("avatar image is too large")
)

var avatarIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ValidAvatarID reports whether id has the shape of a stored avatar's id, so
// a request can never name another object.
func ValidAvatarID(id string) bool {
	return avatarIDPattern.MatchString(id)
}

// NormalizeAvatar decodes an uploaded PNG, JPEG, or WebP image, crops its
// center to a square, and re-encodes it as an AvatarSize PNG. Only pixels
// survive, so metadata such as EXIF is dropped and a file that merely claims
// to be an image is rejected.
func NormalizeAvatar(data []byte) ([]byte, error) {
	if len(data) > AvatarMaxBytes {
		return nil, ErrAvatarTooLarge
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnsupportedAvatar
	}
	switch format {
	case "png", "jpeg", "webp":
	default:
		return nil, ErrUnsupportedAvatar
	}
	// Checked before decoding, which allocates every pixel.
	if config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > avatarMaxPixels {
		return nil, ErrAvatarTooLarge
	}

	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnsupportedAvatar
	}

	bounds := source.Bounds()
	side := min(bounds.Dx(), bounds.Dy())
	crop := image.Rect(0, 0, side, side).Add(image.Pt(
		bounds.Min.X+(bounds.Dx()-side)/2,
		bounds.Min.Y+(bounds.Dy()-side)/2,
	))
	avatar := image.NewRGBA(image.Rect(0, 0, AvatarSize, AvatarSize))
	draw.CatmullRom.Scale(avatar, avatar.Bounds(), source, crop, draw.Src, nil)

	var out bytes.Buffer
	if err := png.Encode(&out, avatar); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
