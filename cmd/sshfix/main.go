// sshfix: настройка OpenSSH-сервера на Windows для постоянного доступа.
// Запускать от имени администратора. Делает:
//  1. ключ в C:\ProgramData\ssh\administrators_authorized_keys + правильные ACL (через SID);
//  2. тот же ключ в C:\Users\<user>\.ssh\authorized_keys;
//  3. генерацию host-ключей (ssh-keygen -A);
//  4. службу sshd: автозапуск + старт; при сбое — фолбэк на задачу планировщика.
package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const pubKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAzqmG42wfGvoZSyAele2NFOPhppdP/etb6Vc3II/U4u opencode@mac -> windows-zerotier"

func run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func step(what string, fn func() (string, error)) {
	fmt.Printf("==> %s\n", what)
	out, err := fn()
	if out != "" {
		fmt.Println(out)
	}
	if err != nil {
		fmt.Printf("    (!) сбой: %v — продолжаю\n", err)
	}
	fmt.Println()
}

func isAdmin() bool {
	// Простой признак: можем создать файл в C:\ProgramData\ssh.
	probe := `C:\ProgramData\ssh\sshfix-probe.tmp`
	f, err := os.Create(probe)
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(probe)
	return true
}

func writeKeyFile(path string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(pubKey+"\n"), 0600); err != nil {
		return "", err
	}
	return "записан " + path, nil
}

func port22Open() bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:22", 2*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func main() {
	fmt.Println("=== sshfix: настройка SSH-доступа для Homecraft ===")
	fmt.Println()

	if !isAdmin() {
		fmt.Println("НЕТ ПРАВ АДМИНИСТРАТОРА.")
		fmt.Println("Закрой это окно, найди sshfix.exe, щёлкни правой кнопкой ->")
		fmt.Println("\"Запуск от имени администратора\".")
		wait()
		return
	}

	openSSH := `C:\Windows\System32\OpenSSH`

	// 1. Ключ для администраторской учётки + ACL через SID (не зависит от языка Windows).
	step("Ключ в administrators_authorized_keys", func() (string, error) {
		msg, err := writeKeyFile(`C:\ProgramData\ssh\administrators_authorized_keys`)
		if err != nil {
			return msg, err
		}
		out, err2 := run("icacls",
			`C:\ProgramData\ssh\administrators_authorized_keys`,
			"/inheritance:r", "/grant", "*S-1-5-18:F", "/grant", "*S-1-5-32-544:F")
		return msg + "\n" + out, err2
	})

	// 2. Ключ и в пользовательский authorized_keys — на случай, если pc не в группе «Администраторы».
	home := os.Getenv("USERPROFILE")
	step("Ключ в пользовательский authorized_keys", func() (string, error) {
		msg, err := writeKeyFile(filepath.Join(home, ".ssh", "authorized_keys"))
		if err != nil {
			return msg, err
		}
		out, _ := run("icacls", filepath.Join(home, ".ssh", "authorized_keys"),
			"/inheritance:r", "/grant", fmt.Sprintf("*%s:F", os.Getenv("USERNAME")))
		return msg + "\n" + out, nil
	})

	// 3. Host-ключи: их отсутствие — частая причина падения службы с ошибкой 1067.
	step("Генерация host-ключей (ssh-keygen -A)", func() (string, error) {
		return run(filepath.Join(openSSH, "ssh-keygen.exe"), "-A")
	})

	// 4. Служба sshd: автозапуск и старт. Перед стартом убиваем ручные sshd,
	// чтобы порт 22 был свободен.
	step("Остановка ручных sshd (если есть)", func() (string, error) {
		out, err := run("taskkill", "/F", "/IM", "sshd.exe")
		if err != nil && strings.Contains(out, "не найден") {
			return "ручных sshd нет", nil
		}
		return out, nil
	})

	step("Служба sshd: autostart + запуск", func() (string, error) {
		out1, err1 := run("sc.exe", "config", "sshd", "start=", "auto")
		out2, err2 := run("sc.exe", "start", "sshd")
		return out1 + "\n" + out2, firstErr(err1, err2)
	})

	time.Sleep(2 * time.Second)
	step("Проверка порта 22", func() (string, error) {
		if port22Open() {
			return "порт 22: ОТКРЫТ", nil
		}
		return "порт 22: закрыт", nil
	})

	// 5. Фолбэк: задача планировщика от SYSTEM, если служба не взлетела.
	if !port22Open() {
		step("Фолбэк: задача планировщика HomecraftSSHD (SYSTEM, автозапуск)", func() (string, error) {
			tr := `C:\Windows\System32\OpenSSH\sshd.exe -E C:\ProgramData\ssh\logs\sshd-task.log`
			out1, err1 := run("schtasks", "/Create", "/F", "/TN", "HomecraftSSHD",
				"/RU", "SYSTEM", "/RL", "HIGHEST", "/SC", "ONSTART", "/TR", tr)
			out2, err2 := run("schtasks", "/Run", "/TN", "HomecraftSSHD")
			return out1 + "\n" + out2, firstErr(err1, err2)
		})
		time.Sleep(2 * time.Second)
		step("Повторная проверка порта 22", func() (string, error) {
			if port22Open() {
				return "порт 22: ОТКРЫТ", nil
			}
			return "порт 22: закрыт", nil
		})
	}

	fmt.Println("===============================================")
	if port22Open() {
		fmt.Println("ГОТОВО: SSH-сервер работает и будет подниматься сам.")
		fmt.Println("Скажи Альберту: «готово» — он подключится и продолжит.")
	} else {
		fmt.Println("Порт 22 всё ещё закрыт. Пришли Альберту вывод этой программы целиком.")
	}
	fmt.Println("===============================================")
	wait()
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func wait() {
	fmt.Print("\nНажми Enter, чтобы закрыть окно...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}
