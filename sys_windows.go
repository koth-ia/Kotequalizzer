//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

const createNoWindow = 0x08000000

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func testApoDir() string { return "" }

func testAudioFile() string { return "" }

// Abre o app numa janela própria do Edge (ou do Chrome), sem barra de endereço.
func openApp(url string) bool {
	var c []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		if b := os.Getenv(env); b != "" {
			c = append(c, filepath.Join(b, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if b := os.Getenv(env); b != "" {
			c = append(c, filepath.Join(b, "Google", "Chrome", "Application", "chrome.exe"))
		}
	}
	for _, exe := range c {
		if exists(exe) {
			cmd := exec.Command(exe, "--app="+url, "--window-size=1240,840")
			if cmd.Start() == nil {
				return true
			}
		}
	}
	return false
}

func openDefault(url string) {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	hide(cmd)
	cmd.Start()
}

func fatal(msg string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	box := user32.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString(msg)
	c, _ := syscall.UTF16PtrFromString("Kotequalizzer")
	box.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
