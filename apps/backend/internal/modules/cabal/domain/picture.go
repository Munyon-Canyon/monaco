package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	maxPictureBytes = 1 << 20
	maxPictureSide  = 4096
)

type Picture struct {
	Body        []byte
	ContentType string
	extension   string
}

func ParsePicture(body []byte) (Picture, error) {
	picture := Picture{Body: body, ContentType: "image/jpeg", extension: ".jpg"}
	size, err := jpeg.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		picture.ContentType, picture.extension = "image/png", ".png"
		size, err = png.DecodeConfig(bytes.NewReader(body))
	}
	if err != nil || len(body) > maxPictureBytes || !isPictureSize(size) {
		return Picture{}, PictureInvalid()
	}
	return picture, nil
}

func PictureInvalid() error {
	return errs.NewCode(errs.InvalidInput, contract.PhotoInvalid,
		"a picture is a JPEG or PNG of at most 1 MiB and 4096 pixels a side")
}

func (p Picture) Key(owner uuid.UUID) string {
	sum := sha256.Sum256(p.Body)
	return "cabal-pictures/" + owner.String() + "/" + hex.EncodeToString(sum[:]) + p.extension
}

func isPictureSize(size image.Config) bool {
	return min(size.Width, size.Height) > 0 && max(size.Width, size.Height) <= maxPictureSide
}
