//go:build windows

package main

import (
	_ "embed"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Интерфейс Windows повторяет дизайн HomeCraft.app (SwiftUI, v1.6.9):
// тёмное окно 900x552, куб, «HomeCraft», «NeoForge 1.21.1», градиентная
// кнопка «Играть», статус-строка, лог-панель, автопинг двух серверов.
// Всё рисуется вручную через GDI+ — никаких внешних библиотек.

//go:embed cube.png
var cubePNG []byte

const (
	appVersion  = "1.0.4"
	neoSubtitle = "NeoForge 1.21.1"
	windowW     = 900
	windowH     = 552
	settingsW   = 440
	settingsH   = 400
	memGB       = "4"
)

// Палитра HomeCraft.app.
var (
	colBg    = rgb(26, 27, 32)
	colPanel = rgb(35, 36, 43)
	colText  = rgb(240, 240, 245)
	colGray  = rgb(150, 152, 165)
	colPill  = rgb(42, 43, 51)
	colLogBg = rgb(18, 19, 24)
	colEdge  = rgb(60, 61, 70)
	gradFrom = rgb(99, 102, 241) // индиго
	gradTo   = rgb(232, 62, 152) // розовый
)

func rgb(r, g, b byte) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	gdiplus  = syscall.NewLazyDLL("gdiplus.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	shlwapi  = syscall.NewLazyDLL("shlwapi.dll")
)

func proc(d *syscall.LazyDLL, name string) *syscall.LazyProc { return d.NewProc(name) }

var (
	pCreateWindowEx   = proc(user32, "CreateWindowExW")
	pDefWindowProc    = proc(user32, "DefWindowProcW")
	pRegisterClassEx  = proc(user32, "RegisterClassExW")
	pGetMessage       = proc(user32, "GetMessageW")
	pTranslate        = proc(user32, "TranslateMessage")
	pDispatch         = proc(user32, "DispatchMessageW")
	pPostQuit         = proc(user32, "PostQuitMessage")
	pPostMessage      = proc(user32, "PostMessageW")
	pSendMessage      = proc(user32, "SendMessageW")
	pDestroyWindow    = proc(user32, "DestroyWindow")
	pShowWindow       = proc(user32, "ShowWindow")
	pUpdateWindow     = proc(user32, "UpdateWindow")
	pInvalidateRect   = proc(user32, "InvalidateRect")
	pGetWindowRect    = proc(user32, "GetWindowRect")
	pAdjustWindowRect = proc(user32, "AdjustWindowRectEx")
	pLoadCursor       = proc(user32, "LoadCursorW")
	pSetCursor        = proc(user32, "SetCursorW")
	pGetWindowText    = proc(user32, "GetWindowTextW")
	pSetWindowText    = proc(user32, "SetWindowTextW")
	pSetFocus         = proc(user32, "SetFocus")
	pBeginPaint       = proc(user32, "BeginPaint")
	pEndPaint         = proc(user32, "EndPaint")
	pEnableWindow     = proc(user32, "EnableWindow")
	pIsWindowVisible  = proc(user32, "IsWindowVisible")
	pTrackMouse       = proc(user32, "TrackMouseEvent")
	pGetDpiForWindow  = proc(user32, "GetDpiForWindow")
	pGetModuleHandle  = proc(kernel32, "GetModuleHandleW")
	pGlobalAlloc      = proc(kernel32, "GlobalAlloc")
	pGlobalLock       = proc(kernel32, "GlobalLock")
	pGlobalUnlock     = proc(kernel32, "GlobalUnlock")
	pCreateFont       = proc(gdi32, "CreateFontW")
	pDeleteObject     = proc(gdi32, "DeleteObject")
	pSendMessageW2    = proc(user32, "SendMessageW")

	pGdiplusStartup   = proc(gdiplus, "GdiplusStartup")
	pGdiplusShutdown  = proc(gdiplus, "GdiplusShutdown")
	pCreateGraphics   = proc(gdiplus, "GdipCreateFromHDC")
	pDelGraphics      = proc(gdiplus, "GdipDeleteGraphics")
	pSolidFill        = proc(gdiplus, "GdipCreateSolidFill")
	pLineBrush        = proc(gdiplus, "GdipCreateLineBrushI")
	pDelBrush         = proc(gdiplus, "GdipDeleteBrush")
	pCreatePath       = proc(gdiplus, "GdipCreatePath")
	pDelPath          = proc(gdiplus, "GdipDeletePath")
	pAddPathArc       = proc(gdiplus, "GdipAddPathArcI")
	pAddPathLine      = proc(gdiplus, "GdipAddPathLineI")
	pFillPath         = proc(gdiplus, "GdipFillPath")
	pDrawPath         = proc(gdiplus, "GdipDrawPath")
	pCreatePen        = proc(gdiplus, "GdipCreatePen1")
	pDelPen           = proc(gdiplus, "GdipDeletePen")
	pCreateFontFamily = proc(gdiplus, "GdipCreateFontFamilyFromName")
	pDelFontFamily    = proc(gdiplus, "GdipDeleteFontFamily")
	pCreateGpFont     = proc(gdiplus, "GdipCreateFont")
	pDelGpFont        = proc(gdiplus, "GdipDeleteFont")
	pGenStrFormat     = proc(gdiplus, "GdipStringFormatGetGenericDefault")
	pDelStrFormat     = proc(gdiplus, "GdipDeleteStringFormat")
	pSetStrAlign      = proc(gdiplus, "GdipSetStringFormatAlign")
	pDrawString       = proc(gdiplus, "GdipDrawString")
	pMeasureString    = proc(gdiplus, "GdipMeasureString")
	pSetSmoothing     = proc(gdiplus, "GdipSetSmoothingMode")
	pSetTextRender    = proc(gdiplus, "GdipSetTextRenderingHint")
	pCreateBitmap     = proc(gdiplus, "GdipCreateBitmapFromStream")
	pDrawImage        = proc(gdiplus, "GdipDrawImageRectRectI")
	pDisposeImage     = proc(gdiplus, "GdipDisposeImage")

	pCreateStreamHGlobal = proc(shlwapi, "CreateStreamOnHGlobal")
	pDwmSetAttribute     = proc(dwmapi, "DwmSetWindowAttribute")
)

// ---------- GDI+ структуры ----------

type gdiplusStartupInput struct {
	Version                  uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread uint32
	SuppressExternalCodecs   uint32
}

type rectF struct{ X, Y, W, H float32 }

type pointI struct{ X, Y int32 }

type paintStruct struct {
	HDC     uintptr
	Erase   uint32
	RcPaint struct{ L, T, R, B int32 }
}

type trackMouseEvent struct {
	Size       uint32
	Flags      uint32
	Hwnd       uintptr
	TrackLeave uint32
}

type msg struct {
	HWND    uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Pt      pointI
}

type wndClassEx struct {
	Size, Style             uint32
	Proc                    uintptr
	ClassExtra, WindowExtra int32
	Instance, Icon, Cursor  uintptr
	Background, Menu        uintptr
	Name, IconSm            *uint16
}

// ---------- состояние ----------

var (
	scale       float64 = 1
	gpToken     uintptr
	cubeImage   uintptr
	mainWin     uintptr
	settingsWin uintptr
	logBox      uintptr
	logVisible  bool
	hover       string
	trackIn     bool
	dragging    bool
	dragOff     pointI

	statusText = "Готов к запуску"
	pingRU     = -1
	pingWorld  = -1
	pingMu     sync.Mutex
	launching  bool
)

// Хит-зоны главного окна (в логических пикселях).
type hitRect struct {
	name       string
	x, y, w, h int
}

var (
	playBtn  = hitRect{"play", 330, 250, 240, 56}
	setBtn   = hitRect{"settings", 748, 22, 132, 30}
	logBtn   = hitRect{"log", 758, 504, 122, 28}
	logPanel = struct{ x, y, w, h int }{20, 372, 860, 118}
)

func ws(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func px(v int) int { return int(float64(v)*scale + 0.5) }

func toLogical(x, y int) (int, int) {
	return int(float64(x)/scale + 0.5), int(float64(y)/scale + 0.5)
}

// ---------- GDI+ helpers ----------

func gpColor(c uint32) int32 {
	// ARGB: непрозрачный, RGB -> BGR
	return int32(0xFF000000 | (c&0xFF)<<16 | (c & 0x00FF00) | (c>>16)&0xFF)
}

func gpSolid(c uint32) uintptr {
	col := gpColor(c)
	b, _, _ := pSolidFill.Call(uintptr(col))
	return b
}

func gpGrad(r rectF, c1, c2 uint32) uintptr {
	g1, g2 := gpColor(c1), gpColor(c2)
	p1 := pointI{int32(r.X), int32(r.Y)}
	p2 := pointI{int32(r.X), int32(r.Y) + int32(r.H)}
	b, _, _ := pLineBrush.Call(
		uintptr(unsafe.Pointer(&g1)), uintptr(unsafe.Pointer(&g2)),
		uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)), 2)
	return b
}

