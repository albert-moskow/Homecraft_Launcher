package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32                                                 = syscall.NewLazyDLL("user32.dll")
	kernel32                                               = syscall.NewLazyDLL("kernel32.dll")
	gdi32                                                  = syscall.NewLazyDLL("gdi32.dll")
	createWindow                                           = user32.NewProc("CreateWindowExW")
	defWindow                                              = user32.NewProc("DefWindowProcW")
	sendMessage                                            = user32.NewProc("SendMessageW")
	setText                                                = user32.NewProc("SetWindowTextW")
	getText                                                = user32.NewProc("GetWindowTextW")
	messageBox                                             = user32.NewProc("MessageBoxW")
	enable                                                 = user32.NewProc("EnableWindow")
	quit                                                   = user32.NewProc("PostQuitMessage")
	setTimer                                               = user32.NewProc("SetTimer")
	getStock                                               = gdi32.NewProc("GetStockObject")
	root                                                   string
	win, userBox, serverBox, ramBox, playButton, statusBox uintptr
	busy                                                   bool
	events                                                 = make(chan event, 16)
)

type event struct {
	status string
	done   bool
	err    error
	setup  bool
}
type wndClass struct {
	Size, Style                                               uint32
	Proc                                                      uintptr
	ClassExtra, WindowExtra                                   int32
	Instance, Icon, Cursor, Background, Menu, Name, IconSmall uintptr
}
type msg struct {
	HWND    uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

func ws(s string) *uint16 { return syscall.StringToUTF16Ptr(s) }
func popup(hwnd uintptr, s string) {
	messageBox.Call(hwnd, uintptr(unsafe.Pointer(ws(strings.ReplaceAll(s, "\x00", "")))), uintptr(unsafe.Pointer(ws("Homecraft Launcher"))), 0x30)
}
func setLabel(h uintptr, s string) { setText.Call(h, uintptr(unsafe.Pointer(ws(s)))) }
func text(h uintptr) string {
	var b [512]uint16
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:])
}

func control(class, title string, style, x, y, w, h, id uintptr) uintptr {
	hwnd, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(ws(class))), uintptr(unsafe.Pointer(ws(title))), 0x50000000|style, x, y, w, h, win, id, 0, 0)
	font, _, _ := getStock.Call(17)
	sendMessage.Call(hwnd, 0x30, font, 1)
	return hwnd
}

func wndProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x111: // WM_COMMAND
		switch w & 0xffff {
		case 1:
			if busy {
				return 0
			}
			busy = true
			enable.Call(playButton, 0)
			u, a, r := strings.TrimSpace(text(userBox)), strings.TrimSpace(text(serverBox)), strings.TrimSpace(text(ramBox))
			go func() {
				err := play(root, u, a, r, func(s string) { events <- event{status: s} })
				events <- event{done: true, err: err}
			}()
			return 0
		case 2:
			if err := os.MkdirAll(root, 0700); err != nil {
				popup(h, err.Error())
				return 0
			}
			if err := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), root).Start(); err != nil {
				popup(h, err.Error())
			}
			return 0
		case 6:
			setLabel(serverBox, server)
			return 0
		case 7:
			setLabel(serverBox, serverWorld)
			return 0
		case 8:
			shell32 := syscall.NewLazyDLL("shell32.dll")
			r, _, _ := shell32.NewProc("ShellExecuteW").Call(h, uintptr(unsafe.Pointer(ws("open"))), uintptr(unsafe.Pointer(ws(statusURL))), 0, 0, 1)
			if r <= 32 {
				popup(h, "Не удалось открыть браузер. Адрес: "+statusURL)
			}
			return 0
		}
	case 0x113: // WM_TIMER
		for {
			select {
			case e := <-events:
				if !e.done {
					setLabel(statusBox, e.status)
					continue
				}
				busy = false
				enable.Call(playButton, 1)
				if e.err != nil {
					if e.setup {
						setLabel(statusBox, "Установка не завершена. «Играть» повторит загрузку.")
					} else {
						setLabel(statusBox, "Не удалось запустить игру.")
					}
					popup(h, e.err.Error())
				} else if e.setup {
					setLabel(statusBox, "Установка завершена. Введи ник и нажми «Играть».")
				} else {
					setLabel(statusBox, "Игра закрыта. Можно запустить снова.")
				}
			default:
				return 0
			}
		}
	case 0x10: // WM_CLOSE
		if busy {
			popup(h, "Дождись окончания установки или закрой Minecraft перед выходом.")
			return 0
		}
	case 2:
		quit.Call(0)
		return 0
	}
	ret, _, _ := defWindow.Call(h, m, w, l)
	return ret
}

