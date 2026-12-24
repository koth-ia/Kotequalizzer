//go:build !windows

// Só para testar o servidor fora do Windows; não entra no .exe.
package main

import (
	"fmt"
	"os"
	"os/exec"
)

func hide(cmd *exec.Cmd) {}

func testApoDir() string { return os.Getenv("KOTEQ_TEST_APO") }

func testAudioFile() string { return os.Getenv("KOTEQ_TEST_AUDIO") }

func openApp(url string) bool { fmt.Println(url); return true }

func openDefault(url string) { fmt.Println(url) }

func fatal(msg string) { fmt.Fprintln(os.Stderr, msg) }
