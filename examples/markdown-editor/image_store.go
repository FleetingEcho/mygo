//go:build !js

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

const maxDroppedImage = 20 << 20

// documentFolder is where the demo's document lives. It is never saved, so
// its folder is the one the app runs in; a real app passes its file's folder.
func documentFolder() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
}

// storeImages returns an ImageStore that copies dropped files into a folder
// of the document's. It never overwrites: a file already there with the same
// content is reused, and one with another content gets a number, so dropping
// the same screenshot twice adds one file, and two different "image.png"s add
// two. Names are made safe for any file system, and links are relative and
// escaped, so the Markdown stays valid when the folder moves.
func storeImages(base string) mdeditor.ImageStore {
	return func(ctx context.Context, files []mdeditor.ImageFile, folder string) (images []mdeditor.Image, err error) {
		dir, err := makeFolder(base, folder)
		if err != nil {
			return nil, err
		}
		var created []string
		defer func() {
			// One failure adds nothing: take back the files this call made.
			if err != nil {
				for _, path := range created {
					os.Remove(path)
				}
			}
		}()
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			image, made, err := storeImage(base, dir, file)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file.Name, err)
			}
			if made != "" {
				created = append(created, made)
			}
			images = append(images, image)
		}
		return images, nil
	}
}

// makeFolder resolves and creates the folder files are copied into: empty when
// they stay where they are.
func makeFolder(base, folder string) (string, error) {
	if folder == "" {
		return "", nil
	}
	dir, err := resolveImageFolder(base, folder)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("cannot create the folder %s: %w", dir, err)
	}
	return dir, nil
}

// maxCopiedFile bounds a file copied into the document's folder, which is
// read whole.
const maxCopiedFile = 100 << 20

// storeFiles returns a FileStore that links to files where they are, or to
// copies of them in a folder of the document's, made as storeImages makes
// those of images.
func storeFiles(base string) mdeditor.FileStore {
	return func(ctx context.Context, paths []string, folder string) (links []mdeditor.File, err error) {
		dir, err := makeFolder(base, folder)
		if err != nil {
			return nil, err
		}
		var created []string
		defer func() {
			if err != nil {
				for _, path := range created {
					os.Remove(path)
				}
			}
		}()
		for _, path := range paths {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			name := filepath.Base(path)
			at := path
			if dir != "" {
				info, err := os.Stat(path)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				if !info.Mode().IsRegular() || info.Size() > maxCopiedFile {
					return nil, fmt.Errorf("%s: not a file, or larger than 100 MB", name)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				name = safeFileName(name)
				var made bool
				if at, made, err = place(dir, name, data); err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				if made {
					created = append(created, at)
				}
				name = filepath.Base(at)
			} else if _, err := os.Stat(path); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			links = append(links, mdeditor.File{Name: name, URL: imageLink(base, at)})
		}
		return links, nil
	}
}

// resolveImageFolder returns the folder the user named: relative to the
// document's, or absolute. A file in its place is an error, not a surprise.
func resolveImageFolder(base, folder string) (string, error) {
	if strings.ContainsRune(folder, 0) {
		return "", errors.New("the folder name is not valid")
	}
	dir := folder
	if !filepath.IsAbs(dir) {
		if base == "" {
			return "", errors.New("save the document first, or give an absolute folder")
		}
		dir = filepath.Join(base, dir)
	}
	dir = filepath.Clean(dir)
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return "", fmt.Errorf("%s is a file, not a folder", dir)
	}
	return dir, nil
}

func storeImage(base, dir string, file mdeditor.ImageFile) (image mdeditor.Image, created string, err error) {
	data := file.Data
	if data == nil {
		info, err := os.Stat(file.Path)
		if err != nil {
			return image, "", err
		}
		if !info.Mode().IsRegular() {
			return image, "", errors.New("not a file")
		}
		if info.Size() > maxDroppedImage {
			return image, "", errors.New("larger than 20 MB")
		}
		if data, err = os.ReadFile(file.Path); err != nil {
			return image, "", err
		}
	}
	// Decode first: a file that only has an image's name is not copied.
	decoded, err := ui.DecodeImage(data)
	if err != nil {
		return image, "", fmt.Errorf("not an image the editor can read: %w", err)
	}
	name, path := file.Name, file.Path
	if dir != "" {
		name = safeFileName(file.Name)
		var made bool
		if path, made, err = place(dir, name, data); err != nil {
			return image, "", err
		}
		if made {
			created = path
		}
	}
	w, h := ui.ImageSize(decoded)
	if w > 640 {
		h, w = h*640/w, 640
	}
	return mdeditor.Image{Name: strings.TrimSuffix(name, filepath.Ext(name)), URL: imageLink(base, path), Source: decoded, Width: w, Height: h}, created, nil
}

