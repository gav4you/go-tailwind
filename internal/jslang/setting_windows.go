package jslang

import (
	"syscall"
	"unicode/utf16"
)

// setting reads what "Region" in Windows' settings has written.
func setting() string {
	folder, _ := syscall.UTF16PtrFromString(`Control Panel\International`)
	name, _ := syscall.UTF16PtrFromString("LocaleName")
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, folder, 0, syscall.KEY_READ, &key) != nil {
		return "C"
	}
	defer syscall.RegCloseKey(key)
	var kind uint32
	value := make([]byte, 256)
	size := uint32(len(value))
	if syscall.RegQueryValueEx(key, name, nil, &kind, &value[0], &size) != nil || kind != syscall.REG_SZ {
		return "C"
	}
	var units []uint16
	for i := 0; i+1 < int(size); i += 2 {
		if u := uint16(value[i]) | uint16(value[i+1])<<8; u != 0 {
			units = append(units, u)
		}
	}
	return string(utf16.Decode(units))
}