func lockRoot(root string) (func(), error) {
	p, err := syscall.UTF16PtrFromString(filepath.Join(root, "session.lock"))
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, syscall.Errno(32)) {
		return nil, errors.New("Homecraft уже запущен.")
	}
	if err != nil {
		return nil, err
	}
	return func() { syscall.CloseHandle(h) }, nil
}

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func main() {
	runtime.LockOSThread()
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		popup(0, "Windows не вернула путь LOCALAPPDATA.")
		return
	}
	root = filepath.Join(base, "HomecraftLauncher")
	if setupBuild == "yes" {
		installed := filepath.Join(root, "HomecraftLauncher.exe")
		self, err := os.Executable()
		if err != nil {
			popup(0, err.Error())
			return
		}
		if !sameExecutable(self, installed) {
			if err := installLauncher(root, self, installed); err != nil {
				popup(0, err.Error())
			}
			return
		}
	}
	s := settings{"", server, "4"}
	if readJSON(filepath.Join(root, "settings.json"), &s) != nil {
		s = settings{"", server, "4"}
	}
	s.migrateServer()
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	class := syscall.StringToUTF16Ptr("HomecraftLauncherWindow")
	wc := wndClass{Proc: syscall.NewCallback(wndProc), Instance: instance, Cursor: cursor, Background: 16, Name: uintptr(unsafe.Pointer(class))}
	wc.Size = uint32(unsafe.Sizeof(wc))
	register, _, _ := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	if register == 0 {
		popup(0, "Не удалось зарегистрировать окно.")
		return
	}
	win, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(ws("Homecraft Launcher"))), 0x00CA0000, 0x80000000, 0x80000000, 510, 386, 0, 0, instance, 0)
	if win == 0 {
		popup(0, "Не удалось открыть окно лаунчера.")
		return
	}
	control("STATIC", "HOMECRAFT   /   Minecraft 1.21.1   /   NeoForge 21.1.267", 0, 22, 22, 455, 23, 0)
	control("STATIC", "Игровой ник:", 0, 22, 64, 130, 22, 0)
	userBox = control("EDIT", s.User, 0x00810080, 154, 61, 310, 26, 3)
	control("STATIC", "Адрес сервера:", 0, 22, 101, 130, 22, 0)
	serverBox = control("EDIT", s.Server, 0x00810080, 154, 98, 310, 26, 4)
	control("BUTTON", "Из РФ", 0x10000, 154, 132, 77, 27, 6)
	control("BUTTON", "Не из РФ", 0x10000, 237, 132, 87, 27, 7)
	control("BUTTON", "Проверить на Millida", 0x10000, 330, 132, 134, 27, 8)
	control("STATIC", "Память, ГБ:", 0, 22, 180, 130, 22, 0)
	ramBox = control("EDIT", s.RAM, 0x00812080, 154, 177, 55, 26, 5)
	control("STATIC", "3, 4, 6 или 8", 0, 220, 180, 230, 22, 0)
	playButton = control("BUTTON", "Играть", 0x10001, 22, 222, 206, 39, 1)
	control("BUTTON", "Файлы и журналы", 0x10000, 241, 222, 223, 39, 2)
	statusBox = control("STATIC", "Первый запуск загрузит Java и игровые файлы.", 0, 22, 283, 446, 42, 0)
	setTimer.Call(win, 1, 150, 0)
	user32.NewProc("ShowWindow").Call(win, 5)
	user32.NewProc("SetFocus").Call(userBox)
	if len(os.Args) == 2 && os.Args[1] == "--prepare" {
		busy = true
		enable.Call(playButton, 0)
		go func() { events <- event{done: true, setup: true, err: prepareInstalled()} }()
	}
	get := user32.NewProc("GetMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	dialog := user32.NewProc("IsDialogMessageW")
	var message msg
	for {
		r, _, _ := get.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		consumed, _, _ := dialog.Call(win, uintptr(unsafe.Pointer(&message)))
		if consumed == 0 {
			translate.Call(uintptr(unsafe.Pointer(&message)))
			dispatch.Call(uintptr(unsafe.Pointer(&message)))
		}
	}
}