// roundPath — прямоугольник со скруглёнными углами (по часовой стрелке).
func roundPath(x, y, w, h, rad int) uintptr {
	p, _, _ := pCreatePath.Call(0, 0)
	if p == 0 {
		return 0
	}
	d := 2 * rad
	type ii = int32
	pAddPathArc.Call(p, uintptr(ii(x)), uintptr(ii(y)), uintptr(ii(d)), uintptr(ii(d)), 180, 90)
	pAddPathArc.Call(p, uintptr(ii(x+w-d)), uintptr(ii(y)), uintptr(ii(d)), uintptr(ii(d)), 270, 90)
	pAddPathArc.Call(p, uintptr(ii(x+w-d)), uintptr(ii(y+h-d)), uintptr(ii(d)), uintptr(ii(d)), 0, 90)
	pAddPathArc.Call(p, uintptr(ii(x)), uintptr(ii(y+h-d)), uintptr(ii(d)), uintptr(ii(d)), 90, 90)
	pAddPathLine.Call(p, uintptr(ii(x)), uintptr(ii(y+rad)))
	return p
}

func fillRound(g uintptr, x, y, w, h, rad int, brush uintptr) {
	p := roundPath(x, y, w, h, rad)
	if p == 0 {
		return
	}
	pFillPath.Call(g, brush, p)
	pDelPath.Call(p)
}

