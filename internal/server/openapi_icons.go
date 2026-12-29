package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/library"
)

const (
	maxIconRequest = 3 << 20
	maxIconFile    = 2 << 20
	maxIconDim     = 2048
	maxIconPixels  = 4194304
	maxIconEdge    = 512
)

type iconResult struct {
	IconID    string `json:"iconID"`
	Path      string `json:"path"`
	MediaType string `json:"mediaType"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

func (h *host) uploadOpenAPIIcon(c *gin.Context) {
	info := c.MustGet("apiToken").(*tokenInfo)
	ct := c.GetHeader("Content-Type")
	h.api.execute(c, scopeIconUpload, "icon", maxIconRequest, true, func(raw []byte) ([32]byte, func() apiOutcome, *apiProblem) {
		form, p := parseMultipartForm(raw, ct, maxIconFile, map[string]bool{"file": true})
		if p != nil {
			return [32]byte{}, nil, p
		}
		if len(form.fileData) == 0 || len(form.fields) != 0 {
			return [32]byte{}, nil, problem(400, "INVALID_REQUEST")
		}
		ext := strings.ToLower(filepath.Ext(form.fileName))
		declared, _, err := mime.ParseMediaType(form.fileMIME)
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" || err != nil {
			return [32]byte{}, nil, problem(415, "UNSUPPORTED_MEDIA")
		}
		wantMIME := "image/jpeg"
		if ext == ".png" {
			wantMIME = "image/png"
		}
		if declared != wantMIME {
			return [32]byte{}, nil, problem(415, "UNSUPPORTED_MEDIA")
		}
		fp := canonicalFingerprint(form.fields, form.fileName, form.digest, int64(len(form.fileData)))
		return fp, func() apiOutcome {
			encoded, w, ht, p := transcodeIcon(form.fileData, wantMIME, declared)
			if p != nil {
				return apiOutcome{p: p}
			}
			return h.storeIcon(info.PrincipalID, encoded, w, ht)
		}, nil
	})
}

const adminIconOwner = "00000000-0000-0000-0000-000000000000"

func (h *host) uploadAdminIcon(c *gin.Context) {
	select {
	case h.uploading <- struct{}{}:
		defer func() { <-h.uploading }()
	default:
		fail(c, 429, "busy", "")
		return
	}
	mimeType := c.GetHeader("Content-Type")
	if mimeType != "image/png" && mimeType != "image/jpeg" {
		fail(c, 415, "invalidIcon", "")
		return
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		fail(c, 413, "invalidIcon", "")
		return
	}
	encoded, width, height, problem := transcodeIcon(raw, mimeType, mimeType)
	if problem != nil {
		fail(c, 422, "invalidIcon", "")
		return
	}
	out := h.storeIcon(adminIconOwner, encoded, width, height)
	if out.p != nil {
		fail(c, 503, "storage", "")
		return
	}
	c.Data(out.status, "application/json", out.body)
}

// Called with the host lock held by the caller when resolving a selection.
func (h *host) validIconID(id string) bool {
	if id == "" {
		return true
	}
	if !querySlug.MatchString(id) {
		return false
	}
	file, err := os.Stat(filepath.Join(h.store.Root, "icons", id+".png"))
	return err == nil && file.Mode().IsRegular()
}

func (h *host) storeIcon(owner string, encoded []byte, w, ht int) apiOutcome {
	h.Lock()
	defer h.Unlock()
	return h.storeIconLocked(owner, encoded, w, ht)
}
func (h *host) storeIconLocked(owner string, encoded []byte, w, ht int) apiOutcome {
	digest := sha256.Sum256(encoded)
	now := time.Now().Unix()
	existing, err := h.api.db.findIcon(owner, digest)
	if err != nil {
		return apiOutcome{p: problem(503, "UNAVAILABLE")}
	}
	if existing.ID != "" {
		if err := h.api.db.touchIcon(owner, existing.ID, now); err != nil {
			return apiOutcome{p: problem(503, "UNAVAILABLE")}
		}
		out := iconResult{existing.ID, "/icons/" + existing.ID + ".png", "image/png", existing.Width, existing.Height}
		return apiOutcome{status: 201, body: mustJSON(out), resource: existing.ID}
	}
	id, err := library.NewID()
	if err != nil {
		return apiOutcome{p: problem(503, "UNAVAILABLE")}
	}
	dir := filepath.Join(h.store.Root, "icons")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return apiOutcome{p: problem(503, "UNAVAILABLE")}
	}
	tmp, err := os.CreateTemp(dir, ".icon-")
	if err != nil {
		return apiOutcome{p: problem(503, "UNAVAILABLE")}
	}
	tmpName := tmp.Name()
	_, err = tmp.Write(encoded)
	closeErr := tmp.Close()
	if err != nil || closeErr != nil {
		os.Remove(tmpName)
		return apiOutcome{p: problem(503, "UNAVAILABLE")}
	}
	dest := filepath.Join(dir, id+".png")
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return apiOutcome{p: problem(503, "UNAVAILABLE")}
	}
	rec := iconRecord{ID: id, PrincipalID: owner, Digest: digest, Width: w, Height: ht, CreatedAt: now, RetainedAt: now}
	if err := h.api.db.saveIcon(rec); err != nil {
		os.Remove(dest)
		return apiOutcome{p: problem(503, "UNAVAILABLE")}
	}
	out := iconResult{id, "/icons/" + id + ".png", "image/png", w, ht}
	return apiOutcome{status: 201, body: mustJSON(out), resource: id}
}

func transcodeIcon(data []byte, declared, wantMIME string) ([]byte, int, int, *apiProblem) {
	if declared != wantMIME || len(data) == 0 || len(data) > maxIconFile {
		return nil, 0, 0, problem(422, "INVALID_ICON")
	}
	switch {
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		if !validPNGChunks(data) {
			return nil, 0, 0, problem(422, "INVALID_ICON")
		}
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		if !validJPEGFrames(data) {
			return nil, 0, 0, problem(422, "INVALID_ICON")
		}
	default:
		return nil, 0, 0, problem(422, "INVALID_ICON")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || "image/"+format != wantMIME || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxIconDim || cfg.Height > maxIconDim || cfg.Width*cfg.Height > maxIconPixels {
		return nil, 0, 0, problem(422, "INVALID_ICON")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, problem(422, "INVALID_ICON")
	}
	outW, outH := cfg.Width, cfg.Height
	if outW > maxIconEdge || outH > maxIconEdge {
		if outW >= outH {
			outH = max(1, outH*maxIconEdge/outW)
			outW = maxIconEdge
		} else {
			outW = max(1, outW*maxIconEdge/outH)
			outH = maxIconEdge
		}
	}
	resized := resizeNRGBA(img, outW, outH)
	var buf bytes.Buffer
	if err := png.Encode(&buf, resized); err != nil {
		return nil, 0, 0, problem(422, "INVALID_ICON")
	}
	return buf.Bytes(), outW, outH, nil
}

func validPNGChunks(data []byte) bool {
	if !bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return false
	}
	off := 8
	for off+12 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[off : off+4]))
		typ := string(data[off+4 : off+8])
		if typ == "acTL" || typ == "fcTL" || typ == "fdAT" || n > maxIconFile {
			return false
		}
		if off+12+n > len(data) {
			return false
		}
		off += 12 + n
		if typ == "IEND" {
			return off == len(data)
		}
	}
	return false
}

func validJPEGFrames(data []byte) bool {
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
		return false
	}
	eoi := bytes.LastIndex(data, []byte{0xff, 0xd9})
	if eoi < 0 {
		return false
	}
	for _, b := range data[eoi+2:] {
		if b != 0x00 && b != 0xff {
			return false // trailing payload
		}
	}
	i := 2
	for i+1 < eoi {
		if data[i] != 0xff {
			i++
			continue
		}
		for i < eoi && data[i] == 0xff {
			i++
		}
		if i >= eoi {
			break
		}
		marker := data[i]
		i++
		if marker == 0x00 || marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if marker == 0xd8 || marker == 0xd9 {
			return false // concatenated frames
		}
		if marker == 0xda {
			break // entropy-coded data follows
		}
		if i+2 > eoi {
			return false
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 || i+segLen > eoi {
			return false
		}
		if marker == 0xe2 && segLen >= 8 && string(data[i+2:i+6]) == "MPF\x00" {
			return false // multi-picture format
		}
		i += segLen
	}
	return true
}

// resizeNRGBA performs bilinear downscaling without enlarging.
func resizeNRGBA(src image.Image, w, h int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw == w && sh == h {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetNRGBA(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
			}
		}
		return dst
	}
	pixel := func(x, y int) color.NRGBA {
		if x < 0 {
			x = 0
		} else if x >= sw {
			x = sw - 1
		}
		if y < 0 {
			y = 0
		} else if y >= sh {
			y = sh - 1
		}
		return color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
	}
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(h) - 0.5
		y0 := int(fy)
		wy := fy - float64(y0)
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(w) - 0.5
			x0 := int(fx)
			wx := fx - float64(x0)
			c00, c10 := pixel(x0, y0), pixel(x0+1, y0)
			c01, c11 := pixel(x0, y0+1), pixel(x0+1, y0+1)
			mix := func(a, b uint8, wa, wb float64) uint8 {
				v := float64(a)*wa + float64(b)*wb
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v + 0.5)
			}
			topR := mix(c00.R, c10.R, 1-wx, wx)
			botR := mix(c01.R, c11.R, 1-wx, wx)
			topG := mix(c00.G, c10.G, 1-wx, wx)
			botG := mix(c01.G, c11.G, 1-wx, wx)
			topB := mix(c00.B, c10.B, 1-wx, wx)
			botB := mix(c01.B, c11.B, 1-wx, wx)
			topA := mix(c00.A, c10.A, 1-wx, wx)
			botA := mix(c01.A, c11.A, 1-wx, wx)
			dst.SetNRGBA(x, y, color.NRGBA{
				R: mix(topR, botR, 1-wy, wy),
				G: mix(topG, botG, 1-wy, wy),
				B: mix(topB, botB, 1-wy, wy),
				A: mix(topA, botA, 1-wy, wy),
			})
		}
	}
	return dst
}

// adminIcon serves normalized PNG only to an authenticated administrator.
func (h *host) adminIcon(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox; object-src 'none'; base-uri 'none'")
	c.Header("X-Frame-Options", "DENY")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	if origin := c.GetHeader("Origin"); origin != "" {
		scheme := "http://"
		if c.Request.TLS != nil {
			scheme = "https://"
		}
		if origin != scheme+c.Request.Host || c.GetHeader("Sec-Fetch-Site") == "cross-site" {
			c.Status(403)
			return
		}
	}
	file := strings.ToLower(c.Param("file"))
	if !strings.HasSuffix(file, ".png") || len(file) != 40 || !querySlug.MatchString(strings.TrimSuffix(file, ".png")) {
		c.Status(404)
		return
	}
	h.Lock()
	s, err := h.current(c)
	h.Unlock()
	if err != nil || s == nil {
		c.Status(401)
		return
	}
	f, err := os.Open(filepath.Join(h.store.Root, "icons", file))
	if err != nil {
		c.Status(404)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.Status(404)
		return
	}
	c.Header("Content-Type", "image/png")
	http.ServeContent(c.Writer, c.Request, file, info.ModTime(), f)
}
