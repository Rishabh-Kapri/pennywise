package receipt

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/photo"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// photo is a JPEG that is dark in its top left corner, with an EXIF note.
func shot(t *testing.T, w, h, orientation int, order binary.AppendByteOrder) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{255, 255, 255, 255}
			if x < w/2 && y < h/2 {
				c = color.RGBA{0, 0, 0, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var out bytes.Buffer
	require.NoError(t, jpeg.Encode(&out, img, nil))
	mark := "II"
	if order.String() == "BigEndian" {
		mark = "MM"
	}
	tiff := order.AppendUint16([]byte(mark), 42)
	tiff = order.AppendUint32(tiff, 8)
	tiff = order.AppendUint16(tiff, 1)
	tiff = order.AppendUint16(tiff, 0x0112)
	tiff = order.AppendUint16(tiff, 3)
	tiff = order.AppendUint32(tiff, 1)
	tiff = order.AppendUint16(tiff, uint16(orientation))
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)
	exif := append([]byte("Exif\x00\x00"), tiff...)
	head := binary.BigEndian.AppendUint16([]byte{0xFF, 0xD8, 0xFF, 0xE1}, uint16(len(exif)+2))
	return append(append(head, exif...), out.Bytes()[2:]...)
}

func TestPagesTurnsPhotosUpright(t *testing.T) {
	// where the dark corner must end up: right?, bottom?
	want := map[int][2]bool{1: {false, false}, 2: {true, false}, 3: {true, true}, 4: {false, true},
		5: {false, false}, 6: {true, false}, 7: {true, true}, 8: {false, true}}
	for orientation, corner := range want {
		for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
			pages, err := Renderer{}.Pages(context.Background(), [][]byte{shot(t, 80, 40, orientation, order)})
			require.NoError(t, err)
			img, err := jpeg.Decode(bytes.NewReader(pages[0]))
			require.NoError(t, err)
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			require.Equal(t, orientation >= 5, h > w, "orientation %d", orientation)
			for _, right := range []bool{false, true} {
				for _, bottom := range []bool{false, true} {
					x, y := w/4, h/4
					if right {
						x = w * 3 / 4
					}
					if bottom {
						y = h * 3 / 4
					}
					r, _, _, _ := img.At(x, y).RGBA()
					require.Equal(t, corner == [2]bool{right, bottom}, r < 0x8000, "orientation %d right %v bottom %v", orientation, right, bottom)
				}
			}
		}
	}
}

func TestPagesShrinksAndRefuses(t *testing.T) {
	pages, err := Renderer{}.Pages(context.Background(), [][]byte{shot(t, 3000, 2000, 1, binary.LittleEndian)})
	require.NoError(t, err)
	size, err := jpeg.DecodeConfig(bytes.NewReader(pages[0]))
	require.NoError(t, err)
	require.LessOrEqual(t, size.Width*size.Height, maxPixels)
	require.InDelta(t, 1.5, float64(size.Width)/float64(size.Height), 0.01)

	small := shot(t, 8, 8, 1, binary.LittleEndian)
	_, err = Renderer{}.Pages(context.Background(), [][]byte{small, small, small, small, small, small, small, small, small})
	require.ErrorContains(t, err, "at most 8")
	_, err = Renderer{}.Pages(context.Background(), [][]byte{[]byte("\x00\x00\x00\x18ftypheic")})
	require.ErrorContains(t, err, "JPEG, PNG or PDF")
	// Notes that point outside the file don't matter.
	broken := bytes.Clone(small)
	copy(broken[16:], []byte{0xFF, 0xFF, 0xFF, 0xFF})
	require.Equal(t, 1, photo.Orientation(broken))
}

type fakeLLM struct {
	llm.LLM
	answer string
	stop   model.StopReason
	got    model.ChatRequest
}

func (f *fakeLLM) Chat(_ context.Context, req model.ChatRequest, _ *string) (*model.ChatResponse, error) {
	f.got = req
	return &model.ChatResponse{StopReason: f.stop, Message: model.AgentMessage{Content: []model.ContentBlock{{Type: "text", Text: f.answer}}}}, nil
}

func with(f *fakeLLM) *adapter {
	return &adapter{Config{Client: f, Provider: "ollama", Model: "m", CallTimeout: time.Minute}}
}

func TestReadReceipt(t *testing.T) {
	f := &fakeLLM{answer: `{"shop":"Big\n Shop","date":"14/12/2026","items":[{"text":"MILK 1L","amount":72}],"extras":[{"text":"Coupon","amount":-2}],"total":70}`}
	r, err := with(f).ReadReceipt(context.Background(), [][]byte{{1}, {2}})
	require.NoError(t, err)
	require.Equal(t, model.Receipt{Shop: "Big Shop", Total: 70, Items: []model.ReceiptItem{{Name: "MILK 1L", Amount: 72}},
		Extras: []model.ReceiptExtra{{Name: "Coupon", Amount: -2}}}, r)
	require.Len(t, f.got.Messages[0].Images, 2)
	require.NotZero(t, f.got.ContextWindow)

	f.stop = model.StopReasonMaxTokens
	_, err = with(f).ReadReceipt(context.Background(), [][]byte{{1}})
	require.Error(t, err)
}

func TestSortReceiptLeavesOutWhatItCannotPlace(t *testing.T) {
	food, home := uuid.New(), uuid.New()
	categories := []model.CategorySimplified{{ID: food, Name: "Food"}, {ID: home, Name: "Home"}}
	r := model.Receipt{Items: []model.ReceiptItem{{Name: "milk"}, {Name: "pan"}, {Name: "gift card"}, {Name: "skipped"}, {Name: "odd"}}}
	f := &fakeLLM{answer: `{"items":[{"item":2,"category":2},{"item":1,"category":1},{"item":3,"category":0},{"item":5,"category":9},{"item":77,"category":1}]}`}
	got, err := with(f).SortReceipt(context.Background(), r, categories, []string{"frying pan"})
	require.NoError(t, err)
	require.Equal(t, food, *got.Items[0].CategoryID)
	require.Equal(t, home, *got.Items[1].CategoryID)
	for _, it := range got.Items[2:] {
		require.Nil(t, it.CategoryID, it.Name)
	}
	require.Contains(t, f.got.Messages[1].Content[0].Text, "Names used before:\n- frying pan\n")
	require.Nil(t, r.Items[0].CategoryID, "the caller's items are untouched")
}

func TestLongPDFRejectedBeforeRendering(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts in place of Poppler")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("RENDER_STARTED", filepath.Join(dir, "rendered"))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pdfinfo"), []byte("#!/bin/sh\necho 'Pages: 9'\n"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pdftoppm"), []byte("#!/bin/sh\n: > \"$RENDER_STARTED\"\n"), 0700))
	_, err := (Renderer{}).Pages(t.Context(), [][]byte{[]byte("%PDF-1.4")})
	require.ErrorContains(t, err, "at most 8 pages")
	require.NoFileExists(t, os.Getenv("RENDER_STARTED"))
}
