//go:build darwin && macsetup

package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed HomecraftLauncherApp.zip
var macAppZip []byte

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		macError(err)
	}
	applications := filepath.Join(home, "Applications")
	if err = os.MkdirAll(applications, 0755); err != nil {
		macError(err)
	}
	z, err := zip.NewReader(bytes.NewReader(macAppZip), int64(len(macAppZip)))
	if err != nil {
		macError(err)
	}
	app := filepath.Join(applications, "Homecraft Launcher.app")
	if _, err = os.Stat(filepath.Join(app, "Contents", "MacOS", "HomecraftLauncher")); err == nil {
		if err = exec.Command(filepath.Join(app, "Contents", "MacOS", "HomecraftLauncher"), "--install").Start(); err != nil {
			macError(err)
		}
		return
	}
	stage, err := os.MkdirTemp(applications, ".homecraft-")
	if err != nil {
		macError(err)
	}
	defer os.RemoveAll(stage)
	for _, f := range z.File {
		name := strings.TrimPrefix(f.Name, "Homecraft Launcher.app/")
		if name == f.Name || name == "" {
			continue
		}
		if !filepath.IsLocal(name) || !f.Mode().IsRegular() {
			macError(fmt.Errorf("unsafe installer entry: %q", f.Name))
		}
		if err = extractAppFile(f, filepath.Join(stage, filepath.FromSlash(name))); err != nil {
			macError(err)
		}
	}
	if err = os.Rename(filepath.Join(stage, "Homecraft Launcher.app"), app); err != nil {
		macError(err)
	}
	launcher := filepath.Join(app, "Contents", "MacOS", "HomecraftLauncher")
	if err = exec.Command(launcher, "--install").Start(); err != nil {
		macError(err)
	}
}

func extractAppFile(f *zip.File, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	mode := os.FileMode(0644)
	if f.Mode()&0111 != 0 {
		mode = 0755
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, r)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func macError(err error) {
	fmt.Fprintln(os.Stderr, "Установка Homecraft не удалась:", err)
	fmt.Println("Нажмите Return для выхода.")
	_, _ = fmt.Scanln()
	os.Exit(1)
}
