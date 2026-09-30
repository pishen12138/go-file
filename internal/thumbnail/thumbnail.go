// Package thumbnail produces bounded, metadata-free image derivatives.
package thumbnail

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"

	"golang.org/x/image/webp"
)

const (
	GeneratorVersion   = 1
	MIME               = "image/png"
	MaxDimension       = 256
	MaxSourceDimension = 65_535
	MaxPixels          = 40_000_000
	MaxInputBytes      = 256 << 20
	MaxOutputBytes     = 4 << 20

	maxGIFFrames        = 128
	maxGIFDecodedPixels = 64 << 20
	maxGIFDuration      = 10 * 60 * 100 // hundredths of a second
	maxContainerBlocks  = 1 << 20
)

var ErrUnsupported = errors.New("thumbnail: unsupported or invalid image")

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

type Result struct {
	Bytes        []byte
	SourceWidth  int
	SourceHeight int
	SourceMIME   string
	Width        int
	Height       int
	MIME         string
	Generator    int
}

// Generate accepts one complete JPEG, PNG, GIF, or static WebP image and
// returns an aspect-fit PNG thumbnail. Re-encoding strips source metadata.
func Generate(ctx context.Context, input []byte) (Result, error) {
	if ctx == nil {
		return Result{}, context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if len(input) == 0 || len(input) > MaxInputBytes {
		return Result{}, ErrUnsupported
	}

	sourceMIME, err := validateSource(ctx, input)
	if err != nil {
		return Result{}, err
	}
	config, err := decodeConfig(ctx, sourceMIME, input)
	if err != nil || !validDimensions(config.Width, config.Height) {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		return Result{}, ErrUnsupported
	}

	imageValue, err := decodeImage(ctx, sourceMIME, input, config)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		return Result{}, ErrUnsupported
	}
	if bounds := imageValue.Bounds(); bounds.Dx() != config.Width || bounds.Dy() != config.Height {
		return Result{}, ErrUnsupported
	}

	width, height := fit(config.Width, config.Height)
	output := image.NewNRGBA(image.Rect(0, 0, width, height))
	bounds := imageValue.Bounds()
	for y := 0; y < height; y++ {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		sourceY := bounds.Min.Y + y*bounds.Dy()/height
		for x := 0; x < width; x++ {
			sourceX := bounds.Min.X + x*bounds.Dx()/width
			output.Set(x, y, imageValue.At(sourceX, sourceY))
		}
	}

	var encoded bytes.Buffer
	limited := &limitedWriter{ctx: ctx, writer: &encoded, remaining: MaxOutputBytes}
	if err := png.Encode(limited, output); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		return Result{}, ErrUnsupported
	}
	return Result{
		Bytes: encoded.Bytes(), SourceWidth: config.Width, SourceHeight: config.Height,
		SourceMIME: sourceMIME, Width: width, Height: height, MIME: MIME, Generator: GeneratorVersion,
	}, nil
}

func validateSource(ctx context.Context, input []byte) (string, error) {
	switch {
	case len(input) >= len(pngMagic) && bytes.Equal(input[:len(pngMagic)], pngMagic):
		return "image/png", validatePNG(ctx, input)
	case len(input) >= 3 && input[0] == 0xff && input[1] == 0xd8 && input[2] == 0xff:
		return "image/jpeg", validateJPEG(ctx, input)
	case len(input) >= 6 && (string(input[:6]) == "GIF87a" || string(input[:6]) == "GIF89a"):
		return "image/gif", validateGIF(ctx, input)
	case len(input) >= 12 && string(input[:4]) == "RIFF" && string(input[8:12]) == "WEBP":
		return "image/webp", validateWebP(ctx, input)
	default:
		return "", ErrUnsupported
	}
}

