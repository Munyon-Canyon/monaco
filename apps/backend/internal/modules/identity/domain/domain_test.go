package domain_test

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func TestADisplayNameIsSpacedPlainlyAndNeverBlankHiddenOrTooLong(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]domain.DisplayName{
		" Ana María ": "Ana María", "王": "王", "J.R. 🚀": "J.R. 🚀", strings.Repeat("é", 32): domain.DisplayName(strings.Repeat("é", 32)),
		"": "", "!!!": "", strings.Repeat("a", 33): "", "山田\u3000太郎": "山田 太郎", "Ana\u00a0 M": "Ana M", "a\x00b": "", "a\u202eb": "", "a\u200bb": "", "\u3164": "", "a\xff": "",
	} {
		got, err := domain.ParseDisplayName(raw)
		if got != want || (want == "") != (errs.CodeOf(err) == contract.DisplayNameInvalid) {
			t.Errorf("%q became %q, %v", raw, got, err)
		}
	}
}

func TestAPhotoIsStoredUnderItsRealType(t *testing.T) {
	t.Parallel()
	pixel := image.NewGray(image.Rect(0, 0, 1, 1))
	var asJPEG, asPNG bytes.Buffer
	if err := errors.Join(jpeg.Encode(&asJPEG, pixel, nil), png.Encode(&asPNG, pixel)); err != nil {
		t.Fatal(err)
	}
	for extension, body := range map[string][]byte{"jpeg": asJPEG.Bytes(), "png": asPNG.Bytes()} {
		photo, err := domain.ParsePhoto(body)
		if err != nil || photo.ContentType != "image/"+extension {
			t.Errorf("%s: %q, %v", extension, photo.ContentType, err)
		}
	}
}

func TestAPhotoThatWouldDecodeToHugeMemoryIsRefused(t *testing.T) {
	t.Parallel()
	var bomb bytes.Buffer
	if err := png.Encode(&bomb, image.NewGray(image.Rect(0, 0, 4097, 1))); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.ParsePhoto(bomb.Bytes()); errs.CodeOf(err) != contract.PhotoInvalid {
		t.Fatalf("accepted: %v", err)
	}
}
