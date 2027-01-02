package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	MaxPhotoBytes = 1 << 20
	maxPhotoSide  = 4096
)

type Photo struct {
	Body        []byte
	ContentType string
	extension   string
}

func ParsePhoto(body []byte) (Photo, error) {
	photo := Photo{Body: body, ContentType: "image/jpeg", extension: ".jpg"}
	size, err := jpeg.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		photo.ContentType, photo.extension = "image/png", ".png"
		size, err = png.DecodeConfig(bytes.NewReader(body))
	}
	if err != nil || len(body) > MaxPhotoBytes || !isPhotoSize(size) {
		return Photo{}, PhotoInvalid()
	}
	return photo, nil
}

func PhotoInvalid() error {
	return errs.NewCode(errs.InvalidInput, contract.PhotoInvalid,
		"a photo is a JPEG or PNG of at most 1 MiB and 4096 pixels a side")
}

func (p Photo) Key(owner uuid.UUID) string {
	sum := sha256.Sum256(p.Body)
	return "profile-photos/" + owner.String() + "/" + hex.EncodeToString(sum[:]) + p.extension
}

func isPhotoSize(size image.Config) bool {
	return min(size.Width, size.Height) > 0 && max(size.Width, size.Height) <= maxPhotoSide
}
