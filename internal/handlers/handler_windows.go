//go:build windows

package handlers

import (
	"strings"

	"dirread/internal/types"

	"golang.design/x/hotkey"
)

func GetKeys(s string) ([]hotkey.Modifier, hotkey.Key) {
	s = strings.ToLower(strings.TrimSpace(s))
	hks := strings.Split(s, "+")
	var mods []hotkey.Modifier
	var key hotkey.Key
	for _, hk := range hks {

		if res, exists := types.Modifier[hk]; exists {
			mods = append(mods, res)
		} else if res, exists := types.KeyMap[hk]; exists {
			key = res
		} else {
			return []hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift}, hotkey.KeySpace
		}
	}
	return mods, key
}
