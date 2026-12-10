package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"server/db"
)

var (
	isConsoleMode   = false
	isRecordMode    = false
	isUnlockAllMode = false
)

func getServerIniPath() string {
	exePath, err := os.Executable()
	if err != nil {
		return "server.ini"
	}
	return filepath.Join(filepath.Dir(exePath), "server.ini")
}

func initConfig() {
	iniPath := getServerIniPath()
	if data, err := os.ReadFile(iniPath); err == nil {
		content := strings.ToLower(string(data))
		isConsoleMode = strings.Contains(content, "console=true")
		isRecordMode = strings.Contains(content, "record=true")
		isUnlockAllMode = strings.Contains(content, "unlockall=true")
	} else {
		_ = os.WriteFile(iniPath, []byte("console=false\nrecord=false\nunlockall=false\n"), 0644)
	}

	// Expose the unlock-all toggle to the db layer, which applies it when
	// overlaying the catalog onto each per-user response.
	db.UnlockAll = isUnlockAllMode

	if isConsoleMode {
		allocConsole()
	} else {
		log.SetOutput(io.Discard)
	}
}

func allocConsole() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	getConsoleWindow := kernel32.NewProc("GetConsoleWindow")
	
	hwnd, _, _ := getConsoleWindow.Call()
	if hwnd == 0 {
		allocConsoleProc := kernel32.NewProc("AllocConsole")
		allocConsoleProc.Call()

		conout, err := os.OpenFile("CONOUT$", os.O_RDWR, 0644)
		if err == nil {
			os.Stdout = conout
			os.Stderr = conout
			log.SetOutput(conout)
		}
	}
}