func validatePNG(ctx context.Context, input []byte) error {
	position := len(pngMagic)
	for blocks := 0; blocks < maxContainerBlocks; blocks++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if position+12 > len(input) {
			return ErrUnsupported
		}
		length := uint64(binary.BigEndian.Uint32(input[position : position+4]))
		end := uint64(position) + 12 + length
		if end > uint64(len(input)) {
			return ErrUnsupported
		}
		kind := string(input[position+4 : position+8])
		if kind == "acTL" || kind == "fcTL" || kind == "fdAT" {
			return ErrUnsupported
		}
		position = int(end)
		if kind == "IEND" {
			if length == 0 && position == len(input) {
				return nil
			}
			return ErrUnsupported
		}
	}
	return ErrUnsupported
}

func validateJPEG(ctx context.Context, input []byte) error {
	position := 2
	marker := byte(0)
	nextContextCheck := 0
	for blocks := 0; blocks < maxContainerBlocks; blocks++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if marker == 0 {
			if position >= len(input) || input[position] != 0xff {
				return ErrUnsupported
			}
			for position < len(input) && input[position] == 0xff {
				position++
			}
			if position == len(input) {
				return ErrUnsupported
			}
			marker = input[position]
			position++
		}
		if marker == 0xd9 {
			if position == len(input) {
				return nil
			}
			return ErrUnsupported
		}
		if marker == 0x00 || marker == 0xd8 || marker >= 0xd0 && marker <= 0xd7 {
			return ErrUnsupported
		}
		if marker == 0x01 {
			marker = 0
			continue
		}
		if position+2 > len(input) {
			return ErrUnsupported
		}
		length := int(binary.BigEndian.Uint16(input[position : position+2]))
		if length < 2 || position+length > len(input) {
			return ErrUnsupported
		}
		position += length
		if marker != 0xda {
			marker = 0
			continue
		}

		marker = 0
		for position < len(input) {
			if position >= nextContextCheck {
				if err := ctx.Err(); err != nil {
					return err
				}
				nextContextCheck = position + 64<<10
			}
			if input[position] != 0xff {
				position++
				continue
			}
			for position < len(input) && input[position] == 0xff {
				position++
			}
			if position == len(input) {
				return ErrUnsupported
			}
			marker = input[position]
			position++
			if marker == 0x00 || marker >= 0xd0 && marker <= 0xd7 {
				marker = 0
				continue
			}
			break
		}
		if marker == 0 {
			return ErrUnsupported
		}
	}
	return ErrUnsupported
}

func validateGIF(ctx context.Context, input []byte) error {
	if len(input) < 14 {
		return ErrUnsupported
	}
	width := int(binary.LittleEndian.Uint16(input[6:8]))
	height := int(binary.LittleEndian.Uint16(input[8:10]))
	if !validDimensions(width, height) {
		return ErrUnsupported
	}
	position := 13
	if input[10]&0x80 != 0 {
		position += 3 << ((input[10] & 7) + 1)
	}
	frames, decodedPixels, duration, delay, blocks := 0, uint64(0), 0, 0, 0
	for position < len(input) && blocks < maxContainerBlocks {
		blocks++
		if err := ctx.Err(); err != nil {
			return err
		}
		switch input[position] {
		case 0x3b:
			if frames > 0 && position+1 == len(input) {
				return nil
			}
			return ErrUnsupported
		case 0x21:
			if position+2 > len(input) {
				return ErrUnsupported
			}
			label := input[position+1]
			position += 2
			if label == 0xf9 {
				if position+6 > len(input) || input[position] != 4 || input[position+5] != 0 {
					return ErrUnsupported
				}
				delay = int(binary.LittleEndian.Uint16(input[position+2 : position+4]))
				position += 6
				continue
			}
			var ok bool
			position, blocks, ok = skipGIFBlocks(ctx, input, position, blocks)
			if !ok {
				if err := ctx.Err(); err != nil {
					return err
				}
				return ErrUnsupported
			}
		case 0x2c:
			if position+10 > len(input) {
				return ErrUnsupported
			}
			frameWidth := int(binary.LittleEndian.Uint16(input[position+5 : position+7]))
			frameHeight := int(binary.LittleEndian.Uint16(input[position+7 : position+9]))
			if frameWidth == 0 || frameHeight == 0 {
				return ErrUnsupported
			}
			decodedPixels += uint64(frameWidth) * uint64(frameHeight)
			frames++
			duration += delay
			delay = 0
			if frames > maxGIFFrames || decodedPixels > maxGIFDecodedPixels || duration > maxGIFDuration {
				return ErrUnsupported
			}
			packed := input[position+9]
			position += 10
			if packed&0x80 != 0 {
				position += 3 << ((packed & 7) + 1)
			}
			if position >= len(input) {
				return ErrUnsupported
			}
			position++ // LZW minimum code size.
			var ok bool
			position, blocks, ok = skipGIFBlocks(ctx, input, position, blocks)
			if !ok {
				if err := ctx.Err(); err != nil {
					return err
				}
				return ErrUnsupported
			}
		default:
			return ErrUnsupported
		}
	}
	return ErrUnsupported
}

