package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Set to yes at link time for the distributable setup executable.
var setupBuild = "no"

func sameExecutable(a, b string) bool {
	if strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) {
		return true
	}
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

func installLauncher(root, self, installed string) error {
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	unlock, err := lockRoot(root)
	if err != nil {
		return err
	}
	err = func() error {
		defer unlock()
		return atomicFile(installed, func(w io.Writer) error {
			f, err := os.Open(self)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(w, f)
			return err
		})
	}()
	if err != nil {
		return fmt.Errorf("Не удалось установить лаунчер. Закрой его, если он открыт, и повтори установку: %w", err)
	}
	shortcutErr := createShortcuts(installed)
	cmd := exec.Command(installed, "--prepare")
	cmd.Dir = root
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("Лаунчер установлен, но не открылся: %w", err)
	}
	_ = cmd.Process.Release()
	if shortcutErr != nil {
		return fmt.Errorf("Лаунчер установлен, но не все ярлыки удалось создать. Запуск вручную: %s\n%w", installed, shortcutErr)
	}
	return nil
}

func createShortcuts(target string) error {
	const script = `$ErrorActionPreference = 'Stop'
$shell = New-Object -ComObject WScript.Shell
$failed = $false
foreach ($folder in @('DesktopDirectory','Programs')) {
    try {
        $dir = [Environment]::GetFolderPath($folder)
        if (-not $dir) { throw "Missing $folder" }
        $link = $shell.CreateShortcut((Join-Path $dir 'Homecraft Launcher.lnk'))
        $link.TargetPath = $env:HOMECRAFT_SHORTCUT_TARGET
        $link.WorkingDirectory = [IO.Path]::GetDirectoryName($link.TargetPath)
        $link.Description = 'Homecraft Launcher'
        $link.Save()
    } catch { $failed = $true; [Console]::Error.WriteLine($_) }
}
if ($failed) { exit 1 }
`
	powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "HOMECRAFT_SHORTCUT_TARGET="+target)
	hideConsole(cmd)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func prepareInstalled() error {
	unlock, err := lockRoot(root)
	if err != nil {
		return err
	}
	defer unlock()
	_, _, _, _, err = prepare(root, func(s string) { events <- event{status: s} })
	return err
}
