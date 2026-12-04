package scanner

import (
	"dirread/internal/view"
	"os"
)

func Scan(paths []string) *view.DirTree {
	var sfolder [][]os.DirEntry
	for _, dir := range paths {
		dirs, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		sfolder = append(sfolder, dirs)
	}
	//	dirs, err := os.ReadDir(wd)
	return &view.DirTree{
		Paths: paths,
		Dirs:  sfolder,
	}
}