func skipGIFBlocks(ctx context.Context, input []byte, position, blocks int) (int, int, bool) {
	for position < len(input) && blocks < maxContainerBlocks {
		blocks++
		if err := ctx.Err(); err != nil {
			return position, blocks, false
		}
		length := int(input[position])
		position++
		if length == 0 {
			return position, blocks, true
		}
		if position+length > len(input) {
			return position, blocks, false
		}
		position += length
	}
	return position, blocks, false
}

func validateWebP(ctx context.Context, input []byte) error {
	if len(input) < 20 || uint64(binary.LittleEndian.Uint32(input[4:8]))+8 != uint64(len(input)) {
		return ErrUnsupported
	}
	position, stage, flags := 12, 0, byte(0)
	canvasWidth, canvasHeight, imageWidth, imageHeight := 0, 0, 0, 0
	hasAlpha := false
	seenVP8X, seenImage, seenICCP, seenAlpha, seenEXIF, seenXMP := false, false, false, false, false, false
	for blocks := 0; position < len(input) && blocks < maxContainerBlocks; blocks++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if position+8 > len(input) {
			return ErrUnsupported
		}
		kind := string(input[position : position+4])
		length := uint64(binary.LittleEndian.Uint32(input[position+4 : position+8]))
		dataStart := position + 8
		dataEnd := uint64(dataStart) + length
		end := dataEnd + length%2
		if end > uint64(len(input)) || length%2 == 1 && input[dataEnd] != 0 {
			return ErrUnsupported
		}
		data := input[dataStart:int(dataEnd)]
		switch kind {
		case "VP8X":
			if position != 12 || seenVP8X || length != 10 || data[0]&0xc3 != 0 || data[0]&0x02 != 0 || data[1] != 0 || data[2] != 0 || data[3] != 0 {
				return ErrUnsupported
			}
			flags, seenVP8X = data[0], true
			canvasWidth = 1 + int(data[4]) + int(data[5])<<8 + int(data[6])<<16
			canvasHeight = 1 + int(data[7]) + int(data[8])<<8 + int(data[9])<<16
			if !validDimensions(canvasWidth, canvasHeight) {
				return ErrUnsupported
			}
		case "ICCP":
			if !seenVP8X || seenICCP || seenImage || length == 0 {
				return ErrUnsupported
			}
			seenICCP = true
		case "ALPH":
			if !seenVP8X || seenAlpha || seenImage || length == 0 {
				return ErrUnsupported
			}
			seenAlpha = true
		case "VP8 ", "VP8L":
			if seenImage || length == 0 || kind == "VP8L" && seenAlpha {
				return ErrUnsupported
			}
			if kind == "VP8 " {
				if len(data) < 10 || data[0]&1 != 0 || !bytes.Equal(data[3:6], []byte{0x9d, 0x01, 0x2a}) {
					return ErrUnsupported
				}
				imageWidth = int(binary.LittleEndian.Uint16(data[6:8]) & 0x3fff)
				imageHeight = int(binary.LittleEndian.Uint16(data[8:10]) & 0x3fff)
				hasAlpha = seenAlpha
			} else {
				if len(data) < 5 || data[0] != 0x2f {
					return ErrUnsupported
				}
				header := binary.LittleEndian.Uint32(data[1:5])
				if header>>29 != 0 {
					return ErrUnsupported
				}
				imageWidth = int(header&0x3fff) + 1
				imageHeight = int(header>>14&0x3fff) + 1
				hasAlpha = header&1<<28 != 0
			}
			if !validDimensions(imageWidth, imageHeight) || seenVP8X && (imageWidth != canvasWidth || imageHeight != canvasHeight) {
				return ErrUnsupported
			}
			seenImage, stage = true, 1
		case "EXIF":
			if !seenVP8X || !seenImage || seenEXIF || seenXMP || length == 0 {
				return ErrUnsupported
			}
			seenEXIF, stage = true, 2
		case "XMP ":
			if !seenVP8X || !seenImage || seenXMP || length == 0 {
				return ErrUnsupported
			}
			seenXMP, stage = true, 2
		case "ANIM", "ANMF":
			return ErrUnsupported
		default:
			return ErrUnsupported
		}
		if stage == 2 && (kind == "ICCP" || kind == "ALPH" || kind == "VP8 " || kind == "VP8L") {
			return ErrUnsupported
		}
		position = int(end)
	}
	if position != len(input) || !seenImage {
		return ErrUnsupported
	}
	if !seenVP8X && (seenICCP || seenAlpha || seenEXIF || seenXMP) {
		return ErrUnsupported
	}
	if seenVP8X && ((flags&0x20 != 0) != seenICCP || (flags&0x10 != 0) != hasAlpha || (flags&0x08 != 0) != seenEXIF || (flags&0x04 != 0) != seenXMP) {
		return ErrUnsupported
	}
	return nil
}

