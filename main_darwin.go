//go:build darwin && !macsetup

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

//go:embed launcher_mac.applescript
var launcherScript string

var engineSelfTest bool

type macMessage struct {
	Status string `json:"status,omitempty"`
	Done   bool   `json:"done,omitempty"`
	Error  string `json:"error,omitempty"`
}

func init() {
	if !engineSelfTest {
		return
	}
	root, err := os.MkdirTemp("", "homecraft-client-smoke-")
	if err != nil {
		failMac(err)
	}
	defer os.RemoveAll(root)
	java, vanilla, modded, libs, err := prepare(root, reportStatus)
	if err != nil {
		failMac(err)
	}
	if err = installMods(root); err != nil {
		failMac(err)
	}
	a, err := gameArgs(root, "Example", "127.0.0.1:1", "4", "osx", runtime.GOARCH, vanilla, modded, libs)
	if err != nil {
		failMac(err)
	}
	a = append(a, "--quickPlayMultiplayer", "127.0.0.1:1")
	if err = javaRun(root, java, "minecraft.log", a...); err != nil {
		failMac(err)
	}
	_ = json.NewEncoder(os.Stdout).Encode(macMessage{Done: true})
	os.Exit(0)
}

func reportStatus(s string) { _ = json.NewEncoder(os.Stdout).Encode(macMessage{Status: s}) }

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Start Homecraft Launcher.app.")
		os.Exit(2)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		failMac(err)
	}
	root := filepath.Join(home, "Library", "Application Support", "HomecraftLauncher")
	if os.Args[1] == "--play" || os.Args[1] == "--prepare" {
		unlock, lockErr := lockRoot(root)
		if lockErr != nil {
			failMac(lockErr)
		}
		defer unlock()
	}
	switch os.Args[1] {
	case "--prepare":
		_, _, _, _, err = prepare(root, reportStatus)
	case "--play":
		if len(os.Args) == 5 {
			err = play(root, os.Args[2], os.Args[3], os.Args[4], reportStatus)
		} else {
			err = fmt.Errorf("invalid launch arguments")
		}
	case "--open-status":
		err = exec.Command("/usr/bin/open", statusURL).Start()
	case "--install":
		err = installMacLauncher(root)
	default:
		err = fmt.Errorf("unknown launcher command")
	}
	if err != nil {
		failMac(err)
	}
	_ = json.NewEncoder(os.Stdout).Encode(macMessage{Done: true})
}

func failMac(err error) {
	_ = json.NewEncoder(os.Stdout).Encode(macMessage{Done: true, Error: err.Error()})
	os.Exit(1)
}

func installMacLauncher(root string) error {
	app, err := os.Executable()
	if err != nil {
		return err
	}
	if _, err = os.Stat(filepath.Join(filepath.Dir(app), "..", "Resources", "Homecraft Launcher.applescript")); err != nil {
		bundle := filepath.Dir(filepath.Dir(filepath.Dir(app)))
		source := filepath.Join(bundle, "Resources", "Homecraft Launcher.applescript")
		return exec.Command("/usr/bin/open", source, "--args", "--install").Start()
	}
	engine := filepath.Join(root, "HomecraftEngine")
	if err = copyFile(app, engine, 0700); err != nil {
		return err
	}
	applications := filepath.Join(os.Getenv("HOME"), "Applications")
	target := filepath.Join(applications, "Homecraft Launcher.app")
	if err = os.MkdirAll(filepath.Join(target, "Contents", "MacOS"), 0755); err != nil {
		return err
	}
	if err = os.RemoveAll(target); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(target, "Contents", "MacOS"), 0755); err != nil {
		return err
	}
	executable := filepath.Join(target, "Contents", "MacOS", "HomecraftLauncher")
	if err = copyFile(app, executable, 0755); err != nil {
		return err
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>HomecraftLauncher</string><key>CFBundleIdentifier</key><string>ru.p7z.homecraft.launcher</string><key>CFBundleName</key><string>Homecraft Launcher</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>1.0.1</string><key>LSMinimumSystemVersion</key><string>12.0</string></dict></plist>`
	if err = os.WriteFile(filepath.Join(target, "Contents", "Info.plist"), []byte(plist), 0644); err != nil {
		return err
	}
	script := filepath.Join(target, "Contents", "Resources", "Homecraft Launcher.applescript")
	if err = os.MkdirAll(filepath.Dir(script), 0755); err != nil {
		return err
	}
	if err = os.WriteFile(script, []byte(launcherScript), 0644); err != nil {
		return err
	}
	if err = exec.Command("/usr/bin/open", target).Start(); err != nil {
		return err
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err = atomicFile(dst, func(w io.Writer) error { _, e := io.Copy(w, in); return e }); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}
