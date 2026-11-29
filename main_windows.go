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
	"unsafe"
)

// Интерфейс лаунчера для Windows: один нативный Win32-окно, один поток событий.
// Движок (launcher.go) общий с macOS — здесь только окно, диалоги и запуск задачи.
//
// Выбор решения: без CGO и без внешних UI-библиотек, чтобы EXE собирался с любого
// хоста одной командой и не зависел от runtime-пакетов вроде WebView2.

const (
	idPlay    = 1
	idFiles   = 2
	idNick    = 3
	idAddress = 4
	idRAM     = 5
	idRU      = 6
	idWorld   = 7
	idMillida = 8
	idCopy    = 9

	clientWidth  = 480
	clientHeight = 424

	styleMain  = 0x00C00000 | 0x00080000 | 0x00020000 // WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX
	styleChild = 0x40000000 | 0x10000000              // WS_CHILD | WS_VISIBLE
	styleTab   = 0x00010000                           // WS_TABSTOP
	styleGroup = 0x00020000                           // WS_GROUP

	bsPush    = 0x00000000
	bsDefault = 0x00000001
	bsRadio   = 0x00000009
	bsGroup   = 0x00000007

	esAutoHScroll = 0x00000080
	esReadOnly    = 0x00000800

	cbsDropDownList = 0x00000003
	ssNoPrefix      = 0x00000080
	swShow          = 5
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	procCreateWindowEx  = user32.NewProc("CreateWindowExW")
	procDefWindowProc   = user32.NewProc("DefWindowProcW")
	procRegisterClassEx = user32.NewProc("RegisterClassExW")
	procSendMessage     = user32.NewProc("SendMessageW")
	procSetWindowText   = user32.NewProc("SetWindowTextW")
	procGetWindowText   = user32.NewProc("GetWindowTextW")
	procMessageBox      = user32.NewProc("MessageBoxW")
	procEnableWindow    = user32.NewProc("EnableWindow")
	procPostQuit        = user32.NewProc("PostQuitMessage")
	procSetTimer        = user32.NewProc("SetTimer")
	procShowWindow      = user32.NewProc("ShowWindow")
	procUpdateWindow    = user32.NewProc("UpdateWindow")
	procSetFocus        = user32.NewProc("SetFocus")
	procGetMessage      = user32.NewProc("GetMessageW")
	procTranslate       = user32.NewProc("TranslateMessage")
	procDispatch        = user32.NewProc("DispatchMessageW")
	procIsDialog        = user32.NewProc("IsDialogMessageW")
	procGetDpiForSystem = user32.NewProc("GetDpiForSystem")
	procGetDC           = user32.NewProc("GetDC")
	procReleaseDC       = user32.NewProc("ReleaseDC")
	procAdjustRect      = user32.NewProc("AdjustWindowRectEx")
	procLoadCursor      = user32.NewProc("LoadCursorW")
	procSetClipboard    = user32.NewProc("SetClipboardData")
	procOpenClipboard   = user32.NewProc("OpenClipboard")
	procEmptyClipboard  = user32.NewProc("EmptyClipboard")
	procCloseClipboard  = user32.NewProc("CloseClipboard")
	procSystemParams    = user32.NewProc("SystemParametersInfoW")
	procCreateFont      = gdi32.NewProc("CreateFontW")
	procDeleteObject    = gdi32.NewProc("DeleteObject")
	procGetDeviceCaps   = gdi32.NewProc("GetDeviceCaps")
	procGetStockFont    = gdi32.NewProc("GetStockObject")
	procShellExecute    = shell32.NewProc("ShellExecuteW")
	procInitCommon      = comctl32.NewProc("InitCommonControlsEx")
	procGlobalAlloc     = kernel32.NewProc("GlobalAlloc")
	procGlobalLock      = kernel32.NewProc("GlobalLock")
	procGlobalUnlock    = kernel32.NewProc("GlobalUnlock")
	procGlobalFree      = kernel32.NewProc("GlobalFree")
	procModuleHandle    = kernel32.NewProc("GetModuleHandleW")
)

// Класс окна регистрируется один раз на процесс; строка должна жить всё время,
// иначе RegisterClassExW сохранит указатель на освобождённую память.
var windowClassName = syscall.StringToUTF16Ptr("HomecraftLauncherWindow")

type event struct {
	status string
	done   bool
	err    error
	setup  bool
}

type msg struct {
	HWND    uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

type rect struct{ Left, Top, Right, Bottom int32 }

type initCommonControls struct{ Size, Flags uint32 }

type wndClassEx struct {
	Size, Style                    uint32
	Proc                           uintptr
	ClassExtra, WindowExtra        int32
	Instance, Icon, Cursor         uintptr
	Background, Menu, Name, IconSm uintptr
}

var (
	root      string
	dpiScale  float64 = 1
	fontBody  uintptr
	fontBold  uintptr
	fontSmall uintptr

	win                    uintptr
	playButton, nickBox    uintptr
	addressBox, ramBox     uintptr
	statusBox, progressBar uintptr
	ruButton, worldButton  uintptr
	busy                   bool
	events                 = make(chan event, 16)
)

func ws(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return nil
	}
	return p
}

