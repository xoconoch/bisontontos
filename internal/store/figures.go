package store

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	wasmwebp "github.com/gen2brain/webp"
	"golang.org/x/image/draw"
)

const (
	MaxFigureBytes        = 10 << 20
	MaxFigureDimension    = 1600
	MaxFiguresPerExercise = 8
	FigureURLPrefix       = "/api/figuras/"
)

var ErrFigureNotFound = errors.New("figura no encontrada")

type Figure struct {
	ID           string `json:"id"`
	Mime         string `json:"mime"`
	Width        int    `json:"ancho"`
	Height       int    `json:"alto"`
	Bytes        int    `json:"bytes"`
	OriginalName string `json:"nombre_original,omitempty"`
	CreatedAt    string `json:"creado_en"`
	FileName     string `json:"-"`
}

func (f Figure) URL() string {
	return FigureURLPrefix + f.ID
}

func (s *Store) ensureFiguresDir() error {
	if s.FiguresDir == "" {
		return errors.New("directorio de figuras no configurado")
	}
	return os.MkdirAll(s.FiguresDir, 0755)
}

func detectFigureFormat(data []byte) string {
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
		return "png"
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "jpeg"
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return "webp"
	}
	return ""
}

func imageHasAlpha(img image.Image) bool {
	if opaque, ok := img.(interface{ Opaque() bool }); ok {
		return !opaque.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a != 0xffff {
				return true
			}
		}
	}
	return false
}

func decodeFigureImage(data []byte, format string) (image.Image, error) {
	switch format {
	case "png":
		return png.Decode(bytes.NewReader(data))
	case "jpeg":
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return applyExifOrientation(img, jpegExifOrientation(data)), nil
	case "webp":
		return wasmwebp.Decode(bytes.NewReader(data), wasmwebp.Options{AutoRotate: true})
	default:
		return nil, errors.New("formato de imagen no permitido: usa JPEG, PNG o WebP")
	}
}

func resizeImageMax(img image.Image, maxDim int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return img
	}
	longest := w
	if h > longest {
		longest = h
	}
	if longest <= maxDim {
		return img
	}
	scale := float64(maxDim) / float64(longest)
	nw := int(float64(w)*scale + 0.5)
	nh := int(float64(h)*scale + 0.5)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}

func (s *Store) SaveFigure(data []byte, originalName string) (*Figure, error) {
	if len(data) == 0 {
		return nil, errors.New("la imagen está vacía")
	}
	if len(data) > MaxFigureBytes {
		return nil, errors.New("la imagen excede el tamaño máximo de 10 MB")
	}
	format := detectFigureFormat(data)
	if format == "" {
		return nil, errors.New("formato de imagen no permitido: usa JPEG, PNG o WebP")
	}
	img, err := decodeFigureImage(data, format)
	if err != nil {
		return nil, errors.New("no se pudo leer la imagen")
	}
	lossless := format == "png" || imageHasAlpha(img)
	img = resizeImageMax(img, MaxFigureDimension)
	var out bytes.Buffer
	if err := wasmwebp.Encode(&out, img, wasmwebp.Options{Quality: 82, Lossless: lossless}); err != nil {
		return nil, errors.New("no se pudo optimizar la imagen")
	}
	if out.Len() == 0 {
		return nil, errors.New("no se pudo optimizar la imagen")
	}
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	id := "fig_" + hex.EncodeToString(buf)
	fileName := id + ".webp"
	if err := s.ensureFiguresDir(); err != nil {
		return nil, err
	}
	finalPath := filepath.Join(s.FiguresDir, fileName)
	tmpPath := finalPath + ".tmp"
	if err := os.WriteFile(tmpPath, out.Bytes(), 0644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	bounds := img.Bounds()
	fig := &Figure{
		ID: id, Mime: "image/webp", Width: bounds.Dx(), Height: bounds.Dy(),
		Bytes: out.Len(), OriginalName: strings.TrimSpace(originalName),
		CreatedAt: now, FileName: fileName,
	}
	if _, err := s.DB.Exec(`INSERT INTO figures (id, file_name, mime, width, height, bytes, original_name, created_at)
		VALUES (?,?,?,?,?,?,?,?)`, fig.ID, fig.FileName, fig.Mime, fig.Width, fig.Height, fig.Bytes, fig.OriginalName, fig.CreatedAt); err != nil {
		_ = os.Remove(finalPath)
		return nil, err
	}
	return fig, nil
}

func (s *Store) GetFigure(id string) (*Figure, error) {
	var fig Figure
	err := s.reader().QueryRow(`SELECT id, file_name, mime, width, height, bytes, original_name, created_at
		FROM figures WHERE id=?`, id).Scan(&fig.ID, &fig.FileName, &fig.Mime, &fig.Width, &fig.Height, &fig.Bytes, &fig.OriginalName, &fig.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrFigureNotFound
	}
	if err != nil {
		return nil, err
	}
	return &fig, nil
}

func (s *Store) FigureFilePath(fig *Figure) string {
	return filepath.Join(s.FiguresDir, fig.FileName)
}

func (s *Store) OpenFigureFile(fig *Figure) (io.ReadSeekCloser, error) {
	return os.Open(s.FigureFilePath(fig))
}

func jpegExifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) && data[i] == 0xff {
		marker := data[i+1]
		if marker == 0xda || marker == 0xd9 {
			break
		}
		if i+4 > len(data) {
			break
		}
		size := int(data[i+2])<<8 | int(data[i+3])
		if size < 2 || i+2+size > len(data) {
			break
		}
		seg := data[i+4 : i+2+size]
		if marker == 0xe1 && len(seg) > 6 && bytes.Equal(seg[:6], []byte("Exif\x00\x00")) {
			return parseTiffOrientation(seg[6:])
		}
		i += 2 + size
	}
	return 1
}

func parseTiffOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifd := int(order.Uint32(tiff[4:8]))
	if ifd < 8 || ifd+2 > len(tiff) {
		return 1
	}
	entries := int(order.Uint16(tiff[ifd : ifd+2]))
	for i := 0; i < entries; i++ {
		entry := ifd + 2 + i*12
		if entry+12 > len(tiff) {
			break
		}
		tag := order.Uint16(tiff[entry : entry+2])
		if tag != 0x0112 {
			continue
		}
		if order.Uint16(tiff[entry+2:entry+4]) != 3 || order.Uint32(tiff[entry+4:entry+8]) < 1 {
			return 1
		}
		val := int(order.Uint16(tiff[entry+8 : entry+10]))
		if val >= 1 && val <= 8 {
			return val
		}
	}
	return 1
}

func applyExifOrientation(src image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch orientation {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			dst.Set(nx, ny, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