func strokeRound(g uintptr, x, y, w, h, rad int, color uint32) {
	p := roundPath(x, y, w, h, rad)
	if p == 0 {
		return
	}
	pen, _, _ := pCreatePen.Call(uintptr(gpColor(color)), uintptr(0x00020000), 1)
	pDrawPath.Call(g, pen, p)
	pDelPen.Call(pen)
	pDelPath.Call(p)
}

// ---------- шрифты GDI+ ----------

type gpFont struct {
	family, font, format uintptr
}

func gpLoadFont(px16 float64, bold bool) *gpFont {
	f := &gpFont{}
	f.family, _, _ = pCreateFontFamily.Call(uintptr(unsafe.Pointer(ws("Segoe UI"))), 0)
	style := uint32(0)
	if bold {
		style = 1 // FontStyleBold
	}
	f.font, _, _ = pCreateGpFont.Call(f.family, uintptr(int32(px16*4/3+0.5)), uintptr(style), 2 /*UnitPoint*/, 0)
	f.format, _, _ = pGenStrFormat.Call()
	pSetStrAlign.Call(f.format, 1 /*StringAlignmentCenter*/)
	return f
}

func (f *gpFont) free() {
	if f.font != 0 {
		pDelGpFont.Call(f.font)
	}
	if f.family != 0 {
		pDelFontFamily.Call(f.family)
	}
	if f.format != 0 {
		pDelStrFormat.Call(f.format)
	}
}

func gpText(g uintptr, f *gpFont, s string, r rectF, color uint32) {
	brush := gpSolid(color)
	if brush != 0 {
		u16 := utf16(s)
		pDrawString.Call(g, uintptr(unsafe.Pointer(&u16[0])), uintptr(int32(len(u16)-1)),
			f.font, uintptr(unsafe.Pointer(&r)), f.format, brush)
		pDelBrush.Call(brush)
	}
}

func utf16(s string) []uint16 {
	u, _ := syscall.UTF16FromString(s)
	return u
}

// ---------- куб ----------

func loadCube() {
	st, _, _ := pCreateStreamHGlobal.Call(0, 1 /*delete on release*/)
	_ = st
	// CreateStreamOnHGlobal без готового HGLOBAL не подходит: аллокируем сами.
	hg, _, _ := pGlobalAlloc.Call(0x0002 /*GMEM_MOVEABLE*/, uintptr(len(cubePNG)))
	if hg == 0 {
		return
	}
	p, _, _ := pGlobalLock.Call(hg)
	if p != 0 {
		copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(cubePNG)), cubePNG)
	}
	pGlobalUnlock.Call(hg)
	var stream uintptr
	s, _, _ := pCreateStreamHGlobal.Call(hg, 1, uintptr(unsafe.Pointer(&stream)))
	if s != 0 || stream != 0 {
		img, _, _ := pCreateBitmap.Call(stream, uintptr(unsafe.Pointer(&cubeImage)))
		_ = img
	}
}

// ---------- пинг серверов ----------

func pingServer(host string) int {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", host+":25565", 3*time.Second)
	if err != nil {
		return -1
	}
	conn.Close()
	return int(time.Since(start).Milliseconds())
}

func probePings() {
	ru := pingServer(server)
	w := pingServer(serverWorld)
	pingMu.Lock()
	pingRU, pingWorld = ru, w
	pingMu.Unlock()
	pPostMessage.Call(mainWin, wmAppPing, 0, 0)
}

func pickServer() (string, string) {
	pingMu.Lock()
	ru, w := pingRU, pingWorld
	pingMu.Unlock()
	switch {
	case ru >= 0 && (w < 0 || ru <= w):
		return server, "РФ"
	case w >= 0:
		return serverWorld, "мир"
	default:
		return server, "РФ"
	}
}

// ---------- сообщения приложения ----------

const (
	wmAppPing     = 0x8000 + 1 // WM_APP+1: пинги обновились
	wmAppStatus   = 0x8000 + 2 // WM_APP+2: lparam = *string
	wmAppGameSeen = 0x8000 + 3 // WM_APP+3: окно Minecraft найдено
)

func postStatus(s string) {
	p := new(string)
	*p = s
	pPostMessage.Call(mainWin, wmAppStatus, 0, uintptr(unsafe.Pointer(p)))
}

// ---------- главный цикл ----------

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "--play" {
		runPlay(os.Args[2:])
		return
	}
	if setupBuild == "yes" {
		runSetup()
		return
	}
	runtime.LockOSThread()
	gpi := gdiplusStartupInput{Version: 1}
	pGdiplusStartup.Call(uintptr(unsafe.Pointer(&gpToken)), uintptr(unsafe.Pointer(&gpi)), 0)
	defer pGdiplusShutdown.Call(gpToken)
	loadCube()

	inst, _, _ := pGetModuleHandle.Call(0)
	hwnd := createMainWindow(inst)
	if hwnd == 0 {
		return
	}
	mainWin = hwnd
	go func() { time.Sleep(300 * time.Millisecond); probePings() }()

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	pDisposeImage.Call(cubeImage)
	pGdiplusShutdown.Call(gpToken)
}

