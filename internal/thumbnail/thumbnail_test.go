package thumbnail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestGenerate(t *testing.T) {
	input := encodePNG(t, 512, 256)
	result, err := Generate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Width != 256 || result.Height != 128 || result.SourceWidth != 512 || result.SourceHeight != 256 || result.SourceMIME != "image/png" || result.MIME != MIME || result.Generator != GeneratorVersion {
		t.Fatalf("result = %+v", result)
	}
	decoded, err := png.Decode(bytes.NewReader(result.Bytes))
	if err != nil || decoded.Bounds().Dx() != 256 || decoded.Bounds().Dy() != 128 {
		t.Fatalf("decode output = %v, %v", decoded.Bounds(), err)
	}

	result, err = Generate(context.Background(), encodePNG(t, 32, 16))
	if err != nil || result.Width != 32 || result.Height != 16 {
		t.Fatalf("no upscale = %+v, %v", result, err)
	}
}

func TestGenerateSupportedSources(t *testing.T) {
	webpInput, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA=")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		mime string
		data []byte
	}{
		{name: "JPEG", mime: "image/jpeg", data: encodeJPEG(t, 32, 16)},
		{name: "GIF", mime: "image/gif", data: encodeGIF(t, 32, 16, 2, nil)},
		{name: "WebP", mime: "image/webp", data: webpInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Generate(context.Background(), test.data)
			if err != nil {
				t.Fatal(err)
			}
			if result.SourceMIME != test.mime || result.MIME != MIME || len(result.Bytes) > MaxOutputBytes {
				t.Fatalf("result = %+v", result)
			}
			if _, err := png.Decode(bytes.NewReader(result.Bytes)); err != nil {
				t.Fatalf("output is not PNG: %v", err)
			}
		})
	}
}

func TestGenerateStripsMetadata(t *testing.T) {
	input := addPNGChunk(t, encodePNG(t, 8, 8), "tEXt", []byte("secret\x00value"))
	result, err := Generate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range pngChunkTypes(t, result.Bytes) {
		if kind != "IHDR" && kind != "IDAT" && kind != "IEND" {
			t.Fatalf("output contains metadata chunk %q", kind)
		}
	}
}

func TestGenerateRejectsTrailingJunkAndPolyglots(t *testing.T) {
	webpInput, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA=")
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string][]byte{
		"PNG":  encodePNG(t, 2, 2),
		"JPEG": encodeJPEG(t, 2, 2),
		"GIF":  encodeGIF(t, 2, 2, 1, nil),
		"WebP": webpInput,
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			input := append(append([]byte(nil), source...), []byte("junk")...)
			if _, err := Generate(context.Background(), input); !errors.Is(err, ErrUnsupported) {
				t.Fatalf("trailing junk = %v", err)
			}
		})
	}
	polyglot := append(append([]byte(nil), sources["PNG"]...), sources["JPEG"]...)
	if _, err := Generate(context.Background(), polyglot); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("polyglot = %v", err)
	}
	mismatch := append([]byte(nil), sources["JPEG"]...)
	copy(mismatch, pngMagic)
	if _, err := Generate(context.Background(), mismatch); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("magic mismatch = %v", err)
	}
}

func TestGenerateRejectsLimitsAndAnimation(t *testing.T) {
	apng := addPNGChunk(t, encodePNG(t, 1, 1), "acTL", make([]byte, 8))
	if _, err := Generate(context.Background(), apng); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("APNG = %v", err)
	}

	oversized := encodePNG(t, 1, 1)
	binary.BigEndian.PutUint32(oversized[16:20], MaxSourceDimension+1)
	crc := crc32.ChecksumIEEE(oversized[12:29])
	binary.BigEndian.PutUint32(oversized[29:33], crc)
	if _, err := Generate(context.Background(), oversized); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("oversized dimensions = %v", err)
	}

	tooManyFrames := encodeGIF(t, 1, 1, maxGIFFrames+1, nil)
	if _, err := Generate(context.Background(), tooManyFrames); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GIF frame limit = %v", err)
	}
	tooLong := encodeGIF(t, 1, 1, 1, []int{maxGIFDuration + 1})
	if _, err := Generate(context.Background(), tooLong); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GIF duration limit = %v", err)
	}
	if _, err := Generate(context.Background(), largeAggregateGIF(t)); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GIF aggregate limit = %v", err)
	}

	animatedWebP := []byte("RIFF\x16\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x00")
	if _, err := Generate(context.Background(), animatedWebP); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("animated WebP = %v", err)
	}
}

