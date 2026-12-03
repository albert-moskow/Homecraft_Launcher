package main

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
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

func TestModBundle(t *testing.T) {
	z, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		t.Fatal(err)
	}
	// Правило проекта: AutoModpack в PC-сборке запрещён (ни bootstrap-JAR,
	// ни его моды) — бандл это серверный снимок mods.
	for _, f := range z.File {
		if strings.Contains(strings.ToLower(f.Name), "automodpack") {
			t.Errorf("AutoModpack jar в bundle.zip запрещён: %s", f.Name)
		}
	}
	if len(z.File) == 0 {
		t.Fatal("bundle.zip пустой")
	}
	root := t.TempDir()
	if err = installMods(root); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "game", "mods"))
	if err != nil || len(entries) != len(z.File) {
		t.Fatalf("bad install: %d (want %d) %v", len(entries), len(z.File), err)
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
	if err = installMods(root); err != nil {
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