func createMainWindow(inst uintptr) uintptr {
	wc := wndClassEx{
		Size:       uint32(unsafe.Sizeof(wndClassEx{})),
		Proc:       syscall.NewCallback(mainWndProc),
		Instance:   inst,
		Cursor:     loadCursor("IDC_ARROW"),
		Background: 0,
		Name:       ws("HomecraftMain"),
	}
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	// Клиентская область 900x552.
	var rc struct{ L, T, R, B int32 }
	rc.R, rc.B = int32(windowW), int32(windowH)
	style := 0x00CF0000 | 0x00000000 // WS_OVERLAPPEDWINDOW
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), uintptr(style), 0)
	w := int(rc.R - rc.L)
	h := int(rc.B - rc.T)
	x := (screenW() - w) / 2
	y := (screenH() - h) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	hwnd, _, _ := pCreateWindowEx.Call(
		0, uintptr(unsafe.Pointer(wc.Name)), uintptr(unsafe.Pointer(ws("HomeCraft"))),
		uintptr(style), uintptr(int32(x)), uintptr(int32(y)), uintptr(int32(w)), uintptr(int32(h)),
		0, 0, inst, 0)
	if hwnd == 0 {
		return 0
	}
	// Тёмная рамка заголовка.
	dark := int32(1)
	pDwmSetAttribute.Call(hwnd, 20 /*DWMWA_USE_IMMERSIVE_DARK_MODE*/, uintptr(unsafe.Pointer(&dark)), 4)

	// DPI окна.
	if d, _, _ := pGetDpiForWindow.Call(hwnd); d != 0 {
		scale = float64(d) / 96.0
	}

	// Лог-панель (скрытый EDIT).
	logBox, _, _ = pCreateWindowEx.Call(
		0x00000200 /*WS_EX_CLIENTEDGE*/, uintptr(unsafe.Pointer(ws("EDIT"))), 0,
		uintptr(0x50010000|0x00000004|0x00000800) /*WS_CHILD|WS_VISIBLE|WS_TABSTOP|ES_MULTILINE|ES_AUTOVSCROLL*/ |uintptr(0x00000800),
		uintptr(int32(px(logPanel.x))), uintptr(int32(px(logPanel.y))),
		uintptr(int32(px(logPanel.w))), uintptr(int32(px(logPanel.h))),
		hwnd, 0, inst, 0)
	mono, _, _ := pCreateFont.Call(^uintptr(12), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(ws("Consolas"))))
	pSendMessageW2.Call(logBox, 0x0030 /*WM_SETFONT*/, mono, 1)
	// Первое создание — лог скрыт.
	pShowWindow.Call(logBox, 0)
	pShowWindow.Call(hwnd, 1 /*SW_SHOWNOACTIVATE*/)
	pUpdateWindow.Call(hwnd)
	return hwnd
}

func loadCursor(name string) uintptr {
	id := uintptr(0x7F00) // IDC_ARROW
	switch name {
	case "IDC_HAND":
		id = 0x7F89
	}
	c, _, _ := pLoadCursor.Call(0, id)
	return c
}

func screenW() int {
	cw, _, _ := pGetSystemMetrics.Call(0)
	return int(int32(cw))
}

func screenH() int {
	ch, _, _ := pGetSystemMetrics.Call(1)
	return int(int32(ch))
}

var (
	pCreateSolidBrush = proc(gdi32, "CreateSolidBrush")
	pGetSystemMetrics = proc(user32, "GetSystemMetrics")
	pEnumWindows      = proc(user32, "EnumWindows")
	pSetWindowPos     = proc(user32, "SetWindowPos")
)

func mainWndProc(hwnd uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x0002: // WM_DESTROY
		pPostQuit.Call(0)
	case 0x000F: // WM_PAINT
		paintMain(hwnd)
	case 0x0014: // WM_ERASEBKGND
		return 1
	case 0x0201: // WM_LBUTTONDOWN
		onMainClick(hwnd, w, l)
	case 0x0200: // WM_MOUSEMOVE
		onMainMove(hwnd, w, l)
	case 0x02A3, 0x02A2: // WM_MOUSELEAVE
		if hover != "" {
			hover = ""
			trackIn = false
			pInvalidateRect.Call(hwnd, 0, 0)
		}
	case 0x0026, 0x0024: // WM_GETMINMAXINFO: фиксируем размер — не нужно
	case wmAppPing:
		pInvalidateRect.Call(hwnd, 0, 0)
	case wmAppStatus:
		if p := (*string)(unsafe.Pointer(l)); p != nil {
			statusText = *p
			appendLog(*p)
			pInvalidateRect.Call(hwnd, 0, 0)
		}
	case wmAppGameSeen:
		statusText = "Minecraft запущен"
		appendLog("Minecraft запущен")
		pInvalidateRect.Call(hwnd, 0, 0)
	case 0x0133: // WM_CTLCOLOREDIT — тёмный фон лога
		// Возвращаем кисть тёмного фона; цвет текста зададим SetTextColor.
		proc2 := proc(gdi32, "SetTextColor")
		proc2.Call(l, uintptr(0x00F0F0F0))
		proc3 := proc(gdi32, "SetBkColor")
		proc3.Call(l, uintptr(colLogBg))
		return logBgBrush()
	default:
		r, _, _ := pDefWindowProc.Call(hwnd, uintptr(m), w, l)
		return r
	}
	return 0
}

