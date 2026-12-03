package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestServerMigration(t *testing.T) {
	for old, want := range map[string]string{"": server, legacyServer: server, server: server, serverWorld: serverWorld, "custom.example:25566": "custom.example:25566"} {
		s := settings{"MyNick", old, "6"}
		s.migrateServer()
		if s.Server != want || s.User != "MyNick" || s.RAM != "6" {
			t.Errorf("migration of %q yielded %+v", old, s)
		}
	}
}

func TestJavaArchivePlatforms(t *testing.T) {
	if !strings.Contains(macJavaArmURL, "aarch64_mac") || !strings.Contains(macJavaIntelURL, "x64_mac") || len(macJavaArmHash) != 64 || len(macJavaIntelHash) != 64 {
		t.Fatal("invalid Mac Java download metadata")
	}
}

// Проверки входа выполняются до любых сетевых запросов, поэтому их можно
// тестировать на любой машине.
func TestPlayValidation(t *testing.T) {
	root := t.TempDir()
	cases := []struct{ user, address, ram, want string }{
		{"", server, "4", "Ник"},
		{"ab", server, "4", "Ник"},
		{"nick name", server, "4", "Ник"},
		{"nick-name", server, "4", "Ник"},
		{"Nick_123", "", "4", "адрес"},
		{"Nick_123", "home craft", "4", "адрес"},
		{"Nick_123", server, "5", "память"},
		{"Nick_123", server, "0", "память"},
	}
	for _, c := range cases {
		err := play(root, c.user, c.address, c.ram, func(string) {})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("play(%q,%q,%q) = %v, ожидалась ошибка про %q", c.user, c.address, c.ram, err, c.want)
		}
	}
}

