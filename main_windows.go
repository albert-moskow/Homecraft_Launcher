//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Интерфейс лаунчера для Windows повторяет мак-версию: не форма, а короткий
// диалоговый поток (регион → ник → «Играть»), как в launcher_mac.applescript.
// Память фиксирована «4», как на Mac; статус установки пишется в журнал движка.

const (
	// Регион-диалог.
	regionWidth  = 340
	regionHeight = 190
	// Диалог ника.
	nickWidth  = 360
	nickHeight = 170

	styleCaption  = 0x00C00000 | 0x00080000 | 0x00020000 // WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX
	styleChild    = 0x40000000 | 0x10000000              // WS_CHILD | WS_VISIBLE
	styleTab      = 0x00010000                           // WS_TABSTOP
	bsPush        = 0x00000000
	bsDefault     = 0x00000001
	esAutoHScroll = 0x00000080
	ssNoPrefix    = 0x00000080
	swShow        = 5
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procCreateWindowEx  = user32.NewProc("CreateWindowExW")
	procDefWindowProc   = user32.NewProc("DefWindowProcW")
	procRegisterClassEx = user32.NewProc("RegisterClassExW")
	procSendMessage     = user32.NewProc("SendMessageW")
	procGetWindowText   = user32.NewProc("GetWindowTextW")
	procMessageBox      = user32.NewProc("MessageBoxW")
	procPostQuit        = user32.NewProc("PostQuitMessage")
	procShowWindow      = user32.NewProc("ShowWindow")
	procUpdateWindow    = user32.NewProc("UpdateWindow")
	procSetFocus        = user32.NewProc("SetFocus")
	procGetMessage      = user32.NewProc("GetMessageW")
	procTranslate       = user32.NewProc("TranslateMessage")
	procDispatch        = user32.NewProc("DispatchMessageW")
	procGetDpiForSystem = user32.NewProc("GetDpiForSystem")
	procGetDC           = user32.NewProc("GetDC")
	procReleaseDC       = user32.NewProc("ReleaseDC")
	procAdjustRect      = user32.NewProc("AdjustWindowRectEx")
	procLoadCursor      = user32.NewProc("LoadCursorW")
	procSystemParams    = user32.NewProc("SystemParametersInfoW")
	procDestroyWindow   = user32.NewProc("DestroyWindow")
	procShellExecute    = shell32.NewProc("ShellExecuteW")
	procGlobalAlloc     = kernel32.NewProc("GlobalAlloc")
	procGlobalLock      = kernel32.NewProc("GlobalLock")
	procGlobalUnlock    = kernel32.NewProc("GlobalUnlock")
	procGlobalFree      = kernel32.NewProc("GlobalFree")
	procModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	procCreateFont      = gdi32.NewProc("CreateFontW")
	procGetStockFont    = gdi32.NewProc("GetStockObject")
)

// Класс окна живёт всё время процесса — RegisterClassExW хранит указатель.
var windowClassName = syscall.StringToUTF16Ptr("HomecraftDialog")

var (
	dpiScale float64 = 1
	fontBody uintptr
	fontBold uintptr

	// Результат диалога региона: 1=RU, 2=World, 3=Проверить статус, 0=выход.
	regionChoice int
	// Результат диалога ника: кнопка «Играть» = true.
	nickPlay  bool
	nickValue string
)

func ws(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func px(v int) int32 { return int32(float64(v)*dpiScale + 0.5) }

func popup(owner uintptr, text, title string) {
	procMessageBox.Call(owner, uintptr(unsafe.Pointer(ws(text))),
		uintptr(unsafe.Pointer(ws(title))), 0x00000040) // MB_OK | MB_ICONINFORMATION
}

func popupError(owner uintptr, text string) {
	procMessageBox.Call(owner, uintptr(unsafe.Pointer(ws(text))),
		uintptr(unsafe.Pointer(ws("Homecraft"))), 0x00000030) // MB_OK | MB_ICONWARNING
}

func text(h uintptr) string {
	var b [512]uint16
	procGetWindowText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:])
}

