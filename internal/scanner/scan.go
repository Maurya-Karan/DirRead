package scanner

import (
	"cmp"
	"dirread/internal/view"
	"io"
	"os"
	"path/filepath"
	"slices"
	"unicode"
	"unicode/utf8"
)

func Scan(paths []string) *view.DirTree {
	validPaths := make([]string, 0, len(paths))
	sfolder := make([][]view.CompactEntry, 0, len(paths))
	for _, dir := range paths {
		entries, err := ReadDir(dir)
		if err != nil {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		} else {
			dir = filepath.Clean(dir)
		}
		validPaths = append(validPaths, dir)
		sfolder = append(sfolder, entries)
	}

	return &view.DirTree{
		Paths: validPaths,
		Dirs:  sfolder,
	}
}

// ReadDir reads a directory and sorts folders before files case-insensitively without per-comparison string allocations.
func ReadDir(dir string) ([]view.CompactEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var entries []view.CompactEntry
	for {
		batch, err := f.ReadDir(512)
		for _, d := range batch {
			entries = append(entries, view.CompactEntry{
				Name:  d.Name(),
				IsDir: d.IsDir(),
			})
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}

	slices.SortFunc(entries, func(a, b view.CompactEntry) int {
		if a.IsDir != b.IsDir {
			if a.IsDir {
				return -1
			}
			return 1
		}
		if c := compareFold(a.Name, b.Name); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})

	return entries, nil
}

func compareFold(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		// Fast path for ASCII filenames.
		if a[0] < utf8.RuneSelf && b[0] < utf8.RuneSelf {
			ca, cb := a[0], b[0]
			if ca >= 'A' && ca <= 'Z' {
				ca += 'a' - 'A'
			}
			if cb >= 'A' && cb <= 'Z' {
				cb += 'a' - 'A'
			}
			if ca != cb {
				return cmp.Compare(ca, cb)
			}
			a = a[1:]
			b = b[1:]
			continue
		}

		ra, sa := utf8.DecodeRuneInString(a)
		rb, sb := utf8.DecodeRuneInString(b)
		la, lb := unicode.ToLower(ra), unicode.ToLower(rb)
		if la != lb {
			return cmp.Compare(la, lb)
		}
		a = a[sa:]
		b = b[sb:]
	}
	return cmp.Compare(len(a), len(b))
}
