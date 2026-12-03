//go:build !macsetup

package main

import (
	"archive/zip"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	mc               = "1.21.1"
	neo              = "21.1.268"
	neoID            = "neoforge-" + neo
	server           = "homecraft.p7z.ru"
	serverWorld      = "vivo-figurine.tun.ply.gg"
	legacyServer     = "192.168.1.149:25565"
	statusURL        = "https://millida.net/tools/status-servera"
	installerHash    = "616fbe33217edd12e7a74b0264176efa831a1cdd"
	macJavaArmURL    = "https://github.com/adoptium/temurin21-binaries/releases/download/jdk-21.0.13.1%2B2/OpenJDK21U-jre_aarch64_mac_hotspot_21.0.13.1_2.tar.gz"
	macJavaArmHash   = "848feb1906c7de79de4f8391636042193fbd46eff86e26299506c4656f62c260"
	macJavaIntelURL  = "https://github.com/adoptium/temurin21-binaries/releases/download/jdk-21.0.13%2B9/OpenJDK21U-jre_x64_mac_hotspot_21.0.13_9.tar.gz"
	macJavaIntelHash = "c909674b1c10c261b9a3fb7e9c0efebd303e33f88a4fe84be7135b5e2d711f89"
	javaURL          = "https://github.com/adoptium/temurin21-binaries/releases/download/jdk-21.0.13%2B9/OpenJDK21U-jre_x64_windows_hotspot_21.0.13_9.zip"
	javaHash         = "2332c0b4cff6bed722da3567c91d5e47568bcba863fa4945d0a8d6fc76158628"
)

// packURL — var (а не const), чтобы тесты подменяли адрес pack.json.
var packURL = "https://raw.githubusercontent.com/albert-moskow/Homecraft/main/pack.json"

type artifact struct {
	URL, SHA1, Path, ID string
	Size                int64
}
type rule struct {
	Action   string
	OS       struct{ Name, Arch, Version string }
	Features map[string]bool
}
type library struct {
	Name      string
	Rules     []rule
	Downloads struct{ Artifact artifact }
}
type version struct {
	MainClass  string
	Arguments  struct{ JVM, Game []json.RawMessage }
	AssetIndex artifact
	Downloads  map[string]artifact
	Libraries  []library
	Logging    struct {
		Client struct {
			Argument string
			File     artifact
		}
	}
}
type download struct {
	Path, URL, Hash string
	Size            int64
}

var httpClient = &http.Client{Timeout: 8 * time.Minute}
var nickname = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)

func validFile(path, sum string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var h hash.Hash
	switch len(sum) {
	case 40:
		h = sha1.New()
	case 64:
		h = sha256.New()
	default:
		return false
	}
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == sum
}

func atomicFile(path string, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func fetch(d download) error {
	if validFile(d.Path, d.Hash) {
		return nil
	}
	if !strings.HasPrefix(d.URL, "https://") || (len(d.Hash) != 40 && len(d.Hash) != 64) {
		return errors.New("invalid download manifest")
	}
	for attempt := 0; ; attempt++ {
		err := atomicFile(d.Path, func(w io.Writer) error {
			r, err := httpClient.Get(d.URL)
			if err != nil {
				return err
			}
			defer r.Body.Close()
			if r.StatusCode != 200 {
				return fmt.Errorf("HTTP %d", r.StatusCode)
			}
			var h hash.Hash = sha1.New()
			if len(d.Hash) == 64 {
				h = sha256.New()
			}
			limit := d.Size
			if limit <= 0 {
				limit = 500 << 20
			}
			n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(r.Body, limit+1))
			if err != nil {
				return err
			}
			if n > limit || (d.Size > 0 && n != d.Size) || hex.EncodeToString(h.Sum(nil)) != d.Hash {
				return errors.New("download checksum or length mismatch")
			}
			return nil
		})
		if err == nil {
			return nil
		}
		if attempt == 2 {
			return fmt.Errorf("%s: %w", d.URL, err)
		}
		time.Sleep(time.Duration(attempt+1) * time.Second)
	}
}