func font(height int32, weight uint32) uintptr {
	f, _, _ := procCreateFont.Call(
		uintptr(height), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(ws("Segoe UI"))))
	return f
}

func mustFont(f uintptr) uintptr {
	if f == 0 {
		f, _, _ = procGetStockFont.Call(17) // DEFAULT_GUI_FONT
	}
	return f
}

// control создаёт дочерний элемент с общим шрифтом.
func control(parent uintptr, class, title string, exStyle uintptr, style uintptr, x, y, w, h, id int, f uintptr) uintptr {
	hwnd, _, _ := procCreateWindowEx.Call(
		exStyle,
		uintptr(unsafe.Pointer(ws(class))), uintptr(unsafe.Pointer(ws(title))),
		styleChild|style,
		uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(h)),
		parent, uintptr(id), 0, 0)
	if f == 0 {
		f = fontBody
	}
	procSendMessage.Call(hwnd, 0x0030 /* WM_SETFONT */, f, 1)
	return hwnd
}

func copyToClipboard(owner uintptr, s string) {
	p, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if r, _, _ := procGlobalAlloc.Call(0x0042 /* GMEM_MOVEABLE */, uintptr(len(p)*2)); r == 0 {
		return
	} else {
		h := r
		if p2, _, _ := procGlobalLock.Call(h); p2 != 0 {
			copy(unsafe.Slice((*uint16)(unsafe.Pointer(p2)), len(p)), p)
			procGlobalUnlock.Call(h)
		}
		user32.NewProc("OpenClipboard").Call(owner)
		user32.NewProc("EmptyClipboard").Call()
		user32.NewProc("SetClipboardData").Call(13 /* CF_UNICODETEXT */, h)
		user32.NewProc("CloseClipboard").Call()
	}
}

func openURL(target string) error {
	r, _, _ := procShellExecute.Call(0,
		uintptr(unsafe.Pointer(ws("open"))), uintptr(unsafe.Pointer(ws(target))),
		0, 0, 1)
	if r <= 32 {
		return errors.New("Windows не смогла открыть: " + target)
	}
	return nil
}

func setupDPI() {
	user32.NewProc("SetProcessDpiAwarenessContext").Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	if d, _, _ := procGetDpiForSystem.Call(); d >= 96 {
		dpiScale = float64(d) / 96.0
		return
	}
	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)
	if d, _, _ := user32.NewProc("GetDeviceCaps").Call(hdc, 88); d >= 96 {
		dpiScale = float64(d) / 96.0
	}
}

func centerWindow(w, h int32) {
	var work struct{ L, T, R, B int32 }
	procSystemParams.Call(0x0030 /* SPI_GETWORKAREA */, 0, uintptr(unsafe.Pointer(&work)), 0)
	x := work.L + (work.R-work.L-w)/2
	y := work.T + (work.B-work.T-h)/2
	user32.NewProc("SetWindowPos").Call(win, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0x0004|0x0010 /* SWP_NOZORDER | SWP_NOACTIVATE */)
}

var win uintptr

type msg struct {
	HWND    uintptr
	Message uint32
	W, L    uintptr
}

type wndClassEx struct {
	Size, Style                    uint32
	Proc                           uintptr
	ClassExtra, WindowExtra        int32
	Instance, Icon, Cursor         uintptr
	Background, Menu, Name, IconSm uintptr
}

// dialog строит диалоговое окно с заголовком и подписью сверху.
func dialog(title, prompt string, w, h int) uintptr {
	outer := struct{ L, T, R, B int32 }{0, 0, px(w), px(h)}
	procAdjustRect.Call(uintptr(unsafe.Pointer(&outer)), uintptr(styleCaption), 0, 0)
	hwnd, _, _ := procCreateWindowEx.Call(0,
		uintptr(unsafe.Pointer(windowClassName)), uintptr(unsafe.Pointer(ws(title))),
		styleCaption,
		0x80000000, 0x80000000,
		uintptr(outer.R-outer.L), uintptr(outer.B-outer.T),
		0, 0, instanceHandle(), 0)
	if hwnd == 0 {
		return 0
	}
	control(hwnd, "STATIC", prompt, 0, ssNoPrefix, 20, 18, w-40, 40, 0, fontBody)
	win = hwnd
	centerWindow(outer.R-outer.L, outer.B-outer.T)
	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)
	return hwnd
}

