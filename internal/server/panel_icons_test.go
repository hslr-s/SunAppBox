package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sun-appbox/internal/library"
	"sun-appbox/internal/model"
)

func TestPanelIconAndSizeContracts(t *testing.T) {
	const iconID = "33333333-3333-4333-8333-333333333333"
	h := &host{store: &library.Store{Root: t.TempDir()}}
	pixels := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	pixels.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var raw bytes.Buffer
	if err := png.Encode(&raw, pixels); err != nil {
		t.Fatal(err)
	}
	iconPath := filepath.Join(h.store.Root, "icons", iconID+".png")
	if err := os.MkdirAll(filepath.Dir(iconPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(iconPath, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	var uploadedName string
	uploads := 0
	uploadFailure := false
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected headers")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/openapi/v2/gallery":
			if r.URL.Query().Get("scope") != "private" || r.URL.Query().Get("type") != "cardIcon" {
				t.Error("gallery lookup is not private")
				w.WriteHeader(400)
				return
			}
			if uploadedName != "" && r.URL.Query().Get("keyword") == uploadedName {
				fmt.Fprintf(w, `{"items":[{"fileName":%q,"fileUrl":"/uploads/cards/test.png"}]}`, uploadedName)
			} else {
				io.WriteString(w, `{"items":[]}`)
			}
		case "/openapi/v2/gallery/uploads":
			uploads++
			if uploadFailure {
				w.WriteHeader(403)
				return
			}
			f, file, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer f.Close()
			if _, err := png.Decode(f); err != nil || r.FormValue("type") != "cardIcon" || !strings.HasPrefix(file.Filename, "sunappbox-") {
				t.Error("invalid private upload")
				w.WriteHeader(400)
				return
			}
			uploadedName = file.Filename
			w.WriteHeader(201)
			io.WriteString(w, `{"fileUrl":"/uploads/cards/test.png"}`)
		case "/openapi/v2/itemCards":
			var body panelCard
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.OpenMethod != "modal" || body.Icon == nil {
				t.Error("invalid card")
				w.WriteHeader(400)
				return
			}
			body.ID = 8
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(body)
		default:
			t.Error("unexpected request", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer mock.Close()
	p := panelClient{mock.URL, "test-token", mock.Client()}
	ctx := context.Background()
	text, err := h.panelAppIcon(ctx, p, model.App{Icon: "光匣🌞"})
	if err != nil || text.Type != "text" || text.Text != "光匣🌞" {
		t.Fatal("text icon lost")
	}
	picture, err := h.panelAppIcon(ctx, p, model.App{IconID: iconID})
	if err != nil || picture.Type != "imageUrl" || picture.Src != "/uploads/cards/test.png" {
		t.Fatal("image icon failed", err)
	}
	again, err := h.panelAppIcon(ctx, p, model.App{IconID: iconID})
	if err != nil || *picture != *again || uploads != 1 {
		t.Fatal("gallery upload was not reused")
	}
	for i, size := range []string{"1x1", "1x2", "2x2"} {
		icon := text
		if i == 2 {
			icon = picture
		}
		card := panelCard{OnlyName: "fixture", URL: "https://box.invalid/?view=fixture", Group: 2, OpenMethod: "modal", Size: size, Icon: icon}
		if code, err := p.create(ctx, card); code != 201 || err != nil {
			t.Fatal(size, code, err)
		}
	}
	uploadedName = ""
	uploadFailure = true
	if _, err := h.panelAppIcon(ctx, p, model.App{IconID: iconID}); err == nil {
		t.Fatal("an upload failure was ignored")
	}
	for _, raw := range []string{"//other.invalid/uploads/x.png", "/uploads/../unsafe.png", "/uploads/x.png?token=x", "/uploads/x.svg"} {
		if panelGalleryPath(raw) != "" {
			t.Fatal("unsafe gallery path accepted", raw)
		}
	}
}
