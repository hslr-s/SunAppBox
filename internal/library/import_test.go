package library

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"os"
	"path/filepath"
	"testing"
)

func bundle(t *testing.T, files []string, mode os.FileMode, flags uint16, data string) (*Bundle, error) {
	t.Helper()
	var z, body bytes.Buffer
	w := zip.NewWriter(&z)
	for _, p := range files {
		hdr := &zip.FileHeader{Name: p, Method: zip.Deflate, Flags: flags}
		hdr.SetMode(mode)
		f, err := w.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	m := multipart.NewWriter(&body)
	part, _ := m.CreateFormFile("app.zip", "app.zip")
	part.Write(z.Bytes())
	m.Close()
	root := filepath.Join(t.TempDir(), "stage")
	os.Mkdir(root, 0700)
	return Read(root, "zip", multipart.NewReader(&body, m.Boundary()))
}
func TestReject(t *testing.T) {
	for _, paths := range [][]string{{"../escape.html"}, {"/abs.html"}, {"a\\b.html"}, {"a.html", "a.html"}, {"a.html", "a.html/b.html"}, {"a.txt"}, {"C:/index.html"}} {
		if _, err := bundle(t, paths, 0600, 0, "test"); err == nil {
			t.Error(paths)
		}
	}
	for _, x := range []struct {
		mode    os.FileMode
		flags   uint16
		content string
	}{
		{os.ModeSymlink | 0600, 0, "../target"}, {0600, 1, "encrypted"}, {0600, 0, string(make([]byte, 1<<20))},
	} {
		if _, err := bundle(t, []string{"index.html"}, x.mode, x.flags, x.content); err == nil {
			t.Fatal("unsafe archive accepted")
		}
	}
}
func TestInstall(t *testing.T) {
	b, err := bundle(t, []string{"site/index.html", "site/sub/start.htm"}, 0600, 0, `<img src="/static/test.png">`)
	if err != nil || b.Default != "site/index.html" || !b.Warning {
		t.Fatal(b, err)
	}
	s, err := testStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Install(b, App{Entry: "../other.html"}); err == nil || len(s.Apps) != 0 {
		t.Fatal("invalid entry installed")
	}
	a, err := s.Install(b, App{Entry: "site/sub/start.htm"})
	if err != nil || len(a.ID) != 36 || a.ID[14] != '4' {
		t.Fatal(a, err)
	}
	if _, err = os.Stat(filepath.Join(s.Dir(a.ID), a.Entry)); err != nil {
		t.Fatal(err)
	}
	if err = s.Remove(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(s.Dir(a.ID)); !os.IsNotExist(err) {
		t.Fatal("files left")
	}
}

func TestCustomLimits(t *testing.T) {
	root := filepath.Join(t.TempDir(), "stage")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	limits := Limits{Upload: 10 << 20, File: 2 << 20, Total: 3 << 20}
	b := NewBundle(root, limits)
	if err := b.AddFile("big.html", bytes.NewReader(make([]byte, 3<<20))); err == nil {
		t.Fatal("single file limit not enforced")
	}
	b2 := NewBundle(filepath.Join(t.TempDir(), "stage2"), limits)
	if err := b2.AddFile("a.html", bytes.NewReader(make([]byte, 2<<20))); err != nil {
		t.Fatal(err)
	}
	if err := b2.AddFile("b.html", bytes.NewReader(make([]byte, 2<<20))); err == nil {
		t.Fatal("total extract limit not enforced")
	}
}