var logBrush uintptr

func logBgBrush() uintptr {
	if logBrush == 0 {
		b, _, _ := pCreateSolidBrush.Call(uintptr(colLogBg))
		logBrush = b
	}
	return logBrush
}

func appendLog(s string) {
	if logBox != 0 {
		line := utf16(s + "\r\n")
		// EM_SETSEL (0x00B1) в конец, EM_REPLACESEL (0x00C2).
		pSendMessage.Call(logBox, 0x00B1, ^uintptr(0), ^uintptr(0))
		pSendMessage.Call(logBox, 0x00C2, 0, uintptr(unsafe.Pointer(&line[0])))
	}
}

func hitAt(x, y int) string {
	for _, h := range []hitRect{playBtn, setBtn, logBtn} {
		if x >= h.x && x < h.x+h.w && y >= h.y && y < h.y+h.h {
			return h.name
		}
	}
	return ""
}

func onMainMove(hwnd uintptr, w, l uintptr) {
	x, y := toLogical(int(int16(l&0xFFFF)), int(int16(l>>16)))
	h := hitAt(x, y)
	if h != hover {
		hover = h
		pInvalidateRect.Call(hwnd, 0, 0)
	}
	if !trackIn {
		trackIn = true
		tm := trackMouseEvent{Size: uint32(unsafe.Sizeof(trackMouseEvent{})), Flags: 0x0002, Hwnd: hwnd}
		pTrackMouse.Call(uintptr(unsafe.Pointer(&tm)))
	}
	// Курсор-рука над кнопками.
	if h != "" {
		pSetCursor.Call(loadCursor("IDC_HAND"))
	}
}

func onMainClick(hwnd uintptr, w, l uintptr) {
	x, y := toLogical(int(int16(l&0xFFFF)), int(int16(l>>16)))
	switch hitAt(x, y) {
	case "play":
		onPlay(hwnd)
	case "settings":
		openSettings(hwnd)
	case "log":
		toggleLog(hwnd)
	}
}

func toggleLog(hwnd uintptr) {
	logVisible = !logVisible
	if logBox != 0 {
		if logVisible {
			pShowWindow.Call(logBox, 1)
		} else {
			pShowWindow.Call(logBox, 0)
		}
	}
	pInvalidateRect.Call(hwnd, 0, 0)
}

// ---------- отрисовка главного окна ----------

func paintMain(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	g, _, _ := pCreateGraphics.Call(hdc)
	if g == 0 {
		return
	}
	defer pDelGraphics.Call(g)
	pSetSmoothing.Call(g, 8)  // сглаживание
	pSetTextRender.Call(g, 3) // ClearType

	W, H := float32(windowW), float32(windowH)
	bg := gpSolid(colBg)
	pFillPath.Call(g, bg, roundPath(0, 0, int(W), int(H), 0))
	pDelBrush.Call(bg)

	// Куб.
	if cubeImage != 0 {
		s := px(96)
		pDrawImage.Call(g, cubeImage,
			0, 0, 512, 512,
			uintptr(int32(W/2-float32(s)/2)), uintptr(int32(px(56))), uintptr(int32(s)), uintptr(int32(s)),
			2 /*UnitPixel*/, 0, 0, 0)
	}

	// Заголовок.
	title := gpLoadFont(30, true)
	defer title.free()
	gpText(g, title, "HomeCraft", rectF{0, float32(px(162)), W, float32(px(44))}, colText)

	sub := gpLoadFont(13, false)
	defer sub.free()
	gpText(g, sub, neoSubtitle, rectF{0, float32(px(212)), W, float32(px(20))}, colGray)

	// Кнопка «Играть»: градиент, при наведении чуть светлее.
	f := gradFrom
	t := gradTo
	if hover == "play" {
		f = lighten(gradFrom, 20)
		t = lighten(gradTo, 20)
	}
	br := gpGrad(rectF{float32(px(playBtn.x)), float32(px(playBtn.y)), float32(px(playBtn.w)), float32(px(playBtn.h))}, f, t)
	if br != 0 {
		fillRound(g, px(playBtn.x), px(playBtn.y), px(playBtn.w), px(playBtn.h), 14, br)
		pDelBrush.Call(br)
	}
	playFont := gpLoadFont(17, true)
	defer playFont.free()
	gpText(g, playFont, "▶  Играть", rectF{float32(px(playBtn.x)), float32(px(playBtn.y + 14)), float32(px(playBtn.w)), float32(px(30))}, colText)

	// Статус.
	gpText(g, sub, statusText, rectF{0, float32(px(322)), W, float32(px(20))}, colGray)

	// Пилюля «Настройки».
	drawPill(g, setBtn, hover == "settings", "⚙  Настройки")

	// Лог-панель отрисована EDIT-ом; под ней футер.
	footer := gpLoadFont(12, false)
	defer footer.free()
	gpText(g, footer, fmt.Sprintf("Лаунчер %s · NeoForge 21.1.268 · моды из репозитория", appVersion),
		rectF{float32(px(20)), float32(px(508)), float32(px(500)), float32(px(18))}, colGray)

	logLabel := "Показать лог"
	if logVisible {
		logLabel = "Скрыть лог"
	}
	drawPill(g, logBtn, hover == "log", logLabel)
}