// place writes data to dir under name, or the first numbered variant of it
// that does not hold other content, and reports whether it made a file.
func place(dir, name string, data []byte) (path string, made bool, err error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	sum := sha256.Sum256(data)
	for n := 0; n < 1000; n++ {
		candidate := name
		if n > 0 {
			candidate = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		path = filepath.Join(dir, candidate)
		// O_EXCL: two drops at once cannot take the same name.
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			_, werr := file.Write(data)
			if err := errors.Join(werr, file.Close()); err != nil {
				os.Remove(path)
				return "", false, err
			}
			return path, true, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", false, err
		}
		if existing, rerr := os.ReadFile(path); rerr == nil && sha256.Sum256(existing) == sum && bytes.Equal(existing, data) {
			return path, false, nil
		}
	}
	return "", false, errors.New("too many files with that name")
}

// safeFileName keeps what every file system accepts: no separators, reserved
// characters or control characters, no leading dot (hidden) or trailing space
// or dot (Windows drops them), and a lowercase extension.
func safeFileName(name string) string {
	ext := filepath.Ext(name)
	if len(ext) < 2 || strings.Trim(ext[1:], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		ext = ""
	}
	var b strings.Builder
	for _, r := range strings.TrimSuffix(name, ext) {
		switch {
		case r < 0x20, r == 0x7f, strings.ContainsRune(`\/:*?"<>|`, r):
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	stem := strings.Trim(b.String(), ". ")
	if stem == "" {
		stem = "image"
	}
	return stem + strings.ToLower(ext)
}

// imageLink is how the document names a file: relative to its folder when
// under it, else by its absolute path, with every segment escaped, which keeps
// a space or a parenthesis from ending the Markdown link.
func imageLink(base, path string) string {
	if base != "" {
		if rel, err := filepath.Rel(base, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			path = rel
		}
	}
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// imageBytes returns the bytes of the file an image names: a web address,
// fetched, or a file, relative to the document's folder unless absolute, which
// is the document's own reference, so it is not held to that folder.
func imageBytes(base string, fetch func(string) ([]byte, error), link string) ([]byte, error) {
	if link == "" {
		return nil, errors.New("this image has no file to save")
	}
	if u, err := url.Parse(link); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		if fetch == nil {
			return nil, errors.New("fetching images is off")
		}
		return fetch(link)
	}
	path := link
	if unescaped, err := url.PathUnescape(link); err == nil {
		path = unescaped
	}
	if !filepath.IsAbs(path) {
		if base == "" {
			return nil, errors.New("the document has no folder to find the image in")
		}
		path = filepath.Join(base, filepath.FromSlash(path))
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxDroppedImage {
		return nil, errors.New("not a file the editor can save, or larger than 20 MB")
	}
	return os.ReadFile(path)
}

// downloadName is the name the saved copy is proposed under: the file's own
// name when the link has one with an extension, else the image's name with the
// extension its content has, so that the copy opens anywhere.
func downloadName(img mdeditor.Image, data []byte) string {
	if u, err := url.Parse(img.URL); err == nil {
		if name := safeFileName(filepath.Base(u.Path)); u.Path != "" && filepath.Ext(name) != "" {
			return name
		}
	}
	name := img.Name
	if name == "" {
		name = "image"
	}
	ext := ".png"
	switch kind := http.DetectContentType(data); {
	case kind == "image/jpeg":
		ext = ".jpg"
	case kind == "image/gif":
		ext = ".gif"
	case kind == "image/webp":
		ext = ".webp"
	case bytes.Contains(data[:min(len(data), 512)], []byte("<svg")):
		ext = ".svg"
	}
	return safeFileName(strings.TrimSuffix(name, filepath.Ext(name)) + ext)
}

// openLocalLink shows the file a link of the document names in its folder. It
// is not opened: a document must not be able to run a program.
func (a *app) openLocalLink(link string) {
	if u, err := url.Parse(link); err == nil && len(u.Scheme) > 1 {
		return // another application's address; a drive letter is one rune
	}
	base := a.folderOf(a.preset)
	go func() {
		path, err := localPath(base, link)
		if err != nil {
			log.Printf("Open %s: %v", link, err)
			return
		}
		mygo.Shell.ShowItemInFolder(path)
	}()
}

func (a *app) fileOptions() (mdeditor.FileStore, func(string)) {
	return storeFiles(a.folderOf(a.preset)), a.openLocalLink
}
