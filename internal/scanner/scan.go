package scanner

import (
	"fmt"
	"os"
)

func Scan() ([]os.DirEntry, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	fmt.Println(wd)
	dirs, err := os.ReadDir(wd)
	if err != nil {
		return nil, err
	}
	for _, entry := range dirs {
		fmt.Println(entry.Name(), "is Dir? : ", entry.IsDir())
	}
	return dirs, nil
}