func drawPill(g uintptr, h hitRect, hot bool, label string) {
	c := colPill
	if hot {
		c = lighten(colPill, 18)
	}
	br := gpSolid(c)
	if br != 0 {
		fillRound(g, px(h.x), px(h.y), px(h.w), px(h.h), 15, br)
		pDelBrush.Call(br)
	}
	strokeRound(g, px(h.x), px(h.y), px(h.w), px(h.h), 15, colEdge)
	f := gpLoadFont(12, false)
	defer f.free()
	gpText(g, f, label, rectF{float32(px(h.x)), float32(px(h.y + 6)), float32(px(h.w)), float32(px(18))}, colText)
}

func lighten(c uint32, add byte) uint32 {
	r := byte(c & 0xFF)
	g := byte((c >> 8) & 0xFF)
	b := byte((c >> 16) & 0xFF)
	if int(r)+int(add) < 255 {
		r += add
	} else {
		r = 255
	}
	if int(g)+int(add) < 255 {
		g += add
	} else {
		g = 255
	}
	if int(b)+int(add) < 255 {
		b += add
	} else {
		b = 255
	}
	return rgb(r, g, b)
}

// ---------- запуск игры ----------

func onPlay(hwnd uintptr) {
	if launching {
		return
	}
	root := dataRoot()
	base := filepath.Dir(os.Args[0])
	if v := os.Getenv("HOMECRAFT_ROOT"); v != "" {
		root = v
	}
	_ = base
	s := settings{}
	if err := readJSON(filepath.Join(root, "settings.json"), &s); err != nil || s.User == "" {
		openSettings(hwnd)
		return
	}
	addr, region := pickServer()
	launching = true
	statusText = "Запускаю Minecraft · сервер " + region
	appendLog(statusText)
	pInvalidateRect.Call(hwnd, 0, 0)

	exe, _ := os.Executable()
	cmd := exec.Command(exe, "--play", s.User, addr, memGB)
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		postStatus("Не удалось запустить: " + err.Error())
		launching = false
		return
	}
	go func() {
		// Ждём окно Minecraft до 3 минут.
		found := false
		for i := 0; i < 90; i++ {
			time.Sleep(2 * time.Second)
			if windowExists("Minecraft") {
				found = true
				break
			}
		}
		if found {
			pPostMessage.Call(mainWin, wmAppGameSeen, 0, 0)
		} else {
			postStatus("Игра не стартовала — смотри лог")
		}
		launching = false
	}()
}

// windowExists ищет видимое окно с заголовком, начинающимся с prefix.
func windowExists(prefix string) bool {
	found := uint32(0)
	cb := syscall.NewCallback(func(h uintptr, l uintptr) uintptr {
		var buf [64]uint16
		n, _, _ := pGetWindowText.Call(h, uintptr(unsafe.Pointer(&buf[0])), 64)
		title := syscall.UTF16ToString(buf[:n])
		vis, _, _ := pIsWindowVisible.Call(h)
		if strings.HasPrefix(title, prefix) && vis != 0 {
			found = 1
			return 0
		}
		return 1
	})
	proc(user32, "EnumWindows").Call(cb, 0)
	return found == 1
}

// ---------- настройки ----------

var (
	setNick    uintptr
	setHover   string
	setPinging bool
)

