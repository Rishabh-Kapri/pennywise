package photo

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpright(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, jpeg.Encode(&out, image.NewRGBA(image.Rect(0, 0, 20, 10)), nil))
	plain := out.Bytes()
	require.Equal(t, plain, Upright(plain))
	require.Equal(t, []byte("not a photo"), Upright([]byte("not a photo")))

	// An EXIF block saying "turn me a quarter clockwise".
	exif := []byte("\xFF\xE1\x00\x22Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	sideways := append(append(bytes.Clone(plain[:2]), exif...), plain[2:]...)
	size, err := jpeg.DecodeConfig(bytes.NewReader(Upright(sideways)))
	require.NoError(t, err)
	require.Equal(t, 10, size.Width)
	require.Equal(t, 20, size.Height)
}

func TestPixelBudgetRejectsOversizedAndCumulativeImages(t *testing.T) {
	var budget PixelBudget
	for _, size := range []image.Config{
		{Width: 0, Height: 1},
		{Width: maxSide + 1, Height: 1},
		{Width: 4001, Height: 4000},
	} {
		require.False(t, budget.Add(size))
	}
	for range 4 {
		require.True(t, budget.Add(image.Config{Width: 4000, Height: 3000}))
	}
	require.True(t, budget.Add(image.Config{Width: 2000, Height: 1000}))
	require.False(t, budget.Add(image.Config{Width: 1, Height: 1}))
}
