package studio

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"freeknowledge/engine/internal/course"
)

// Asset is a media file in a lesson's or course's assets/ folder.
type Asset struct {
	Path  string `json:"path"` // inside assets/
	Size  int64  `json:"size"`
	Video bool   `json:"video"`
}

// AssetList is the media a lesson can use: its own, plus the course's
// shared assets when the course has them on.
type AssetList struct {
	Lesson       []Asset `json:"lesson"`
	Course       []Asset `json:"course"`
	SharedAssets bool    `json:"sharedAssets"`
}

// assetsDir returns the lesson's assets folder, or the course's when
// lessonID is "". The course must be editable.
func (s *Studio) assetsDir(courseID, lessonID string) (string, error) {
	c, err := s.editable(courseID)
	if err != nil {
		return "", err
	}
	if lessonID == "" {
		if !c.SharedAssets {
			return "", course.ErrSharedAssetsOff
		}
		return filepath.Join(c.Dir, course.AssetsDir), nil
	}
	if _, err := s.Courses.Lesson(courseID, lessonID); err != nil {
		return "", err
	}
	return filepath.Join(c.Dir, lessonID, course.AssetsDir), nil
}

// Assets lists a lesson's media and the course's shared media.
func (s *Studio) Assets(courseID, lessonID string) (AssetList, error) {
	c, err := s.Courses.Course(courseID)
	if err != nil {
		return AssetList{}, err
	}
	if _, err := s.Courses.Lesson(courseID, lessonID); err != nil {
		return AssetList{}, err
	}
	out := AssetList{SharedAssets: c.SharedAssets, Lesson: []Asset{}, Course: []Asset{}}
	if out.Lesson, err = listAssets(filepath.Join(c.Dir, lessonID, course.AssetsDir)); err != nil {
		return out, err
	}
	if c.SharedAssets {
		if out.Course, err = listAssets(filepath.Join(c.Dir, course.AssetsDir)); err != nil {
			return out, err
		}
	}
	return out, nil
}

func listAssets(dir string) ([]Asset, error) {
	out := []Asset{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == dir {
			return fs.SkipAll
		}
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if !course.ValidAssetPath(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, Asset{Path: rel, Size: info.Size(), Video: course.IsVideo(rel)})
		return nil
	})
	slices.SortFunc(out, func(a, b Asset) int { return strings.Compare(a.Path, b.Path) })
	return out, err
}

// AssetName turns an uploaded file's name into a safe assets/ file name:
// lower-case, folder-safe, keeping a media extension.
func AssetName(name string) (string, error) {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	ext := strings.ToLower(path.Ext(name))
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	if course.MediaType(ext) == "" {
		return "", fmt.Errorf("%q isn't an image or video lessons can show (use png, jpg, gif, webp, avif, svg, mp4 or webm)", name)
	}
	stem := Slug(strings.TrimSuffix(name, path.Ext(name)))
	if stem == "untitled" {
		stem = "media"
	}
	return stem + ext, nil
}

// SaveAsset writes an uploaded media file into the lesson's assets/ (or the
// course's, when lessonID is ""), renaming it if the name is taken. There's
// no size limit: the file goes straight to disk.
func (s *Studio) SaveAsset(courseID, lessonID, name string, r io.Reader) (Asset, error) {
	dir, err := s.assetsDir(courseID, lessonID)
	if err != nil {
		return Asset{}, err
	}
	name, err = AssetName(name)
	if err != nil {
		return Asset{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Asset{}, err
	}
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return Asset{}, err
	}
	defer os.Remove(tmp.Name())
	size, err := io.Copy(tmp, r)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Asset{}, err
	}
	if size == 0 {
		return Asset{}, errors.New("the file is empty")
	}
	ext := path.Ext(name)
	final := uniqueID(func(n string) bool {
		_, err := os.Lstat(filepath.Join(dir, n+ext))
		return err == nil
	}, strings.TrimSuffix(name, ext)) + ext
	if err := os.Rename(tmp.Name(), filepath.Join(dir, final)); err != nil {
		return Asset{}, err
	}
	return Asset{Path: final, Size: size, Video: course.IsVideo(final)}, nil
}

// DeleteAsset removes a media file from the lesson's (or course's) assets/.
func (s *Studio) DeleteAsset(courseID, lessonID, rel string) error {
	dir, err := s.assetsDir(courseID, lessonID)
	if err != nil {
		return err
	}
	if !course.ValidAssetPath(rel) {
		return course.ErrNotFound
	}
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
		return course.ErrNotFound
	}
	if err := os.Remove(p); err != nil {
		return err
	}
	// Tidy up: drop folders the delete left empty (not an error if not).
	for d := filepath.Dir(p); d != filepath.Dir(dir) && strings.HasPrefix(d, dir); d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			break
		}
	}
	return nil
}