func openSettings(owner uintptr) {
	if settingsWin != 0 {
		pSetFocus.Call(settingsWin)
		return
	}
	inst, _, _ := pGetModuleHandle.Call(0)
	wc := wndClassEx{
		Size:       uint32(unsafe.Sizeof(wndClassEx{})),
		Proc:       syscall.NewCallback(settingsWndProc),
		Instance:   inst,
		Cursor:     loadCursor("IDC_ARROW"),
		Background: 0,
		Name:       ws("HomecraftSettings"),
	}
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	var rc struct{ L, T, R, B int32 }
	rc.R, rc.B = int32(settingsW), int32(settingsH)
	style := 0x00C80000 // WS_CAPTION | WS_SYSMENU
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), uintptr(style), 0)
	w, h := int(rc.R-rc.L), int(rc.B-rc.T)

	hwnd, _, _ := pCreateWindowEx.Call(
		0x00000080 /*WS_EX_TOOLWINDOW*/, uintptr(unsafe.Pointer(wc.Name)),
		uintptr(unsafe.Pointer(ws("HomeCraft — настройки"))), uintptr(style),
		^uintptr(uint32(0x7FFFFFFF)), ^uintptr(uint32(0x7FFFFFFF)), // центр по умолчанию
		uintptr(int32(w)), uintptr(int32(h)), owner, 0, inst, 0)
	if hwnd == 0 {
		return
	}
	settingsWin = hwnd
	dark := int32(1)
	pDwmSetAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)

	// Поле ника.
	root := dataRoot()
	s := settings{}
	readJSON(filepath.Join(root, "settings.json"), &s)
	if s.User == "" {
		s.User = "Steve"
	}
	setNick, _, _ = pCreateWindowEx.Call(
		0x00000200, uintptr(unsafe.Pointer(ws("EDIT"))), 0,
		uintptr(0x50010000|0x00000080), // ES_AUTOHSCROLL
		uintptr(int32(px(24))), uintptr(int32(px(74))),
		uintptr(int32(px(settingsW-48))), uintptr(int32(px(30))),
		hwnd, 0, inst, 0)
	editFont, _, _ := pCreateFont.Call(^uintptr(14), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(ws("Segoe UI"))))
	pSendMessageW2.Call(setNick, 0x0030, editFont, 1)
	cur := utf16(s.User)
	pSendMessageW2.Call(setNick, 0x00C2 /*EM_REPLACESEL*/, 1, uintptr(unsafe.Pointer(&cur[0])))

	// Центрируем относительно владельца.
	var or struct{ L, T, R, B int32 }
	pGetWindowRect.Call(owner, uintptr(unsafe.Pointer(&or)))
	var wr struct{ L, T, R, B int32 }
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	ox := (int(or.L) + int(or.R)) / 2
	oy := (int(or.T) + int(or.B)) / 2
	pSetWindowPos := proc(user32, "SetWindowPos")
	pSetWindowPos.Call(hwnd, 0,
		uintptr(int32(ox-w/2)), uintptr(int32(oy-h/2)), 0, 0, 0x0014 /*NOSIZE|NOZORDER*/)

	pEnableWindow.Call(owner, 0)
	pShowWindow.Call(hwnd, 1)
	pSetFocus.Call(setNick)

	// Модальный цикл.
	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
		vis, _, _ := pIsWindowVisible.Call(hwnd)
		if hwnd == 0 || vis == 0 {
			break
		}
	}
}

func closeSettings(owner uintptr) {
	pEnableWindow.Call(owner, 1)
	pDestroyWindow.Call(settingsWin)
	settingsWin = 0
	setNick = 0
}

// Хит-зоны настроек (в логических пикселях окна настроек).
var (
	probeBtn  = hitRect{"probe", 24, 252, 200, 32}
	saveBtn   = hitRect{"save", 180, 330, 120, 36}
	cancelBtn = hitRect{"cancel", 316, 330, 100, 36}
)

func settingsWndProc(hwnd uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x0002: // WM_DESTROY
		if owner := pGetWindowLongPtr(hwnd, -8 /*GWLP_HWNDPARENT*/); owner != 0 {
			pEnableWindow.Call(owner, 1)
		}
		settingsWin = 0
		pPostQuit.Call(0)
	case 0x000F:
		paintSettings(hwnd)
	case 0x0014:
		return 1
	case 0x0200:
		x, y := toLogical(int(int16(l&0xFFFF)), int(int16(l>>16)))
		h := ""
		for _, b := range []hitRect{probeBtn, saveBtn, cancelBtn} {
			if x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
				h = b.name
			}
		}
		if h != setHover {
			setHover = h
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		if h != "" {
			pSetCursor.Call(loadCursor("IDC_HAND"))
		}
	case 0x0201:
		x, y := toLogical(int(int16(l&0xFFFF)), int(int16(l>>16)))
		switch {
		case inRect(x, y, probeBtn):
			setPinging = true
			pInvalidateRect.Call(hwnd, 0, 0)
			go func() {
				probePings()
				setPinging = false
				if settingsWin != 0 {
					pInvalidateRect.Call(settingsWin, 0, 0)
				}
			}()
		case inRect(x, y, saveBtn):
			saveNick(hwnd)
			closeSettings(mainWin)
			pInvalidateRect.Call(mainWin, 0, 0)
		case inRect(x, y, cancelBtn):
			closeSettings(mainWin)
		}
	case 0x0010: // WM_CLOSE
		closeSettings(mainWin)
	default:
		r, _, _ := pDefWindowProc.Call(hwnd, uintptr(m), w, l)
		return r
	}
	return 0
}

func inRect(x, y int, h hitRect) bool {
	return x >= h.x && x < h.x+h.w && y >= h.y && y < h.y+h.h
}

func saveNick(hwnd uintptr) {
	if setNick == 0 {
		return
	}
	var buf [64]uint16
	n, _, _ := pGetWindowText.Call(setNick, uintptr(unsafe.Pointer(&buf[0])), 64)
	nick := strings.TrimSpace(syscall.UTF16ToString(buf[:n]))
	if nick == "" {
		return
	}
	root := dataRoot()
	s := settings{}
	readJSON(filepath.Join(root, "settings.json"), &s)
	addr, _ := pickServer()
	s.User = nick
	s.Server = addr
	s.RAM = memGB
	writeJSON(filepath.Join(root, "settings.json"), s)
}