func instanceHandle() uintptr {
	h, _, _ := procModuleHandle.Call(0)
	return h
}

func wndProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x0111: // WM_COMMAND
		switch w & 0xffff {
		case 101, 102, 103, 104: // кнопки региона
			regionChoice = int(w & 0xffff)
			procDestroyWindow.Call(h)
			return 0
		case 201: // Назад
			nickPlay = false
			procDestroyWindow.Call(h)
			return 0
		case 202: // Играть
			nickValue = strings.TrimSpace(text(nickBox))
			nickPlay = true
			procDestroyWindow.Call(h)
			return 0
		}
	case 0x0010: // WM_CLOSE
		procDestroyWindow.Call(h)
		return 0
	case 0x0002: // WM_DESTROY
		procPostQuit.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProc.Call(h, m, w, l)
	return ret
}

var nickBox uintptr

func messageLoop() {
	var m msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslate.Call(uintptr(unsafe.Pointer(&m)))
		procDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func ensureClasses() {
	cursor, _, _ := procLoadCursor.Call(0, 32512) // IDC_ARROW
	wc := wndClassEx{
		Proc:       syscall.NewCallback(wndProc),
		Instance:   instanceHandle(),
		Cursor:     cursor,
		Background: 16, // COLOR_BTNFACE + 1
		Name:       uintptr(unsafe.Pointer(windowClassName)),
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
}

// regionDialog показывает выбор региона, как первый диалог AppleScript.
func regionDialog(server string) int {
	regionChoice = 0
	hwnd := dialog("HOMECRAFT · Minecraft 1.21.1",
		"Сервер: "+server+"\nВыберите регион.", regionWidth, regionHeight)
	if hwnd == 0 {
		return 0
	}
	y := 74
	control(hwnd, "BUTTON", "Из РФ", 0, bsPush|styleTab, 20, y, 140, 30, 101, fontBody)
	control(hwnd, "BUTTON", "Не из РФ", 0, bsPush|styleTab, 176, y, 140, 30, 102, fontBody)
	control(hwnd, "BUTTON", "Проверить статус", 0, bsPush|styleTab, 20, y+40, 140, 30, 103, fontBody)
	control(hwnd, "BUTTON", "Выход", 0, bsPush|styleTab, 176, y+40, 140, 30, 104, fontBody)
	messageLoop()
	procDestroyWindow.Call(hwnd)
	return regionChoice
}

// nickDialog — второй диалог AppleScript: ник с кнопками «Назад»/«Играть».
func nickDialog(saved string) (bool, string) {
	nickPlay = false
	hwnd := dialog("Ник Minecraft", "Ник Minecraft (3–16 символов)", nickWidth, nickHeight)
	if hwnd == 0 {
		return false, ""
	}
	nickBox = control(hwnd, "EDIT", saved, 0x0200 /* WS_EX_CLIENTEDGE */, esAutoHScroll|styleTab,
		20, 66, 316, 26, 210, fontBody)
	control(hwnd, "BUTTON", "Назад", 0, bsPush|styleTab, 20, 104, 100, 30, 201, fontBody)
	control(hwnd, "BUTTON", "Играть", 0, bsDefault|styleTab, 236, 104, 100, 30, 202, fontBold)
	procSetFocus.Call(nickBox)
	messageLoop()
	procDestroyWindow.Call(hwnd)
	return nickPlay, nickValue
}

func main() {
	runtime.LockOSThread()
	setupDPI()
	fontBody = mustFont(font(-13, 400))
	fontBold = mustFont(font(-13, 600))
	ensureClasses()

	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		popupError(0, "Windows не вернула путь LOCALAPPDATA.")
		return
	}
	root := filepath.Join(base, "HomecraftLauncher")

	// Скрытый режим движка: установка и запуск игры без интерфейса.
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "--play":
			if len(os.Args) != 5 {
				popupError(0, "Неверные аргументы запуска игры.")
				return
			}
			unlock, err := lockRoot(root)
			if err != nil {
				popupError(0, err.Error())
				return
			}
			defer unlock()
			if err = play(root, os.Args[2], os.Args[3], os.Args[4], func(string) {}); err != nil {
				popupError(0, err.Error())
			}
			return
		case "--prepare":
			unlock, err := lockRoot(root)
			if err != nil {
				popupError(0, err.Error())
				return
			}
			defer unlock()
			if _, _, _, _, err = prepare(root, func(string) {}); err != nil {
				popupError(0, err.Error())
			}
			return
		}
	}

	// Установщик: скопировать себя в %LOCALAPPDATA% и запустить сразу.
	if setupBuild == "yes" {
		installed := filepath.Join(root, "HomecraftLauncher.exe")
		self, err := os.Executable()
		if err != nil {
			popupError(0, err.Error())
			return
		}
		if !sameExecutable(self, installed) {
			if err = installLauncher(root, self, installed); err != nil {
				popupError(0, err.Error())
				return
			}
			hide := exec.Command(installed)
			hideConsole(hide)
			_ = hide.Start()
			return
		}
	}

	s := settings{"", server, "4"}
	if readJSON(filepath.Join(root, "settings.json"), &s) != nil {
		s = settings{"", server, "4"}
	}
	s.migrateServer()

	// Основной цикл — точная копия repeat из launcher_mac.applescript.
	for {
		switch regionDialog(s.Server) {
		case 0, 104: // закрыли окно или «Выход»
			return
		case 101:
			s.Server = server
		case 102:
			s.Server = serverWorld
		case 103: // «Проверить статус»: адрес в буфер + страница проверки
			copyToClipboard(0, s.Server)
			if err := openURL(statusURL); err != nil {
				popupError(0, err.Error()+"\nАдрес: "+s.Server)
				return
			}
			popup(0, "Адрес сервера скопирован. Вставьте его на странице проверки.", "Homecraft")
			continue
		default:
			continue
		}

		for {
			play, nick := nickDialog(s.User)
			if !play {
				break // «Назад» — к выбору региона
			}
			if len(nick) < 3 || len(nick) > 16 {
				popupError(0, "Неверный ник. Нужны 3–16 латинских букв, цифр или знаков _.")
				continue
			}
			s.User = nick
			_ = writeJSON(filepath.Join(root, "settings.json"), s)
			// Запускаем скрытый режим движка отдельным процессом, как на Mac,
			// и закрываем интерфейс: игрок сразу видит, что игра пошла.
			self, err := os.Executable()
			if err != nil {
				popupError(0, err.Error())
				return
			}
			cmd := exec.Command(self, "--play", nick, s.Server, "4")
			hideConsole(cmd)
			if err = cmd.Start(); err != nil {
				popupError(0, "Не удалось запустить игру: "+err.Error())
				continue
			}
			return
		}
	}
}

// lockRoot не даёт запустить второй экземпляр: эксклюзивный доступ к session.lock.
func lockRoot(root string) (func(), error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	p, err := syscall.UTF16PtrFromString(filepath.Join(root, "session.lock"))
	if err != nil {
		return nil, err
	}
	// Defender и индексатор успевают открыть свежесозданный файл: даём им
	// пару секунд на ретраи, прежде чем объявлять «уже запущен».
	for attempt := 0; ; attempt++ {
		h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
			syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return func() { syscall.CloseHandle(h) }, nil
		}
		if !errors.Is(err, syscall.Errno(32)) || attempt >= 10 { // ERROR_SHARING_VIOLATION
			if errors.Is(err, syscall.Errno(32)) {
				return nil, errors.New("Homecraft уже запущен.")
			}
			return nil, err
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
