// Kotequalizzer: equalizador para headset no Windows, num único .exe.
// Abre um servidor só neste PC (127.0.0.1, porta aleatória), mostra o app numa janela do Edge
// e grava a configuração do Equalizer APO. Se o APO faltar, baixa do site oficial e instala.
package main

import (
	"bufio"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
)

//go:embed index.html
var page []byte

//go:embed audio.ps1
var audioScript string

const apoVersion = "1.4.2"

var (
	token    string
	lastPing atomic.Int64
	seen     atomic.Bool
	logMu    sync.Mutex
)

func logf(format string, a ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "kotequalizzer.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, a...))
}

func run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	hide(cmd)
	out, err := cmd.Output()
	return string(out), err
}

func encodePS(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		b[2*i], b[2*i+1] = byte(v), byte(v>>8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// PowerShell com o script em -EncodedCommand (UTF-16LE em base64), sem janela.
func powershell(script string) error {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePS(script))
	hide(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(strings.ToLower(msg), "cancel") {
			return errors.New("o pedido de administrador foi recusado")
		}
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

var regSZ = regexp.MustCompile(`(?m)REG_SZ\s+(.+?)\s*$`)

func regValue(key, name string) string {
	out, err := run("reg", "query", key, "/v", name)
	if err != nil {
		return ""
	}
	if m := regSZ.FindStringSubmatch(out); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func apoDir() string {
	if d := testApoDir(); d != "" {
		return d
	}
	var c []string
	if p := regValue(`HKLM\SOFTWARE\EqualizerAPO`, "InstallPath"); p != "" {
		c = append(c, filepath.Join(p, "config"))
	}
	c = append(c, `C:\Program Files\EqualizerAPO\config`, `C:\Program Files (x86)\EqualizerAPO\config`)
	for _, d := range c {
		if exists(filepath.Join(d, "config.txt")) {
			return d
		}
	}
	return ""
}

var vdfPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)

func cs2Dir() string {
	steam := regValue(`HKCU\Software\Valve\Steam`, "SteamPath")
	if steam == "" {
		return ""
	}
	steam = filepath.Clean(strings.ReplaceAll(steam, "/", `\`))
	libs := []string{steam}
	if b, err := os.ReadFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf")); err == nil {
		for _, m := range vdfPath.FindAllStringSubmatch(string(b), -1) {
			libs = append(libs, strings.ReplaceAll(m[1], `\\`, `\`))
		}
	}
	for _, l := range libs {
		d := filepath.Join(l, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
		if exists(d) {
			return d
		}
	}
	return ""
}

func dataDirs() []string {
	home, _ := os.UserHomeDir()
	d := []string{filepath.Join(home, "AppData", "Roaming", "EqualizadorHeadset")}
	if a := os.Getenv("APPDATA"); a != "" {
		d = append(d, filepath.Join(a, "EqualizadorHeadset"))
	}
	return d
}

// Só deixa ler e gravar nos dados do app, na pasta de config do APO e no arquivo de áudio do CS2.
func safePath(p string) (string, error) {
	if p == "" {
		return "", errors.New("caminho vazio")
	}
	if filepath.Separator == '/' {
		p = strings.ReplaceAll(p, `\`, "/")
	}
	if strings.HasPrefix(p, "~") {
		home, _ := os.UserHomeDir()
		p = home + p[1:]
	}
	p, err := filepath.Abs(filepath.Clean(p))
	if err != nil {
		return "", err
	}
	roots := dataDirs()
	if a := apoDir(); a != "" {
		roots = append(roots, a)
	}
	if c := cs2Dir(); c != "" {
		roots = append(roots, filepath.Join(c, "kotequalizzer_audio.cfg"))
	}
	lp := strings.ToLower(p)
	for _, r := range roots {
		r = strings.ToLower(strings.TrimRight(filepath.Clean(r), `\/`))
		if lp == r || strings.HasPrefix(lp, r+string(filepath.Separator)) {
			return p, nil
		}
	}
	return "", fmt.Errorf("caminho fora das pastas do Kotequalizzer: %s", p)
}

// ---------- instalação do Equalizer APO ----------

type installState struct {
	Phase string `json:"phase"` // idle, downloading, installing, done, error
	Got   int64  `json:"got"`
	Total int64  `json:"total"`
	Error string `json:"error,omitempty"`
}

var (
	instMu sync.Mutex
	inst   = installState{Phase: "idle"}
)

func setInst(f func(*installState)) { instMu.Lock(); f(&inst); instMu.Unlock() }
func getInst() installState         { instMu.Lock(); defer instMu.Unlock(); return inst }

type counter struct {
	r io.Reader
}

func (c *counter) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	setInst(func(s *installState) { s.Got += int64(n) })
	return n, err
}

func apoFile() string {
	arch := "x64"
	if strings.EqualFold(os.Getenv("PROCESSOR_ARCHITECTURE"), "ARM64") || strings.EqualFold(os.Getenv("PROCESSOR_ARCHITEW6432"), "ARM64") {
		arch = "ARM64"
	}
	return "EqualizerAPO-" + arch + "-" + apoVersion + ".exe"
}

func download(dst string) error {
	name := apoFile()
	urls := []string{
		"https://downloads.sourceforge.net/project/equalizerapo/" + apoVersion + "/" + name,
		"https://sourceforge.net/projects/equalizerapo/files/" + apoVersion + "/" + name + "/download",
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	var last error
	for _, u := range urls {
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("User-Agent", "Wget/1.21 (Kotequalizzer)")
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			last = fmt.Errorf("o site respondeu %d", resp.StatusCode)
			continue
		}
		setInst(func(s *installState) { s.Got, s.Total = 0, resp.ContentLength })
		f, err := os.Create(dst)
		if err != nil {
			resp.Body.Close()
			return err
		}
		_, err = io.Copy(f, &counter{resp.Body})
		resp.Body.Close()
		f.Close()
		if err != nil {
			last = err
			continue
		}
		// Confere se veio um programa do Windows de tamanho plausível, e não uma página.
		b, _ := os.ReadFile(dst)
		if len(b) < 2_000_000 || b[0] != 'M' || b[1] != 'Z' {
			last = errors.New("o arquivo baixado não é o instalador do Equalizer APO")
			continue
		}
		return nil
	}
	if last == nil {
		last = errors.New("não deu para baixar")
	}
	return last
}

func installApo() {
	defer func() {
		if r := recover(); r != nil {
			setInst(func(s *installState) { s.Phase, s.Error = "error", fmt.Sprint(r) })
		}
	}()
	dst := filepath.Join(os.TempDir(), apoFile())
	setInst(func(s *installState) { *s = installState{Phase: "downloading"} })
	if err := download(dst); err != nil {
		logf("download: %v", err)
		setInst(func(s *installState) {
			s.Phase, s.Error = "error", "Não deu para baixar o Equalizer APO: "+err.Error()
		})
		return
	}
	setInst(func(s *installState) { s.Phase = "installing" })
	// O instalador oficial aceita /S para instalar sem telas. O Windows pede confirmação de administrador.
	if err := powershell("$p = Start-Process -FilePath " + psQuote(dst) + " -ArgumentList '/S' -Verb RunAs -Wait -PassThru; exit $p.ExitCode"); err != nil {
		logf("install: %v", err)
		setInst(func(s *installState) { s.Phase, s.Error = "error", "A instalação não terminou: "+err.Error() })
		return
	}
	os.Remove(dst)
	setInst(func(s *installState) { s.Phase = "done" })
}

// ---------- dispositivo de áudio em uso ----------

type audioInfo struct {
	State string `json:"state"` // starting, ok, none, error
	ID    string `json:"id"`
	Name  string `json:"name"`
}

var (
	audioMu  sync.Mutex
	audioCur = audioInfo{State: "starting"}
)

func setAudio(a audioInfo) { audioMu.Lock(); audioCur = a; audioMu.Unlock() }
func getAudio() audioInfo  { audioMu.Lock(); defer audioMu.Unlock(); return audioCur }

// Um PowerShell escondido pergunta ao Windows qual é a saída de som padrão e avisa quando muda.
func audioWatch() {
	if f := testAudioFile(); f != "" {
		for range time.Tick(500 * time.Millisecond) {
			if b, err := os.ReadFile(f); err == nil {
				if p := strings.SplitN(strings.TrimSpace(string(b)), "|", 2); len(p) == 2 {
					setAudio(audioInfo{State: "ok", ID: p[0], Name: p[1]})
				}
			}
		}
	}
	for tries := 0; tries < 20; tries++ {
		script := strings.Replace(audioScript, "__PPID__", fmt.Sprint(os.Getpid()), 1)
		cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePS(script))
		hide(cmd)
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			logf("audio: %v", err)
			setAudio(audioInfo{State: "error"})
			time.Sleep(15 * time.Second)
			continue
		}
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			switch {
			case line == "NONE":
				setAudio(audioInfo{State: "none"})
			case line == "ERR":
				setAudio(audioInfo{State: "error"})
			default:
				parts := strings.SplitN(line, "|", 2)
				if len(parts) != 2 {
					continue
				}
				id, e1 := base64.StdEncoding.DecodeString(parts[0])
				name, e2 := base64.StdEncoding.DecodeString(parts[1])
				if e1 == nil && e2 == nil {
					setAudio(audioInfo{State: "ok", ID: string(id), Name: string(name)})
				}
			}
		}
		cmd.Wait()
		logf("audio: vigia parou, reiniciando")
		setAudio(audioInfo{State: "error"})
		time.Sleep(10 * time.Second)
	}
}

// ---------- API ----------

type apiReq struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Path2 string `json:"path2"`
	Data  string `json:"data"`
}

func api(path string, req apiReq) (any, error) {
	switch path {
	case "/api/ping":
		return map[string]any{"ok": true}, nil
	case "/api/apo":
		d := apoDir()
		if d == "" {
			return map[string]any{"dir": nil}, nil
		}
		return map[string]any{"dir": d}, nil
	case "/api/cs2":
		d := cs2Dir()
		if d == "" {
			return map[string]any{"dir": nil}, nil
		}
		return map[string]any{"dir": d}, nil
	case "/api/procs":
		out, _ := run("tasklist", "/fo", "csv", "/nh")
		set := map[string]bool{}
		for _, l := range strings.Split(out, "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, `"`) {
				if i := strings.Index(l[1:], `"`); i > 0 {
					set[strings.ToLower(l[1:1+i])] = true
				}
			}
		}
		list := make([]string, 0, len(set))
		for k := range set {
			list = append(list, k)
		}
		sort.Strings(list)
		return map[string]any{"list": list}, nil
	case "/api/audio":
		return getAudio(), nil
	case "/api/apo/install":
		if p := getInst().Phase; p != "downloading" && p != "installing" {
			go installApo()
		}
		return map[string]any{"ok": true}, nil
	case "/api/apo/progress":
		return getInst(), nil
	case "/api/grant":
		d := apoDir()
		if d == "" {
			return nil, errors.New("Equalizer APO não encontrado")
		}
		if err := powershell("Start-Process -FilePath 'icacls.exe' -ArgumentList " + psQuote(`"`+d+`" /grant *S-1-5-32-545:(OI)(CI)M`) + " -Verb RunAs -Wait"); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "/api/configurator":
		d := apoDir()
		exe := `C:\Program Files\EqualizerAPO\Configurator.exe`
		if d != "" {
			exe = filepath.Join(filepath.Dir(d), "Configurator.exe")
		}
		if !exists(exe) {
			return nil, errors.New("Configurator do Equalizer APO não encontrado")
		}
		go func() {
			if err := powershell("Start-Process -FilePath " + psQuote(exe) + " -Verb RunAs"); err != nil {
				logf("configurator: %v", err)
			}
		}()
		return map[string]any{"ok": true}, nil
	case "/api/fs":
		p, err := safePath(req.Path)
		if err != nil {
			return nil, err
		}
		switch req.Op {
		case "read":
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			return map[string]any{"data": string(b)}, nil
		case "write":
			if err := os.WriteFile(p, []byte(req.Data), 0o644); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true}, nil
		case "exists":
			return map[string]any{"ok": exists(p)}, nil
		case "copy":
			p2, err := safePath(req.Path2)
			if err != nil {
				return nil, err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(p2, b, 0o644); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true}, nil
		case "mkdir":
			if err := os.MkdirAll(p, 0o755); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true}, nil
		}
		return nil, fmt.Errorf("operação desconhecida: %s", req.Op)
	}
	return nil, fmt.Errorf("endereço desconhecido: %s", path)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func openWindow(url string) {
	if openApp(url) {
		return
	}
	logf("abrindo no navegador padrão")
	openDefault(url)
}

func main() {
	tb := make([]byte, 16)
	rand.Read(tb)
	token = hex.EncodeToString(tb)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		logf("listen: %v", err)
		fatal("Não deu para abrir o Kotequalizzer: " + err.Error())
		return
	}
	port := ln.Addr().(*net.TCPAddr).Port
	host := fmt.Sprintf("127.0.0.1:%d", port)
	lastPing.Store(time.Now().Unix())

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "host inválido", 403)
			return
		}
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(page)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.Header.Get("X-Token") != token {
			writeJSON(w, 403, map[string]string{"error": "código de acesso inválido"})
			return
		}
		lastPing.Store(time.Now().Unix())
		seen.Store(true)
		var req apiReq
		if r.Body != nil {
			json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&req)
		}
		res, err := api(r.URL.Path, req)
		if err != nil {
			logf("%s: %v", r.URL.Path, err)
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, res)
	})

	// Fecha sozinho quando a janela fica fechada por um tempo.
	go func() {
		for range time.Tick(5 * time.Second) {
			idle := time.Now().Unix() - lastPing.Load()
			busy := getInst().Phase == "downloading" || getInst().Phase == "installing"
			if !busy && ((seen.Load() && idle > 150) || (!seen.Load() && idle > 180)) {
				logf("encerrado por inatividade")
				os.Exit(0)
			}
		}
	}()

	url := fmt.Sprintf("http://%s/?t=%s", host, token)
	logf("iniciado em %s", host)
	go audioWatch()
	go openWindow(url)
	if err := http.Serve(ln, mux); err != nil {
		logf("serve: %v", err)
	}
}