func paintSettings(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	g, _, _ := pCreateGraphics.Call(hdc)
	if g == 0 {
		return
	}
	defer pDelGraphics.Call(g)
	pSetSmoothing.Call(g, 8)
	pSetTextRender.Call(g, 3)

	W := float32(settingsW)
	bg := gpSolid(colBg)
	pFillPath.Call(g, bg, roundPath(0, 0, settingsW, settingsH, 0))
	pDelBrush.Call(bg)

	f := gpLoadFont(13, false)
	defer f.free()
	fb := gpLoadFont(16, true)
	defer fb.free()

	gpText(g, fb, "Настройки", rectF{0, float32(px(16)), W, float32(px(24))}, colText)
	gpText(g, f, "Ник в Minecraft", rectF{float32(px(24)), float32(px(52)), float32(px(200)), float32(px(18))}, colGray)

	// Рамка вокруг поля ника.
	strokeRound(g, px(24), px(74), px(settingsW-48), px(30), 8, colEdge)

	gpText(g, f, "Сервер выбирается автоматически по пингу", rectF{float32(px(24)), float32(px(130)), float32(px(settingsW - 48)), float32(px(18))}, colGray)

	pingMu.Lock()
	ru, wr := pingRU, pingWorld
	pingMu.Unlock()
	pingText := fmt.Sprintf("РФ: %s   ·   Международный: %s", fmtPing(ru), fmtPing(wr))
	gpText(g, f, pingText, rectF{float32(px(24)), float32(px(160)), float32(px(settingsW - 48)), float32(px(18))}, colText)

	gpText(g, f, "Память: "+memGB+" ГБ", rectF{float32(px(24)), float32(px(200)), float32(px(200)), float32(px(18))}, colGray)

	if setPinging {
		drawPillSettings(g, probeBtn, false, "Проверяю…")
	} else {
		drawPillSettings(g, probeBtn, setHover == "probe", "Проверить маршруты")
	}

	// Сохранить — градиентная.
	fr := gradFrom
	t := gradTo
	if setHover == "save" {
		fr = lighten(gradFrom, 20)
		t = lighten(gradTo, 20)
	}
	br := gpGrad(rectF{float32(px(saveBtn.x)), float32(px(saveBtn.y)), float32(px(saveBtn.w)), float32(px(saveBtn.h))}, fr, t)
	if br != 0 {
		fillRound(g, px(saveBtn.x), px(saveBtn.y), px(saveBtn.w), px(saveBtn.h), 10, br)
		pDelBrush.Call(br)
	}
	fs := gpLoadFont(14, true)
	defer fs.free()
	gpText(g, fs, "Сохранить", rectF{float32(px(saveBtn.x)), float32(px(saveBtn.y + 8)), float32(px(saveBtn.w)), float32(px(20))}, colText)

	drawPillSettings(g, cancelBtn, setHover == "cancel", "Отмена")
}

func drawPillSettings(g uintptr, h hitRect, hot bool, label string) {
	c := colPill
	if hot {
		c = lighten(colPill, 18)
	}
	br := gpSolid(c)
	if br != 0 {
		fillRound(g, px(h.x), px(h.y), px(h.w), px(h.h), 10, br)
		pDelBrush.Call(br)
	}
	strokeRound(g, px(h.x), px(h.y), px(h.w), px(h.h), 10, colEdge)
	f := gpLoadFont(12, false)
	defer f.free()
	gpText(g, f, label, rectF{float32(px(h.x)), float32(px(h.y + 8)), float32(px(h.w)), float32(px(18))}, colText)
}

func fmtPing(ms int) string {
	if ms < 0 {
		return "—"
	}
	return fmt.Sprintf("%d мс", ms)
}

// pGetWindowLongPtr — обёртка для GWLP_HWNDPARENT.
func pGetWindowLongPtr(hwnd uintptr, idx int) uintptr {
	r, _, _ := proc(user32, "GetWindowLongPtrW").Call(hwnd, uintptr(idx))
	return r
}

// ---------- скрытые режимы движка ----------

func runPlay(args []string) {
	runtime.LockOSThread()
	if len(args) != 3 {
		return
	}
	root := dataRoot()
	unlock, err := lockRoot(root)
	if err != nil {
		return
	}
	defer unlock()
	_ = play(root, args[0], args[1], args[2], func(string) {})
}

func runSetup() {
	runtime.LockOSThread()
	root := dataRoot()
	installed := filepath.Join(root, "HomecraftLauncher.exe")
	self, err := os.Executable()
	if err != nil {
		return
	}
	if sameExecutable(self, installed) {
		return // уже установлен — просто открываем интерфейс
	}
	if err := installLauncher(root, self, installed); err != nil {
		return
	}
	hide := exec.Command(installed)
	hideConsole(hide)
	_ = hide.Start()
}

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

// Заглушка: полный путь к данным лаунчера.
func dataRoot() string {
	if v := os.Getenv("HOMECRAFT_ROOT"); v != "" {
		return v
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "HomecraftLauncher")
}

var _ = errors.New