// px переводит логические пиксели (как в макете окна) в физические для текущего DPI.
func px(v int) int32 { return int32(float64(v)*dpiScale + 0.5) }

func popup(owner uintptr, text string) {
	procMessageBox.Call(owner, uintptr(unsafe.Pointer(ws(strings.ReplaceAll(text, "\x00", "")))), uintptr(unsafe.Pointer(ws("Homecraft Launcher"))), 0x00000030) // MB_OK|MB_ICONWARNING
}

func setLabel(h uintptr, s string) { procSetWindowText.Call(h, uintptr(unsafe.Pointer(ws(s)))) }

func text(h uintptr) string {
	var b [512]uint16
	procGetWindowText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:])
}

func font(height int32, weight uint32) uintptr {
	f, _, _ := procCreateFont.Call(
		uintptr(height), 0, 0, 0, uintptr(weight),
		0, 0, 0,
		1,       // DEFAULT_CHARSET
		0, 0, 5, // CLEARTYPE_QUALITY
		0, uintptr(unsafe.Pointer(ws("Segoe UI"))),
	)
	return f
}

// control создаёт дочернее окно с общим шрифтом и возвращает хэндл.
func control(class, title string, exStyle uintptr, style, x, y, w, h, id uintptr, f uintptr) uintptr {
	parent := win
	hwnd, _, _ := procCreateWindowEx.Call(
		exStyle,
		uintptr(unsafe.Pointer(ws(class))), uintptr(unsafe.Pointer(ws(title))),
		styleChild|style,
		uintptr(px(int(x))), uintptr(px(int(y))), uintptr(px(int(w))), uintptr(px(int(h))),
		parent, id, 0, 0,
	)
	if f == 0 {
		f = fontBody
	}
	procSendMessage.Call(hwnd, 0x0030 /* WM_SETFONT */, f, 1)
	return hwnd
}

func setEnabled(h uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	procEnableWindow.Call(h, v)
}

func copyToClipboard(owner uintptr, s string) {
	p, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if r, _, _ := procOpenClipboard.Call(owner); r == 0 {
		return
	}
	defer func() { procCloseClipboard.Call() }()
	procEmptyClipboard.Call()
	h, _, _ := procGlobalAlloc.Call(0x0042 /* GMEM_MOVEABLE */, uintptr(len(p)*2))
	if h == 0 {
		return
	}
	if p2, _, _ := procGlobalLock.Call(h); p2 != 0 {
		copy(unsafe.Slice((*uint16)(unsafe.Pointer(p2)), len(p)), p)
		procGlobalUnlock.Call(h)
	}
	if r, _, _ := procSetClipboard.Call(13 /* CF_UNICODETEXT */, h); r == 0 {
		procGlobalFree.Call(h)
	}
}

// openShell открывает URL или папку штатным обработчиком Windows.
func openShell(owner uintptr, target string) error {
	r, _, _ := procShellExecute.Call(owner,
		uintptr(unsafe.Pointer(ws("open"))), uintptr(unsafe.Pointer(ws(target))),
		0, 0, 1 /* SW_SHOWNORMAL */)
	if r <= 32 {
		return errors.New("Windows не смогла открыть: " + target)
	}
	return nil
}

func wndProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x0111: // WM_COMMAND
		switch w & 0xffff {
		case idPlay:
			if busy {
				return 0
			}
			busy = true
			setEnabled(playButton, false)
			setEnabled(nickBox, false)
			setEnabled(ruButton, false)
			setEnabled(worldButton, false)
			setEnabled(ramBox, false)
			procShowWindow.Call(progressBar, swShow)
			u, a, r := strings.TrimSpace(text(nickBox)), strings.TrimSpace(text(addressBox)), strings.TrimSpace(text(ramBox))
			go func() {
				err := play(root, u, a, r, func(s string) { events <- event{status: s} })
				events <- event{done: true, err: err}
			}()
			return 0
		case idFiles:
			if err := os.MkdirAll(root, 0700); err != nil {
				popup(h, err.Error())
				return 0
			}
			if err := openShell(h, root); err != nil {
				popup(h, err.Error())
			}
			return 0
		case idCopy:
			copyToClipboard(h, text(addressBox))
			setLabel(statusBox, "Адрес скопирован в буфер обмена.")
			return 0
		case idRU:
			setLabel(addressBox, server)
			return 0
		case idWorld:
			setLabel(addressBox, serverWorld)
			return 0
		case idMillida:
			address := strings.TrimSpace(text(addressBox))
			copyToClipboard(h, address)
			if err := openShell(h, statusURL); err != nil {
				popup(h, err.Error()+"\nАдрес: "+address)
				return 0
			}
			setLabel(statusBox, "Адрес скопирован. Вставь его на странице проверки.")
			return 0
		}
	case 0x0113: // WM_TIMER — события фоновой задачи приходят сюда, чтобы UI менял только главный поток
		for {
			select {
			case e := <-events:
				if !e.done {
					setLabel(statusBox, e.status)
					continue
				}
				busy = false
				setEnabled(playButton, true)
				setEnabled(nickBox, true)
				setEnabled(ruButton, true)
				setEnabled(worldButton, true)
				setEnabled(ramBox, true)
				procShowWindow.Call(progressBar, 0 /* SW_HIDE */)
				switch {
				case e.err != nil && e.setup:
					setLabel(statusBox, "Установка не завершена. «Играть» повторит загрузку.")
					popup(h, e.err.Error())
				case e.err != nil:
					setLabel(statusBox, "Не удалось запустить игру.")
					popup(h, e.err.Error())
				case e.setup:
					setLabel(statusBox, "Установка завершена. Введи ник и нажми «Играть».")
				default:
					setLabel(statusBox, "Игра закрыта. Можно запустить снова.")
				}
			default:
				return 0
			}
		}
	case 0x0010: // WM_CLOSE
		if busy {
			popup(h, "Дождись окончания установки или закрой Minecraft перед выходом.")
			return 0
		}
	case 0x0002: // WM_DESTROY
		for _, f := range []uintptr{fontBody, fontBold, fontSmall} {
			procDeleteObject.Call(f)
		}
		procPostQuit.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProc.Call(h, m, w, l)
	return ret
}

func setupDPI() {
	// PER_MONITOR_AWARE_V2: без него окно мылится на HiDPI-экранах.
	user32.NewProc("SetProcessDpiAwarenessContext").Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == -4
	if d, _, _ := procGetDpiForSystem.Call(); d >= 96 {
		dpiScale = float64(d) / 96.0
		return
	}
	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)
	if d, _, _ := procGetDeviceCaps.Call(hdc, 88 /* LOGPIXELSY */); d >= 96 {
		dpiScale = float64(d) / 96.0
	}
}

func centerWindow(w, h int32) {
	var work rect
	if r, _, _ := procSystemParams.Call(0x0030 /* SPI_GETWORKAREA */, 0, uintptr(unsafe.Pointer(&work)), 0); r == 0 {
		return
	}
	x := work.Left + (work.Right-work.Left-w)/2
	y := work.Top + (work.Bottom-work.Top-h)/2
	user32.NewProc("SetWindowPos").Call(win, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0x0004|0x0010 /* SWP_NOZORDER|SWP_NOACTIVATE */)
}

func mustFont(f uintptr) uintptr {
	if f == 0 {
		// Сеговии нет только в урезанных сборках Windows — тогда системный шрифт.
		f, _, _ = procGetStockFont.Call(17 /* DEFAULT_GUI_FONT */)
	}
	return f
}