func TestGenerateCancellationAndOutputBudget(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Generate(ctx, encodePNG(t, 1, 1)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}

	var output bytes.Buffer
	writer := &limitedWriter{ctx: context.Background(), writer: &output, remaining: 1}
	if _, err := writer.Write([]byte("xx")); !errors.Is(err, ErrUnsupported) || output.Len() != 0 {
		t.Fatalf("output budget = %d, %v", output.Len(), err)
	}
}

func testImage(width, height int) *image.NRGBA {
	value := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value.Set(x, y, color.NRGBA{R: byte(x), G: byte(y), B: 127, A: 255})
		}
	}
	return value
}

func encodePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var output bytes.Buffer
	if err := png.Encode(&output, testImage(width, height)); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func encodeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	var output bytes.Buffer
	if err := jpeg.Encode(&output, testImage(width, height), nil); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func encodeGIF(t *testing.T, width, height, frames int, delays []int) []byte {
	t.Helper()
	palette := color.Palette{color.Black, color.White}
	images := make([]*image.Paletted, frames)
	for i := range images {
		images[i] = image.NewPaletted(image.Rect(0, 0, width, height), palette)
		images[i].SetColorIndex(0, 0, uint8(i%2))
	}
	if delays == nil {
		delays = make([]int, frames)
	}
	var output bytes.Buffer
	if err := gif.EncodeAll(&output, &gif.GIF{Image: images, Delay: delays, Config: image.Config{ColorModel: palette, Width: width, Height: height}}); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func largeAggregateGIF(t *testing.T) []byte {
	t.Helper()
	input := encodeGIF(t, 1, 1, 1, nil)
	descriptor := bytes.IndexByte(input, 0x2c)
	if descriptor < 0 {
		t.Fatal("GIF descriptor missing")
	}
	const dimension = 6000
	binary.LittleEndian.PutUint16(input[6:8], dimension)
	binary.LittleEndian.PutUint16(input[8:10], dimension)
	binary.LittleEndian.PutUint16(input[descriptor+5:descriptor+7], dimension)
	binary.LittleEndian.PutUint16(input[descriptor+7:descriptor+9], dimension)
	frame := append([]byte(nil), input[descriptor:len(input)-1]...)
	return append(append(input[:len(input)-1], frame...), 0x3b)
}

func addPNGChunk(t *testing.T, input []byte, kind string, data []byte) []byte {
	t.Helper()
	if len(kind) != 4 || len(input) < 12 {
		t.Fatal("invalid PNG test chunk")
	}
	output := append([]byte(nil), input[:len(input)-12]...)
	header := make([]byte, 8)
	binary.BigEndian.PutUint32(header, uint32(len(data)))
	copy(header[4:], kind)
	output = append(output, header...)
	output = append(output, data...)
	checksumInput := append([]byte(kind), data...)
	checksum := make([]byte, 4)
	binary.BigEndian.PutUint32(checksum, crc32.ChecksumIEEE(checksumInput))
	output = append(output, checksum...)
	return append(output, input[len(input)-12:]...)
}

func pngChunkTypes(t *testing.T, input []byte) []string {
	t.Helper()
	var result []string
	for position := len(pngMagic); position+12 <= len(input); {
		length := int(binary.BigEndian.Uint32(input[position : position+4]))
		result = append(result, string(input[position+4:position+8]))
		position += 12 + length
		if result[len(result)-1] == "IEND" {
			return result
		}
	}
	t.Fatal("invalid output PNG")
	return nil
}
