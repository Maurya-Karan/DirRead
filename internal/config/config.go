package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
)

type Platform struct {
	Os     string `json:"os" default:"windows"`
	Hotkey string `json:"hotkey" default:"ctrl+shift+space"`
}

func getConfigPath() (string, error) {
	baseDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, "DirRead", "config.json"), nil
}

func MustLoad() *Platform {
	var pt *Platform
	cfgPath, err := getConfigPath()
	if err != nil {
		panic(err)
	}

	_, err = os.Stat(cfgPath)
	if errors.Is(err, os.ErrNotExist) {
		log.Println("Config not found, creating default at: ", cfgPath)
		if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
			panic(err)
		}

		var pltfrm string
		var hkey string

		resos := runtime.GOOS
		fmt.Println(resos)
		//checking platform
		switch resos {
		case "darwin":
			pltfrm = "darwin"
			hkey = "cmd+shift+space"
		case "windows":
			pltfrm = "windows"
			hkey = "ctrl+shift+space"
			fmt.Println("platform in mustload function: ", pltfrm)
		case "linux":
			pltfrm = "linux"
			hkey = "ctrl+shift+space"
		default:
			pltfrm = "linux"
			hkey = "ctrl+shift+space"
		}

		// Write default config
		defaultCfg, err := json.Marshal(map[string]string{
			"os":     pltfrm,
			"hotkey": hkey,
		})
		if err != nil {
			panic(err)
		}

		if err := os.WriteFile(cfgPath, defaultCfg, 0o644); err != nil {
			panic(err)
		}
	} else if err != nil {
		// Real error (e.g., permission denied), not just "file missing"
		panic(err)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		panic(err)
	}

	if err = json.Unmarshal(data, &pt); err != nil {
		panic(err)
	}

	log.Println("Using config at:", cfgPath)
	fmt.Println(pt)
	return &Platform{
		Os:     pt.Os,
		Hotkey: pt.Hotkey,
	}
}

func keyMapper() {

}