func main() {
	runtime.LockOSThread()
	setupDPI()
	fontBody = mustFont(font(-px(9), 400))
	fontBold = mustFont(font(-px(11), 600))
	fontSmall = mustFont(font(-px(8), 400))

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

	instance, _, _ := procModuleHandle.Call(0)
	cursor, _, _ := procLoadCursor.Call(0, 32512 /* IDC_ARROW */)
	wc := wndClassEx{Proc: syscall.NewCallback(wndProc), Instance: instance, Cursor: cursor, Background: 16 /* COLOR_BTNFACE+1 */, Name: uintptr(unsafe.Pointer(windowClassName))}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, _ := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		popup(0, "Не удалось зарегистрировать окно.")
		return
	}
	icc := initCommonControls{Size: uint32(unsafe.Sizeof(initCommonControls{})), Flags: 0x20 /* ICC_PROGRESS_CLASS */}
	procInitCommon.Call(uintptr(unsafe.Pointer(&icc)))

	outer := rect{0, 0, px(clientWidth), px(clientHeight)}
	procAdjustRect.Call(uintptr(unsafe.Pointer(&outer)), uintptr(styleMain), 0, 0)
	win, _, _ = procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(windowClassName)),
		uintptr(unsafe.Pointer(ws("Homecraft Launcher"))), styleMain,
		0x80000000, 0x80000000,
		uintptr(outer.Right-outer.Left), uintptr(outer.Bottom-outer.Top),
		0, 0, instance, 0)
	if win == 0 {
		popup(0, "Не удалось открыть окно лаунчера.")
		return
	}

	// Заголовок и подзаголовок.
	control("STATIC", "HOMECRAFT", 0, 0, 24, 22, 300, 22, 0, fontBold)
	control("STATIC", "Minecraft 1.21.1  ·  NeoForge 21.1.267", 0, ssNoPrefix, 24, 46, 300, 18, 0, fontSmall)

	// Группа «Игрок».
	control("BUTTON", "Игрок", 0, bsGroup, 24, 72, 432, 62, 0, fontBody)
	control("STATIC", "Ник", 0, 0, 36, 98, 60, 20, 0, fontBody)
	nickBox = control("EDIT", s.User, 0x0200 /* WS_EX_CLIENTEDGE */, esAutoHScroll|styleTab, 100, 94, 344, 24, idNick, fontBody)

	// Группа «Сервер».
	control("BUTTON", "Сервер", 0, bsGroup, 24, 142, 432, 110, 0, fontBody)
	ruButton = control("BUTTON", "Из РФ", 0, bsRadio|styleTab|styleGroup, 38, 166, 76, 20, idRU, fontBody)
	worldButton = control("BUTTON", "Не из РФ", 0, bsRadio|styleTab, 118, 166, 92, 20, idWorld, fontBody)
	addressBox = control("EDIT", s.Server, 0x0200, esReadOnly|styleTab, 38, 192, 310, 24, idAddress, fontBody)
	control("BUTTON", "Скопировать", 0, bsPush|styleTab, 356, 192, 88, 24, idCopy, fontBody)
	control("BUTTON", "Проверить на Millida", 0, bsPush|styleTab, 38, 222, 152, 24, idMillida, fontBody)

	// Группа «Память».
	control("BUTTON", "Память", 0, bsGroup, 24, 258, 432, 54, 0, fontBody)
	control("STATIC", "Сколько ГБ отдать игре:", 0, 0, 36, 282, 170, 20, 0, fontBody)
	ramBox = control("COMBOBOX", "", 0x0200, cbsDropDownList|styleTab, 216, 278, 70, 24, idRAM, fontBody)

	// Основные кнопки и состояние.
	playButton = control("BUTTON", "Играть", 0, bsDefault|styleTab, 24, 326, 244, 40, idPlay, fontBody)
	control("BUTTON", "Файлы и журналы", 0, bsPush|styleTab, 276, 326, 180, 40, idFiles, fontBody)
	statusBox = control("STATIC", "Первый запуск скачает Java 21, игру и моды.", 0, ssNoPrefix, 24, 374, 432, 34, 0, fontSmall)
	progressBar = control("msctls_progress32", "", 0, 0, 24, 412, 432, 6, 0, 0)
	procSendMessage.Call(progressBar, 0x040B /* PBM_SETMARQUEE */, 1, 30)
	procShowWindow.Call(progressBar, 0 /* SW_HIDE */)

	// Значения из настроек.
	for _, item := range []string{"3", "4", "6", "8"} {
		procSendMessage.Call(ramBox, 0x0143 /* CB_ADDSTRING */, 0, uintptr(unsafe.Pointer(ws(item))))
	}
	idx := int32(0)
	for i, item := range []string{"3", "4", "6", "8"} {
		if item == s.RAM {
			idx = int32(i)
		}
	}
	procSendMessage.Call(ramBox, 0x014E /* CB_SETCURSEL */, uintptr(idx), 0)
	if s.Server == serverWorld {
		procSendMessage.Call(worldButton, 0x00F5 /* BM_SETCHECK */, 1, 0)
	} else {
		procSendMessage.Call(ruButton, 0x00F5, 1, 0)
	}

	centerWindow(outer.Right-outer.Left, outer.Bottom-outer.Top)
	procSetTimer.Call(win, 1, 150, 0)
	procShowWindow.Call(win, swShow)
	procUpdateWindow.Call(win)
	procSetFocus.Call(nickBox)

	if len(os.Args) == 2 && os.Args[1] == "--prepare" {
		busy = true
		setEnabled(playButton, false)
		procShowWindow.Call(progressBar, swShow)
		go func() { events <- event{done: true, setup: true, err: prepareInstalled()} }()
	}

	var message msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if consumed, _, _ := procIsDialog.Call(win, uintptr(unsafe.Pointer(&message))); consumed == 0 {
			procTranslate.Call(uintptr(unsafe.Pointer(&message)))
			procDispatch.Call(uintptr(unsafe.Pointer(&message)))
		}
	}
}

// lockRoot не даёт запустить второй лаунчер: держит эксклюзивный доступ к
// session.lock, как это делает сам Minecraft.
func lockRoot(root string) (func(), error) {
	p, err := syscall.UTF16PtrFromString(filepath.Join(root, "session.lock"))
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, syscall.Errno(32)) { // ERROR_SHARING_VIOLATION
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
