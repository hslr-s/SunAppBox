package library

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	Count     = 2000
	FileLimit = 32 << 20
	Total     = 128 << 20
	Upload    = 64 << 20
)

// Limits holds application package size limits in bytes.
type Limits struct {
	Upload int64
	File   int64
	Total  int64
}

// DefaultLimits matches the built-in defaults when no override is supplied.
var DefaultLimits = Limits{Upload: Upload, File: FileLimit, Total: Total}

// LimitsOf returns the supplied limits or the built-in defaults when unset.
func LimitsOf(override ...Limits) Limits {
	if len(override) > 0 && override[0].Upload > 0 && override[0].File > 0 && override[0].Total > 0 {
		return override[0]
	}
	return DefaultLimits
}

type ImportError struct{ Code, Message string }

func (e *ImportError) Error() string { return e.Message }

type Bundle struct {
	Manifest       *Manifest
	ManifestPrefix string
	Root           string
	Entries        []string
	Default        string
	Warning        bool
	limits         Limits
	size           int64
	seen           map[string]bool
	hashes         map[string][32]byte
}

var fixed = regexp.MustCompile(`(?i)(?:src|href|url|import|fetch|from|base)\s*[=(]?\s*["']?/(?:[^/]|$)`)

// HasFixedPath reports whether HTML content references absolute root paths.
func HasFixedPath(data []byte) bool { return fixed.Match(data) }

func valid(p string) bool {
	return fs.ValidPath(p) && p != "." && len(p) <= 512 && strings.Count(p, "/") < 32 && utf8.ValidString(p) && !strings.ContainsAny(p, "\\:\x00\r\n")
}
func (b *Bundle) add(p string, r io.Reader, dir bool) error {
	if !valid(p) || b.seen[strings.ToLower(p)] || len(b.seen) >= Count {
		return &ImportError{"path", "路径非法、重复或超出 2000 项"}
	}
	b.seen[strings.ToLower(p)] = true
	target := filepath.Join(b.Root, p)
	if dir {
		return os.MkdirAll(target, 0700)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return &ImportError{"path", "目录冲突"}
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return &ImportError{"path", "文件路径冲突"}
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(r, min(b.limits.File, b.limits.Total-b.size)+1))
	closeErr := f.Close()
	b.size += n
	if err != nil || closeErr != nil {
		return &ImportError{"storage", "文件损坏或写入失败"}
	}
	if n > b.limits.File || b.size > b.limits.Total {
		return &ImportError{"size", fmt.Sprintf("单文件限 %d MiB，解压后总计限 %d MiB", b.limits.File>>20, b.limits.Total>>20)}
	}
	var sum [32]byte
	copy(sum[:], hash.Sum(nil))
	b.hashes[p] = sum
	ext := strings.ToLower(path.Ext(p))
	switch ext {
	case ".html", ".htm":
		if n > 0 {
			b.Entries = append(b.Entries, p)
		}
	case ".css", ".js", ".mjs":
	default:
		return nil
	}
	if !b.Warning {
		file, err := os.Open(target)
		if err != nil {
			return err
		}
		defer file.Close()
		data, _ := io.ReadAll(io.LimitReader(file, 512<<10))
		b.Warning = fixed.Match(data)
	}
	return nil
}

func (b *Bundle) unzip(part io.Reader) error {
	f, err := os.CreateTemp(filepath.Dir(b.Root), "zip-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	n, err := io.Copy(f, part)
	if err != nil {
		return err
	}
	z, err := zip.NewReader(f, n)
	if err != nil || len(z.File) > Count {
		return &ImportError{"badZip", "ZIP 损坏或超过 2000 项"}
	}
	for _, item := range z.File {
		dir := item.FileInfo().IsDir()
		if item.Flags&1 != 0 || item.Mode()&os.ModeSymlink != 0 || (!dir && !item.Mode().IsRegular()) || item.UncompressedSize64 > uint64(b.limits.File) || item.UncompressedSize64 > 200*item.CompressedSize64 || dir && item.UncompressedSize64 != 0 {
			return &ImportError{"unsafeZip", "ZIP 存在加密、链接、特殊文件或大小及压缩比超限"}
		}
		rd, err := item.Open()
		if err != nil {
			return &ImportError{"badZip", "ZIP 条目不可读"}
		}
		err = b.add(strings.TrimSuffix(item.Name, "/"), rd, dir)
		rd.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// NewBundle allocates an import working directory and its validation state.
func NewBundle(root string, limits ...Limits) *Bundle {
	return &Bundle{Root: root, limits: LimitsOf(limits...), seen: map[string]bool{}, hashes: map[string][32]byte{}}
}

// AddFile stores one relative path with the same validation as folder uploads.
func (b *Bundle) AddFile(name string, r io.Reader) error { return b.add(name, r, false) }

// ReadArchive unpacks and validates a ZIP archive using the shared limits.
func (b *Bundle) ReadArchive(r io.Reader) error { return b.unzip(r) }

// Finish sorts HTML candidates and resolves the default entry.
func (b *Bundle) Finish() error {
	if len(b.Entries) == 0 {
		return &ImportError{"noEntry", "未找到非空 HTML 入口"}
	}
	sort.Strings(b.Entries)
	if len(b.Entries) == 1 {
		b.Default = b.Entries[0]
	}
	for _, p := range b.Entries {
		if p == "index.html" {
			b.Default = p
			break
		}
		if strings.Count(p, "/") == 1 && path.Base(p) == "index.html" {
			prefix := strings.ToLower(path.Dir(p))
			only := true
			for name := range b.seen {
				if name != prefix && !strings.HasPrefix(name, prefix+"/") {
					only = false
					break
				}
			}
			if only {
				b.Default = p
			}
		}
	}
	return b.readManifest()
}

// Read consumes one multipart stream. File names are carried as encoded field
// names because multipart file names can lose parent directories.
func Read(root, mode string, m *multipart.Reader, limits ...Limits) (*Bundle, error) {
	b := NewBundle(root, LimitsOf(limits...))
	for i := 0; ; i++ {
		part, err := m.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil || i > 0 && mode != "folder" {
			return nil, &ImportError{"format", fmt.Sprintf("上传格式无效或超过 %d MiB", b.limits.Upload>>20)}
		}
		p, err := url.PathUnescape(part.FormName())
		if err != nil || !utf8.ValidString(p) {
			return nil, &ImportError{"path", "文件名无效"}
		}
		switch mode {
		case "zip":
			err = b.unzip(part)
		case "html", "folder":
			err = b.add(p, part, false)
		default:
			return nil, &ImportError{"format", "不支持的导入方式"}
		}
		if err != nil {
			return nil, err
		}
	}
	if err := b.Finish(); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *Bundle) Digest() string {
	h := sha256.New()
	names := make([]string, 0, len(b.hashes))
	for name := range b.hashes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(h, "%q:%x\n", name, b.hashes[name])
	}
	return hex.EncodeToString(h.Sum(nil))
}
