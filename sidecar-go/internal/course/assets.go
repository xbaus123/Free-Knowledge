package course

import (
	"errors"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Lesson media (images and videos) lives in an assets/ folder: one per
// lesson, beside lesson.md, and optionally one per course, shared by its
// lessons when course.json sets "shared_assets". lesson.md refers to them
// with relative paths, so the files also render on GitHub:
//
//	![Diagram](assets/diagram.png)        this lesson's assets/
//	![Logo](../assets/logo.png)           the course's shared assets/
//	![Demo](assets/demo.mp4)              a video: shown with a player
const AssetsDir = "assets"

// mediaTypes are the file types lessons can show, by extension.
var mediaTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".svg":  "image/svg+xml",
	".mp4":  "video/mp4",
	".webm": "video/webm",
}

// MediaType returns the Content-Type for a media file name, or "" if the
// extension isn't one lessons can show.
func MediaType(name string) string { return mediaTypes[strings.ToLower(path.Ext(name))] }

// IsVideo reports whether name is a video file.
func IsVideo(name string) bool { return strings.HasPrefix(MediaType(name), "video/") }

// ValidAssetPath reports whether p is a safe path inside an assets folder
// with a media extension.
func ValidAssetPath(p string) bool { return ValidFilePath(p) && MediaType(p) != "" }

// ErrSharedAssetsOff is returned for course-level assets when the course
// hasn't turned shared assets on.
var ErrSharedAssetsOff = errors.New("this course doesn't use shared assets (turn them on in the course settings)")

// AssetPath returns the file for a lesson's asset, or a course's shared one
// when lessonID is "". The file must exist and be a regular file (not a
// symlink out of the course).
func (s *Store) AssetPath(courseID, lessonID, rel string) (string, error) {
	c, err := s.Course(courseID)
	if err != nil {
		return "", err
	}
	if !ValidAssetPath(rel) {
		return "", ErrNotFound
	}
	dir := filepath.Join(c.Dir, AssetsDir)
	if lessonID != "" {
		if !hasLesson(c, lessonID) {
			return "", ErrNotFound
		}
		dir = filepath.Join(c.Dir, lessonID, AssetsDir)
	} else if !c.SharedAssets {
		return "", ErrSharedAssetsOff
	}
	if !assetFile(dir, rel) {
		return "", ErrNotFound
	}
	return filepath.Join(dir, filepath.FromSlash(rel)), nil
}

func hasLesson(c *Course, id string) bool {
	for _, l := range c.Lessons {
		if l.ID == id {
			return true
		}
	}
	return false
}

// assetFile reports whether rel names a regular file under the assets
// folder dir, with no symlinks anywhere along the way (including dir).
func assetFile(dir, rel string) bool {
	p := dir
	for _, seg := range append([]string{""}, strings.Split(rel, "/")...) {
		p = filepath.Join(p, seg)
		fi, err := os.Lstat(p)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 {
			return false
		}
		if seg != "" && p == filepath.Join(dir, filepath.FromSlash(rel)) {
			return fi.Mode().IsRegular()
		}
		if !fi.IsDir() {
			return false
		}
	}
	return false
}

// AssetRef is a local media file that lesson text refers to.
type AssetRef struct {
	// Shared refers to the course's assets/ rather than the lesson's.
	Shared bool   `json:"shared"`
	Path   string `json:"path"` // inside the assets folder
}

var (
	fencedCode    = regexp.MustCompile("(?ms)^\\s*(```|~~~).*?^\\s*(```|~~~)\\s*$")
	inlineCode    = regexp.MustCompile("`[^`\n]*`")
	imageLink     = regexp.MustCompile(`!\[[^\]]*\]\(\s*(<[^>]*>|[^)\s]+)`)
	referenceDefn = regexp.MustCompile(`(?m)^ {0,3}\[[^\]]+\]:\s*(<[^>]*>|\S+)`)
)

// MediaRefs lists the lesson's local media references (assets/… and
// ../assets/…) in Markdown text, skipping code. Remote URLs aren't included.
func MediaRefs(md string) []AssetRef {
	md = fencedCode.ReplaceAllString(md, "")
	md = inlineCode.ReplaceAllString(md, "")
	var out []AssetRef
	seen := map[AssetRef]bool{}
	for _, re := range []*regexp.Regexp{imageLink, referenceDefn} {
		for _, m := range re.FindAllStringSubmatch(md, -1) {
			ref, ok := ParseAssetRef(strings.Trim(m[1], "<>"))
			if ok && !seen[ref] {
				seen[ref] = true
				out = append(out, ref)
			}
		}
	}
	return out
}

// ParseAssetRef reads a Markdown link target as a local asset reference.
func ParseAssetRef(target string) (AssetRef, bool) {
	if i := strings.IndexAny(target, "?#"); i >= 0 {
		target = target[:i]
	}
	if u, err := url.PathUnescape(target); err == nil {
		target = u
	}
	target = strings.TrimPrefix(target, "./")
	var ref AssetRef
	switch {
	case strings.HasPrefix(target, AssetsDir+"/"):
		ref.Path = strings.TrimPrefix(target, AssetsDir+"/")
	case strings.HasPrefix(target, "../"+AssetsDir+"/"):
		ref.Shared, ref.Path = true, strings.TrimPrefix(target, "../"+AssetsDir+"/")
	default:
		return ref, false
	}
	return ref, MediaType(ref.Path) != ""
}

// MissingMedia describes local media the lesson refers to that it can't
// show: files that don't exist, or shared assets in a course that hasn't
// turned them on.
func (l *Lesson) MissingMedia() []string {
	var out []string
	for _, ref := range MediaRefs(l.Markdown) {
		dir := filepath.Join(l.Dir, AssetsDir)
		if ref.Shared {
			if !l.sharedAssets {
				out = append(out, "../assets/"+ref.Path+" (shared assets are off for this course)")
				continue
			}
			dir = filepath.Join(filepath.Dir(l.Dir), AssetsDir)
		}
		if !ValidAssetPath(ref.Path) || !assetFile(dir, ref.Path) {
			prefix := "assets/"
			if ref.Shared {
				prefix = "../assets/"
			}
			out = append(out, prefix+ref.Path)
		}
	}
	return out
}