func downloadAll(items []download) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	next := 0
	for range min(12, len(items)) {
		wg.Go(func() {
			for {
				mu.Lock()
				if first != nil || next == len(items) {
					mu.Unlock()
					return
				}
				item := items[next]
				next++
				mu.Unlock()
				if err := fetch(item); err != nil {
					mu.Lock()
					if first == nil {
						first = err
					}
					mu.Unlock()
					return
				}
			}
		})
	}
	wg.Wait()
	return first
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// writeJSON сохраняет настройки атомарно, чтобы не оставить битый файл при сбое.
func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return atomicFile(path, func(w io.Writer) error { _, e := w.Write(b); return e })
}

func dl(root, path string, a artifact) download {
	return download{filepath.Join(root, filepath.FromSlash(path)), a.URL, a.SHA1, a.Size}
}

func unpack(files []*zip.File, root string, selectPath func(string) string) error {
	for _, f := range files {
		if f.FileInfo().IsDir() {
			continue
		}
		rel := selectPath(f.Name)
		if rel == "" {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(rel)) || strings.ContainsAny(rel, `\:`) || !f.Mode().IsRegular() {
			return fmt.Errorf("unsafe archive entry: %q", f.Name)
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		err := atomicFile(path, func(w io.Writer) error {
			r, e := f.Open()
			if e != nil {
				return e
			}
			defer r.Close()
			_, e = io.Copy(w, r)
			return e
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func extractNatives(libs []artifact, root string) error {
	for _, a := range libs {
		if !strings.Contains(a.Path, "/natives-") {
			continue
		}
		z, err := zip.OpenReader(filepath.Join(root, "libraries", filepath.FromSlash(a.Path)))
		if err != nil {
			return err
		}
		for _, f := range z.File {
			if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "META-INF/") {
				continue
			}
			name := filepath.Base(filepath.Clean(filepath.FromSlash(f.Name)))
			if !strings.HasSuffix(name, ".dll") && !strings.HasSuffix(name, ".dylib") && !strings.HasSuffix(name, ".jnilib") && !strings.HasSuffix(name, ".so") {
				continue
			}
			if !filepath.IsLocal(name) || strings.ContainsAny(name, `\\:`) || !f.Mode().IsRegular() {
				z.Close()
				return fmt.Errorf("unsafe native archive entry: %q", f.Name)
			}
			if err := unpack([]*zip.File{f}, filepath.Join(root, "natives"), func(string) string { return name }); err != nil {
				z.Close()
				return err
			}
		}
		if err = z.Close(); err != nil {
			return err
		}
	}
	return nil
}

func installJava(root string) (string, error) {
	if runtime.GOOS == "darwin" {
		return installMacJava(root)
	}
	runtimeDir := filepath.Join(root, "java21-21.0.13+9")
	java := filepath.Join(runtimeDir, "bin", "java.exe")
	if _, err := os.Stat(java); err == nil {
		return java, nil
	}
	zpath := filepath.Join(root, "cache", "java21.zip")
	if err := fetch(download{zpath, javaURL, javaHash, 0}); err != nil {
		return "", err
	}
	z, err := zip.OpenReader(zpath)
	if err != nil {
		return "", err
	}
	defer z.Close()
	stage, err := os.MkdirTemp(root, ".java-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	err = unpack(z.File, stage, func(s string) string { _, rel, _ := strings.Cut(s, "/"); return rel })
	if err != nil {
		return "", err
	}
	if _, err = os.Stat(filepath.Join(stage, "bin", "java.exe")); err != nil {
		return "", err
	}
	return java, os.Rename(stage, runtimeDir)
}

func allow(rules []rule, osName, arch string, features map[string]bool) bool {
	ok := len(rules) == 0
	for _, r := range rules {
		if (r.OS.Name != "" && r.OS.Name != osName) || (r.OS.Arch != "" && r.OS.Arch != arch) || r.OS.Version != "" {
			continue
		}
		match := true
		for k, v := range r.Features {
			if features[k] != v {
				match = false
				break
			}
		}
		if match {
			ok = r.Action == "allow"
		}
	}
	return ok
}

func argsFrom(items []json.RawMessage, osName, arch string, features map[string]bool) ([]string, error) {
	var out []string
	for _, raw := range items {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			out = append(out, s)
			continue
		}
		var entry struct {
			Rules []rule
			Value json.RawMessage
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, err
		}
		if !allow(entry.Rules, osName, arch, features) {
			continue
		}
		if json.Unmarshal(entry.Value, &s) == nil {
			out = append(out, s)
			continue
		}
		var a []string
		if err := json.Unmarshal(entry.Value, &a); err != nil {
			return nil, err
		}
		out = append(out, a...)
	}
	return out, nil
}

func libraries(base, loader []library, osName, arch string) []artifact {
	// NeoForge carries replacements for some vanilla dependencies. Prefer its coordinates.
	seen := map[string]bool{}
	var out []artifact
	for _, l := range append(append([]library{}, loader...), base...) {
		if !allow(l.Rules, osName, arch, nil) {
			continue
		}
		parts := strings.Split(l.Name, ":")
		if len(parts) < 3 {
			continue
		}
		if len(parts) > 3 && strings.HasPrefix(parts[3], "natives-") {
			c := parts[3]
			if (strings.HasSuffix(c, "-arm64") && arch != "arm64") || (strings.HasSuffix(c, "-x86") && arch != "x86") || (arch == "arm64" && !strings.HasSuffix(c, "-arm64") && osName == "osx") {
				continue
			}
		}
		key := strings.Join(parts[:2], ":") + ":" + strings.Join(parts[3:], ":")
		if !seen[key] && l.Downloads.Artifact.Path != "" {
			out = append(out, l.Downloads.Artifact)
			seen[key] = true
		}
	}
	return out
}

func setup(root, java, osName, arch string, status func(string)) (version, version, []artifact, error) {
	var vanilla, modded version
	var libs []artifact
	if err := os.MkdirAll(root, 0700); err != nil {
		return vanilla, modded, nil, err
	}
	status("Загрузка Minecraft 1.21.1…")
	vdir := filepath.Join(root, "versions", mc)
	baseJSON := filepath.Join(vdir, mc+".json")
	baseHash := "ff7ef54488da4a711f3c8a781a9f79105bbe801a"
	if err := fetch(download{baseJSON, "https://piston-meta.mojang.com/v1/packages/" + baseHash + "/" + mc + ".json", baseHash, 0}); err != nil {
		return vanilla, modded, nil, err
	}
	if err := readJSON(baseJSON, &vanilla); err != nil {
		return vanilla, modded, nil, err
	}
	client := vanilla.Downloads["client"]
	if err := fetch(dl(vdir, mc+".jar", client)); err != nil {
		return vanilla, modded, nil, err
	}
	status("Установка NeoForge 21.1.268…")
	neoJSON := filepath.Join(root, "versions", neoID, neoID+".json")
	marker := filepath.Join(root, "versions", neoID, "homecraft-installed")
	if _, err := os.Stat(marker); err != nil || readJSON(neoJSON, &modded) != nil {
		installer := filepath.Join(root, "cache", neoID+"-installer.jar")
		if err := fetch(download{installer, "https://maven.neoforged.net/releases/net/neoforged/neoforge/" + neo + "/" + neoID + "-installer.jar", installerHash, 0}); err != nil {
			return vanilla, modded, nil, err
		}
		profile := filepath.Join(root, "launcher_profiles.json")
		if _, err := os.Stat(profile); errors.Is(err, os.ErrNotExist) {
			if err = os.WriteFile(profile, []byte(`{"profiles":{}}`), 0600); err != nil {
				return vanilla, modded, nil, err
			}
		}
		if err := javaRun(root, java, "neoforge-install.log", "-jar", installer, "--install-client", root); err != nil {
			return vanilla, modded, nil, err
		}
		if err := readJSON(neoJSON, &modded); err != nil {
			return vanilla, modded, nil, fmt.Errorf("NeoForge profile: %w", err)
		}
		if err := os.WriteFile(marker, []byte(neo), 0600); err != nil {
			return vanilla, modded, nil, err
		}
	}
	status("Загрузка библиотек, звуков и ресурсов…")
	libs = libraries(vanilla.Libraries, modded.Libraries, osName, arch)
	var jobs []download
	for _, a := range libs {
		jobs = append(jobs, dl(root, "libraries/"+a.Path, a))
	}
	if a := vanilla.Logging.Client.File; a.ID != "" {
		jobs = append(jobs, dl(root, "assets/log_configs/"+a.ID, a))
	}
	idx := "assets/indexes/" + vanilla.AssetIndex.ID + ".json"
	if err := fetch(dl(root, idx, vanilla.AssetIndex)); err != nil {
		return vanilla, modded, nil, err
	}
	var assets struct {
		Objects map[string]struct {
			Hash string
			Size int64
		}
	}
	if err := readJSON(filepath.Join(root, idx), &assets); err != nil {
		return vanilla, modded, nil, err
	}
	seen := map[string]bool{}
	for _, a := range assets.Objects {
		if len(a.Hash) != 40 {
			return vanilla, modded, nil, errors.New("invalid asset hash")
		}
		if seen[a.Hash] {
			continue
		}
		seen[a.Hash] = true
		key := a.Hash[:2] + "/" + a.Hash
		jobs = append(jobs, download{filepath.Join(root, "assets", "objects", key), "https://resources.download.minecraft.net/" + key, a.Hash, a.Size})
	}
	return vanilla, modded, libs, downloadAll(jobs)
}

func javaRun(root, java, logName string, args ...string) error {
	logPath := filepath.Join(root, logName)
	log, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(java, args...)
	cmd.Dir = root
	cmd.Stdout = log
	cmd.Stderr = log
	hideConsole(cmd)
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w. Журнал: %s", filepath.Base(java), err, logPath)
	}
	return nil
}

func gameArgs(root, user, address, memory, osName, arch string, vanilla, modded version, libs []artifact) ([]string, error) {
	game := filepath.Join(root, "game")
	lib := filepath.Join(root, "libraries")
	natives := filepath.Join(root, "natives")
	if err := os.MkdirAll(natives, 0700); err != nil {
		return nil, err
	}
	if err := extractNatives(libs, root); err != nil {
		return nil, err
	}
	features := map[string]bool{"has_quick_plays_support": true, "is_quick_play_multiplayer": true}
	sep := string(os.PathListSeparator)
	cp := make([]string, 0, len(libs))
	for _, a := range libs {
		if strings.Contains(a.Path, "/natives-") {
			continue
		}
		cp = append(cp, filepath.Join(lib, filepath.FromSlash(a.Path)))
	}
	u := md5.Sum([]byte("OfflinePlayer:" + user))
	u[6] = (u[6] & 15) | 48
	u[8] = (u[8] & 63) | 128
	vars := map[string]string{
		"natives_directory": natives, "launcher_name": "Homecraft", "launcher_version": "1.0.0", "classpath": strings.Join(cp, sep), "classpath_separator": sep, "library_directory": lib,
		"auth_player_name": user, "version_name": neoID, "game_directory": game, "assets_root": filepath.Join(root, "assets"), "assets_index_name": vanilla.AssetIndex.ID, "auth_uuid": hex.EncodeToString(u[:]), "auth_access_token": "0", "clientid": "0", "auth_xuid": "0", "user_type": "legacy", "version_type": "Homecraft", "quickPlayPath": "log/quickplay.json", "quickPlayMultiplayer": address,
	}
	repl := regexp.MustCompile(`\$\{([^}]+)\}`)
	var missing string
	expand := func(s string) string {
		return repl.ReplaceAllStringFunc(s, func(token string) string {
			v, ok := vars[token[2:len(token)-1]]
			if !ok {
				missing = token
			}
			return v
		})
	}
	args := []string{"-Xms1G", "-Xmx" + memory + "G"}
	for _, v := range []version{vanilla, modded} {
		a, err := argsFrom(v.Arguments.JVM, osName, arch, features)
		if err != nil {
			return nil, err
		}
		args = append(args, a...)
	}
	if l := vanilla.Logging.Client; l.File.ID != "" {
		args = append(args, strings.ReplaceAll(l.Argument, "${path}", filepath.Join(root, "assets", "log_configs", l.File.ID)))
	}
	if modded.MainClass == "" {
		return nil, errors.New("NeoForge main class missing")
	}
	args = append(args, modded.MainClass)
	for _, v := range []version{vanilla, modded} {
		a, err := argsFrom(v.Arguments.Game, osName, arch, features)
		if err != nil {
			return nil, err
		}
		args = append(args, a...)
	}
	for i, s := range args {
		args[i] = expand(s)
	}
	if missing != "" {
		return nil, fmt.Errorf("unknown launch variable %s", missing)
	}
	return args, nil
}

// modPack — содержимое pack.json из репозитория albert-moskow/Homecraft.
// Архитектура (notessa, решение 2026-12-03): ПК-лаунчер не носит моды в себе,
// а докачивает их из репозитория; AutoModpack используется только на Android.
type modPack struct {
	Version          string `json:"version"`
	MinecraftVersion string `json:"minecraftVersion"`
	NeoForgeVersion  string `json:"neoForgeVersion"`
	Files            []struct {
		Path string `json:"path"`
		URL  string `json:"url"`
		SHA1 string `json:"sha1"`
		Size int64  `json:"size"`
	} `json:"files"`
}

func loadPack() (modPack, error) {
	var p modPack
	r, err := httpClient.Get(packURL)
	if err != nil {
		return p, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return p, fmt.Errorf("pack.json: HTTP %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("pack.json: %w", err)
	}
	if p.MinecraftVersion != mc || p.NeoForgeVersion != neo {
		return p, fmt.Errorf("pack.json рассчитан на %s + NeoForge %s, лаунчер ставит %s + %s — обновите pack.json в репозитории Homecraft",
			p.MinecraftVersion, p.NeoForgeVersion, mc, neo)
	}
	for _, f := range p.Files {
		dir, base := path.Dir(f.Path), path.Base(f.Path)
		allowed := (dir == "mods" && strings.HasSuffix(base, ".jar")) ||
			(dir == "resourcepacks" && strings.HasSuffix(base, ".zip")) ||
			(dir == "." && base == "servers.dat")
		if !filepath.IsLocal(filepath.FromSlash(f.Path)) || strings.ContainsAny(f.Path, `\:`) || !allowed {
			return p, fmt.Errorf("unsafe pack entry: %q", f.Path)
		}
		// Правило проекта: AutoModpack в PC-сборке запрещён.
		if strings.Contains(strings.ToLower(base), "automodpack") {
			return p, fmt.Errorf("AutoModpack jar в pack.json запрещён: %q", f.Path)
		}
	}
	return p, nil
}

// syncMods приводит game/mods к состоянию pack.json: докачивает отсутствующие
// и изменившиеся JAR (по SHA-1), удаляет всё лишнее — в том числе AutoModpack
// и моды из старых комплектов (Sable, Let it Walk).
func syncMods(root string, status func(string)) error {
	p, err := loadPack()
	if err != nil {
		return err
	}
	var jobs []download
	listed := map[string]bool{}
	for _, f := range p.Files {
		listed[path.Base(f.Path)] = true
		target := filepath.Join(root, "game", filepath.FromSlash(f.Path))
		if !validFile(target, f.SHA1) {
			jobs = append(jobs, download{Path: target, URL: f.URL, Hash: f.SHA1, Size: f.Size})
		}
	}
	if len(jobs) > 0 {
		status(fmt.Sprintf("Моды: скачать %d из %d…", len(jobs), len(p.Files)))
		if err = downloadAll(jobs); err != nil {
			return err
		}
	}
	mods := filepath.Join(root, "game", "mods")
	stale, err := filepath.Glob(filepath.Join(mods, "*.jar"))
	if err != nil {
		return err
	}
	for _, p := range stale {
		if listed[path.Base(p)] {
			continue
		}
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func play(root, user, address, memory string, status func(string)) error {
	if !nickname.MatchString(user) {
		return errors.New("Ник: от 3 до 16 букв A–Z, цифр или знаков _.")
	}
	if address == "" || strings.ContainsAny(address, " \t\r\n/\\") {
		return errors.New("Укажи адрес сервера, например homecraft.p7z.ru.")
	}
	if memory != "3" && memory != "4" && memory != "6" && memory != "8" {
		return errors.New("Допустимая память: 3, 4, 6 или 8 ГБ.")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	// Лок уже взят в точке входа (--play/--prepare); здесь он не нужен:
	// повторный захват в том же процессе на Windows даёт sharing violation.
	osName := "windows"
	if runtime.GOOS == "darwin" {
		osName = "osx"
	}
	java, vanilla, modded, libs, err := prepare(root, status)
	if err != nil {
		return err
	}
	a, err := gameArgs(root, user, address, memory, osName, runtime.GOARCH, vanilla, modded, libs)
	if err != nil {
		return err
	}
	b, err := json.Marshal(settings{user, address, memory})
	if err != nil {
		return err
	}
	if err = atomicFile(filepath.Join(root, "settings.json"), func(w io.Writer) error { _, e := w.Write(b); return e }); err != nil {
		return err
	}
	status("Minecraft запущен. Журнал: minecraft.log")
	return javaRun(root, java, "minecraft.log", a...)
}

// prepare installs the client without requiring a nickname or connecting to a server.
func prepare(root string, status func(string)) (java string, vanilla, modded version, libs []artifact, err error) {
	status("Установка Java 21…")
	java, err = installJava(root)
	if err != nil {
		return
	}
	osName := "windows"
	if runtime.GOOS == "darwin" {
		osName = "osx"
	}
	vanilla, modded, libs, err = setup(root, java, osName, runtime.GOARCH, status)
	if err != nil {
		return
	}
	// Моды сверяются с pack.json при каждом запуске: докачивается только
	// изменившееся, лишнее (AutoModpack из старых сборок) удаляется.
	if err = syncMods(root, status); err != nil {
		return
	}
	return
}

type settings struct{ User, Server, RAM string }

func (s *settings) migrateServer() {
	if s.Server == "" || s.Server == legacyServer {
		s.Server = server
	}
}

func installMacJava(root string) (string, error) {
	arch := runtime.GOARCH
	if arch != "arm64" && arch != "amd64" {
		return "", fmt.Errorf("неподдерживаемая архитектура Mac: %s", arch)
	}
	version, url, sum := "21.0.13+9", macJavaIntelURL, macJavaIntelHash
	if arch == "arm64" {
		version, url, sum = "21.0.13.1+2", macJavaArmURL, macJavaArmHash
	}
	base := filepath.Join(root, "java21-"+version)
	java := filepath.Join(base, "Contents", "Home", "bin", "java")
	if _, err := os.Stat(java); err == nil {
		return java, nil
	}
	archive := filepath.Join(root, "cache", "java21-mac.tar.gz")
	if err := fetch(download{archive, url, sum, 0}); err != nil {
		return "", err
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	r, err := exec.Command("/usr/bin/tar", "-xzf", archive, "--strip-components=1", "-C", base).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("распаковка Java: %w: %s", err, r)
	}
	if err = os.Chmod(java, 0700); err != nil {
		return "", err
	}
	return java, nil
}