// packTestServer поднимает локальный HTTPS-сервер с pack.json и JAR-файлами.
func packTestServer(t *testing.T, pack modPack, jars map[string][]byte) (url string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/pack.json", func(w http.ResponseWriter, r *http.Request) {
		b, err := json.Marshal(pack) // сериализация на каждый запрос: тест правит pack после старта сервера
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Write(b)
	})
	mux.HandleFunc("/jar/", func(w http.ResponseWriter, r *http.Request) {
		name := path.Base(r.URL.Path)
		body, ok := jars[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		sum := sha1.Sum(body)
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Write(body)
		_ = sum
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func sha1sum(b []byte) string { s := sha1.Sum(b); return hex.EncodeToString(s[:]) }

func syncModsWith(t *testing.T, root string, pack modPack, jars map[string][]byte) error {
	t.Helper()
	oldURL, oldClient := packURL, httpClient
	base := packTestServer(t, pack, jars)
	packURL = base + "/pack.json"
	httpClient = srvClient(base)
	for i := range pack.Files {
		pack.Files[i].URL = base + "/jar/" + path.Base(pack.Files[i].Path)
	}
	defer func() { packURL, httpClient = oldURL, oldClient }()
	return syncMods(root, func(string) {})
}

func srvClient(base string) *http.Client {
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, Timeout: time.Minute}
}

func mustJars(t *testing.T, names ...string) map[string][]byte {
	t.Helper()
	jars := map[string][]byte{}
	for i, n := range names {
		jars[n] = []byte("jar-body-" + strconv.Itoa(i))
	}
	return jars
}

func TestSyncMods(t *testing.T) {
	jars := mustJars(t, "sodium.jar", "modernfix.jar")
	pack := modPack{Version: "t", MinecraftVersion: mc, NeoForgeVersion: neo}
	for _, name := range []string{"sodium.jar", "modernfix.jar"} {
		pack.Files = append(pack.Files, struct {
			Path string `json:"path"`
			URL  string `json:"url"`
			SHA1 string `json:"sha1"`
			Size int64  `json:"size"`
		}{Path: "mods/" + name, SHA1: sha1sum(jars[name]), Size: int64(len(jars[name]))})
	}
	root := t.TempDir()
	if err := syncModsWith(t, root, pack, jars); err != nil {
		t.Fatal(err)
	}
	mods := filepath.Join(root, "game", "mods")
	for _, name := range []string{"sodium.jar", "modernfix.jar"} {
		b, err := os.ReadFile(filepath.Join(mods, name))
		if err != nil || !bytes.Equal(b, jars[name]) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Повторный запуск не перекачивает (файлы валидны) и не портит их.
	if err := syncModsWith(t, root, pack, jars); err != nil {
		t.Fatal(err)
	}
}

// Мусор из старых комплектов (AutoModpack, Sable, Let it Walk) вычищается.
func TestSyncModsCleansLegacy(t *testing.T) {
	jars := mustJars(t, "sodium.jar")
	pack := modPack{Version: "t", MinecraftVersion: mc, NeoForgeVersion: neo}
	pack.Files = append(pack.Files, struct {
		Path string `json:"path"`
		URL  string `json:"url"`
		SHA1 string `json:"sha1"`
		Size int64  `json:"size"`
	}{Path: "mods/sodium.jar", SHA1: sha1sum(jars["sodium.jar"]), Size: int64(len(jars["sodium.jar"]))})
	root := t.TempDir()
	mods := filepath.Join(root, "game", "mods")
	if err := os.MkdirAll(mods, 0700); err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []string{"automodpack-4.0.0.jar", "sable-neoforge-1.21.1-2.0.6.jar", "let_it_walk-0.1.5.jar"} {
		if err := os.WriteFile(filepath.Join(mods, legacy), []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := syncModsWith(t, root, pack, jars); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(mods)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "sodium.jar" {
		t.Fatalf("mods after cleanup: %v", entries)
	}
}

func TestSyncModsRejects(t *testing.T) {
	root := t.TempDir()
	// Несовпадение версии NeoForge — та самая грабля с серверным автообновлением.
	pack := modPack{MinecraftVersion: mc, NeoForgeVersion: "21.1.267"}
	if err := syncModsWith(t, root, pack, nil); err == nil {
		t.Fatal("expected version mismatch error")
	}
	// AutoModpack в pack.json запрещён.
	jars := mustJars(t, "automodpack-4.0.0.jar")
	pack2 := modPack{MinecraftVersion: mc, NeoForgeVersion: neo}
	pack2.Files = append(pack2.Files, struct {
		Path string `json:"path"`
		URL  string `json:"url"`
		SHA1 string `json:"sha1"`
		Size int64  `json:"size"`
	}{Path: "mods/automodpack-4.0.0.jar", SHA1: sha1sum(jars["automodpack-4.0.0.jar"]), Size: 1})
	if err := syncModsWith(t, root, pack2, jars); err == nil || !strings.Contains(err.Error(), "запрещён") {
		t.Fatalf("automodpack not rejected: %v", err)
	}
	// Путь вне mods/ отклоняется.
	jars3 := mustJars(t, "evil.jar")
	pack3 := modPack{MinecraftVersion: mc, NeoForgeVersion: neo}
	pack3.Files = append(pack3.Files, struct {
		Path string `json:"path"`
		URL  string `json:"url"`
		SHA1 string `json:"sha1"`
		Size int64  `json:"size"`
	}{Path: "bin/evil.jar", SHA1: sha1sum(jars3["evil.jar"]), Size: 1})
	if err := syncModsWith(t, root, pack3, jars3); err == nil {
		t.Fatal("unsafe path not rejected")
	}
}

func TestClientSetup(t *testing.T) {
	root, java := os.Getenv("HOMECRAFT_TEST_ROOT"), os.Getenv("HOMECRAFT_TEST_JAVA")
	if root == "" || java == "" {
		t.Skip("opt-in integration test")
	}
	osName := "osx"
	if runtime.GOOS == "windows" {
		osName = "windows"
	}
	if runtime.GOOS == "linux" {
		osName = "linux"
	}
	arch := runtime.GOARCH
	if os.Getenv("HOMECRAFT_TEST_WINDOWS_LIBS") == "1" {
		osName, arch = "windows", "amd64"
	}
	v, n, l, err := setup(root, java, osName, arch, func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	if err = syncMods(root, func(s string) { t.Log(s) }); err != nil {
		t.Fatal(err)
	}
	address := server
	if os.Getenv("HOMECRAFT_TEST_PLAY") == "1" {
		address = "127.0.0.1:1"
	}
	a, err := gameArgs(root, "Example", address, "4", osName, arch, v, n, l)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(a, address) || !slices.Contains(a, "cpw.mods.bootstraplauncher.BootstrapLauncher") {
		t.Fatal("incomplete launch command")
	}
	for _, x := range a {
		if strings.Contains(x, "${") {
			t.Fatalf("unexpanded: %s", x)
		}
	}
	if os.Getenv("HOMECRAFT_TEST_PLAY") == "1" {
		ctx, cancel := context.WithTimeout(context.Background(), 110*time.Second)
		defer cancel()
		log, err := os.Create(filepath.Join(root, "minecraft-smoke.log"))
		if err != nil {
			t.Fatal(err)
		}
		defer log.Close()
		cmd := exec.CommandContext(ctx, java, a...)
		cmd.Dir, cmd.Stdout, cmd.Stderr = root, log, log
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case err := <-done:
				t.Fatalf("client exited before Quick Play: %v; see %s", err, log.Name())
			case <-tick.C:
				b, _ := os.ReadFile(log.Name())
				if bytes.Contains(b, []byte("Connecting to 127.0.0.1, 1")) {
					cancel()
					<-done
					return
				}
			}
		}
	}
}
