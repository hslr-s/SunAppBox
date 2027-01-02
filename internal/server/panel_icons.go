package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"sun-appbox/internal/model"
)

type panelIcon struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	Src  string `json:"src,omitempty"`
}

var panelIconUnavailable = errors.New("panel icon unavailable")

func panelTextLimit(text string, max int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > max {
		runes = runes[:max]
	}
	return string(runes)
}
func (h *host) panelAppIcon(ctx context.Context, p panelClient, app model.App) (*panelIcon, error) {
	if app.IconID == "" {
		text := strings.TrimSpace(app.Icon)
		if text == "" || len([]rune(text)) > 8 || strings.IndexFunc(text, unicode.IsControl) >= 0 {
			text = panelTextLimit(app.Name, 1)
		}
		return &panelIcon{Type: "text", Text: text}, nil
	}
	if !querySlug.MatchString(app.IconID) {
		return nil, panelIconUnavailable
	}
	file := filepath.Join(h.store.Root, "icons", app.IconID+".png")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxIconFile {
		return nil, panelIconUnavailable
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, panelIconUnavailable
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxIconFile+1))
	if err != nil || len(raw) > maxIconFile {
		return nil, panelIconUnavailable
	}
	png, _, _, problem := transcodeIcon(raw, "image/png", "image/png")
	if problem != nil || len(png) > maxIconFile {
		return nil, panelIconUnavailable
	}
	return p.privateIcon(ctx, png)
}

func panelGalleryPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		!strings.HasPrefix(u.Path, "/uploads/") || path.Clean(u.Path) != u.Path ||
		strings.ContainsAny(u.Path, "\\%") || !strings.HasSuffix(strings.ToLower(u.Path), ".png") {
		return ""
	}
	return u.EscapedPath()
}

func (p panelClient) privateIcon(ctx context.Context, png []byte) (*panelIcon, error) {
	// Sun-Panel stores the multipart filename, so retries can reuse a prior
	// private upload even when the previous card request did not complete.
	filename := fmt.Sprintf("sunappbox-%x.png", sha256.Sum256(png))
	find := func(ctx context.Context) (string, error) {
		query := url.Values{"scope": {"private"}, "type": {"cardIcon"}, "keyword": {filename}}
		var result struct {
			Items []struct{ FileName, FileURL string }
		}
		status, err := p.request(ctx, http.MethodGet, "gallery?"+query.Encode(), nil, &result)
		if err != nil || status != 200 {
			return "", panelIconUnavailable
		}
		for _, item := range result.Items {
			if item.FileName == filename {
				if src := panelGalleryPath(item.FileURL); src != "" {
					return src, nil
				}
				return "", panelIconUnavailable
			}
		}
		return "", nil
	}
	src, err := find(ctx)
	if err != nil {
		return nil, err
	}
	if src != "" {
		return &panelIcon{Type: "imageUrl", Src: src}, nil
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		return nil, err
	}
	if _, err = part.Write(png); err != nil {
		return nil, err
	}
	if err = form.WriteField("type", "cardIcon"); err != nil {
		return nil, err
	}
	if err = form.Close(); err != nil {
		return nil, err
	}
	var uploaded struct{ FileURL string }
	status, err := p.requestBody(ctx, http.MethodPost, "gallery/uploads", form.FormDataContentType(), &body, &uploaded)
	if err != nil || status != 201 || panelGalleryPath(uploaded.FileURL) == "" {
		if src, err = find(ctx); err == nil && src != "" {
			return &panelIcon{Type: "imageUrl", Src: src}, nil
		}
		return nil, panelIconUnavailable
	}
	return &panelIcon{Type: "imageUrl", Src: panelGalleryPath(uploaded.FileURL)}, nil
}