func decodeConfig(ctx context.Context, sourceMIME string, input []byte) (image.Config, error) {
	reader := &contextReader{ctx: ctx, reader: bytes.NewReader(input)}
	switch sourceMIME {
	case "image/png":
		return png.DecodeConfig(reader)
	case "image/jpeg":
		return jpeg.DecodeConfig(reader)
	case "image/gif":
		return gif.DecodeConfig(reader)
	case "image/webp":
		return webp.DecodeConfig(reader)
	default:
		return image.Config{}, ErrUnsupported
	}
}

func decodeImage(ctx context.Context, sourceMIME string, input []byte, config image.Config) (image.Image, error) {
	reader := &contextReader{ctx: ctx, reader: bytes.NewReader(input)}
	switch sourceMIME {
	case "image/png":
		return png.Decode(reader)
	case "image/jpeg":
		return jpeg.Decode(reader)
	case "image/webp":
		return webp.Decode(reader)
	case "image/gif":
		animation, err := gif.DecodeAll(reader)
		if err != nil || len(animation.Image) == 0 {
			return nil, err
		}
		canvas := image.NewNRGBA(image.Rect(0, 0, config.Width, config.Height))
		if palette, ok := animation.Config.ColorModel.(color.Palette); ok && int(animation.BackgroundIndex) < len(palette) {
			draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: palette[animation.BackgroundIndex]}, image.Point{}, draw.Src)
		}
		draw.Draw(canvas, animation.Image[0].Bounds(), animation.Image[0], animation.Image[0].Bounds().Min, draw.Src)
		return canvas, nil
	default:
		return nil, ErrUnsupported
	}
}

func validDimensions(width, height int) bool {
	return width > 0 && height > 0 && width <= MaxSourceDimension && height <= MaxSourceDimension && int64(width) <= MaxPixels/int64(height)
}

func fit(width, height int) (int, int) {
	if width <= MaxDimension && height <= MaxDimension {
		return width, height
	}
	if width >= height {
		return MaxDimension, max(1, height*MaxDimension/width)
	}
	return max(1, width*MaxDimension/height), MaxDimension
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (reader *contextReader) Read(buffer []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.reader.Read(buffer)
}

type limitedWriter struct {
	ctx       context.Context
	writer    *bytes.Buffer
	remaining int
}

func (writer *limitedWriter) Write(value []byte) (int, error) {
	if err := writer.ctx.Err(); err != nil {
		return 0, err
	}
	if len(value) > writer.remaining {
		return 0, ErrUnsupported
	}
	written, err := writer.writer.Write(value)
	writer.remaining -= written
	return written, err
}
