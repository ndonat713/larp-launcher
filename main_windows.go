//go:build windows

package main

// LARP Launcher - Windows GUI (pure Win32 + GDI via syscall, no external deps).
// Rockstar-Launcher-like dark layout with a GTA VI inspired sunset hero.

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

func init() { runtime.LockOSThread() } // Win32 message loop must stay on one OS thread

// ------------------------------------------------------------------ win32

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	msimg32  = syscall.NewLazyDLL("msimg32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassEx    = user32.NewProc("RegisterClassExW")
	pCreateWindowEx     = user32.NewProc("CreateWindowExW")
	pDefWindowProc      = user32.NewProc("DefWindowProcW")
	pGetMessage         = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessage    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pPostMessage        = user32.NewProc("PostMessageW")
	pShowWindow         = user32.NewProc("ShowWindow")
	pUpdateWindow       = user32.NewProc("UpdateWindow")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pInvalidateRect     = user32.NewProc("InvalidateRect")
	pLoadCursor         = user32.NewProc("LoadCursorW")
	pSetCursor          = user32.NewProc("SetCursor")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pTrackMouseEvent    = user32.NewProc("TrackMouseEvent")
	pScreenToClient     = user32.NewProc("ScreenToClient")
	pSetCapture         = user32.NewProc("SetCapture")
	pReleaseCapture     = user32.NewProc("ReleaseCapture")
	pSetTimer           = user32.NewProc("SetTimer")
	pDrawText           = user32.NewProc("DrawTextW")
	pFillRect           = user32.NewProc("FillRect")
	pMessageBox         = user32.NewProc("MessageBoxW")
	pSendMessage        = user32.NewProc("SendMessageW")
	pCreateIcon         = user32.NewProc("CreateIcon")
	pSetProcessDPIAware = user32.NewProc("SetProcessDPIAware")
	pGetDC              = user32.NewProc("GetDC")
	pReleaseDC          = user32.NewProc("ReleaseDC")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pCreatePen              = gdi32.NewProc("CreatePen")
	pCreateFont             = gdi32.NewProc("CreateFontW")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pSetTextCharExtra       = gdi32.NewProc("SetTextCharacterExtra")
	pGetStockObject         = gdi32.NewProc("GetStockObject")
	pSetDCBrushColor        = gdi32.NewProc("SetDCBrushColor")
	pCreateEllipticRgn      = gdi32.NewProc("CreateEllipticRgn")
	pCreateRoundRectRgn     = gdi32.NewProc("CreateRoundRectRgn")
	pSelectClipRgn          = gdi32.NewProc("SelectClipRgn")
	pPolygon                = gdi32.NewProc("Polygon")
	pMoveToEx               = gdi32.NewProc("MoveToEx")
	pLineTo                 = gdi32.NewProc("LineTo")
	pGetDeviceCaps          = gdi32.NewProc("GetDeviceCaps")
	pGradientFill           = msimg32.NewProc("GradientFill")

	pSHBrowseForFolder   = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	pShellExecute        = shell32.NewProc("ShellExecuteW")
	pShellExecuteEx      = shell32.NewProc("ShellExecuteExW")
	pWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	pGetExitCodeProcess  = kernel32.NewProc("GetExitCodeProcess")
	pCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	pCoTaskMemFree       = ole32.NewProc("CoTaskMemFree")
	pGetModuleHandle     = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex         = kernel32.NewProc("CreateMutexW")
)

const (
	wmDestroy     = 0x0002
	wmPaint       = 0x000F
	wmEraseBkgnd  = 0x0014
	wmSetCursor   = 0x0020
	wmNCHitTest   = 0x0084
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmMouseLeave  = 0x02A3
	wmTimer       = 0x0113
	wmAppRefresh  = 0x8001
	wmAppBrowse   = 0x8002
	wmAppAsk      = 0x8003

	htClient  = 1
	htCaption = 2

	wsPopup       = 0x80000000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsExAppWindow = 0x00040000

	swShow     = 5
	swMinimize = 6
)

type point struct{ x, y int32 }
type rc struct{ l, t, r, b int32 }

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type paintStruct struct {
	hdc       uintptr
	erase     int32
	paint     rc
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

type trackMouse struct {
	size      uint32
	flags     uint32
	hwnd      uintptr
	hoverTime uint32
}

type browseInfo struct {
	owner       uintptr
	root        uintptr
	displayName *uint16
	title       *uint16
	flags       uint32
	fn          uintptr
	lParam      uintptr
	image       int32
}

type triVertex struct {
	x, y                    int32
	red, green, blue, alpha uint16
}
type gradRect struct{ ul, lr uint32 }

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func rgb(r, g, b int) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

func lerpC(c1, c2 uint32, t float64) uint32 {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	f := func(sh uint) uint32 {
		a, b := float64((c1>>sh)&0xFF), float64((c2>>sh)&0xFF)
		return uint32(a+(b-a)*t+0.5) << sh
	}
	return f(0) | f(8) | f(16)
}

// ------------------------------------------------------------------ theme

var (
	colBg       = rgb(14, 8, 25)
	colTrack    = rgb(38, 26, 61)
	colPink     = rgb(255, 61, 129)
	colOrange   = rgb(255, 154, 60)
	colText     = rgb(255, 255, 255)
	colSub      = rgb(184, 169, 214)
	colDim      = rgb(141, 127, 176)
	colOutline  = rgb(91, 70, 133)
	colDisabled = rgb(58, 47, 82)
)

type skyStop struct {
	t float64
	c uint32
}

var skyStops = []skyStop{
	{0, rgb(20, 8, 46)}, {0.40, rgb(61, 15, 107)}, {0.72, rgb(214, 36, 110)}, {1, rgb(255, 138, 61)},
}

func skyColor(t float64) uint32 {
	for i := 1; i < len(skyStops); i++ {
		if t <= skyStops[i].t {
			a, b := skyStops[i-1], skyStops[i]
			return lerpC(a.c, b.c, (t-a.t)/(b.t-a.t))
		}
	}
	return skyStops[len(skyStops)-1].c
}

// ------------------------------------------------------------------ app state

type state struct {
	title, sub                  string
	progress                    float64 // <0 = indeterminate
	busy, running, isErr        bool
	buildLine, shaderLine, game string
	series                      string // "X" or "S"
	skipIntro, debug            bool
	lStatus, lAvail             string // launcher tab
	lBusy                       bool
	compVer                     [2]string // installed add-on versions (Streamline, MFG Unlocker)
	compMsg                     string    // add-ons tab message
}

type layout struct {
	W, H, heroH int32
	btn         [24]rc // 0 play, 1 game folder, 2 check updates, 3 minimize, 4 close, 5 Series X, 6 Series S, 7 tab Home, 8 tab Settings, 9 skip-intro checkbox, 10 debug checkbox, 11 tab Launcher, 12 launcher update button, 13-16 language buttons (en, hu, de, pl), 17-19 GPU auto/nvidia/amd, 20 tab Add-ons, 21 Streamline checkbox, 22 MFG Unlocker checkbox, 23 Defender exclusion button (Launcher tab)
}

type fonts struct{ title, tag, h1, body, small, btn, btnS, tbar, tbarB uintptr }

type app struct {
	hwnd    uintptr
	exeDir  string // where the launcher exe and its settings live
	root    string // parent of the Larp folder (= exeDir, or its parent if the exe sits inside a Larp folder)
	larpDir string
	cfg     Config
	client  *http.Client
	ctx     context.Context
	cancel  context.CancelFunc
	scale   float64
	lay     layout
	f       fonts

	stockBrush, nullPen, palmBrush, whitePen uintptr

	hover, pressed int
	detectedGPU    string // "nvidia" | "amd" | ""
	tab            int    // 0 = home, 1 = settings, 2 = launcher, 3 = add-ons (UI thread only)
	restarted      bool   // started by a launcher self-update (--restarted)
	launcherDone   bool   // start-up launcher check already ran (guarded by mu)
	gpuAsk         bool   // GPU changed by hand: confirm before installing (guarded by mu)
	gpuPrev        string // GPU setting before that change (guarded by mu)
	tracking       bool
	browseCh       chan string
	askCh          chan bool
	askText        string // guarded by mu
	askDefNo       bool   // guarded by mu: make "No" the default button

	mu   sync.Mutex
	st   state
	lNew *launcherUpdate
}

type launcherUpdate struct {
	asset *Asset
	ver   Version
}

func tabOf(i int) int {
	switch i {
	case 8:
		return 1
	case 11:
		return 2
	case 20:
		return 3
	}
	return 0
}

var theApp *app

func (a *app) sc(v float64) int32 { return int32(v*a.scale + 0.5) }

func (a *app) snapshot() state {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.st
}

func (a *app) update(f func(s *state)) {
	a.mu.Lock()
	f(&a.st)
	a.mu.Unlock()
	pPostMessage.Call(a.hwnd, wmAppRefresh, 0, 0)
}

func (a *app) setStatus(title, sub string, progress float64) {
	a.update(func(s *state) { s.title, s.sub, s.progress = title, sub, progress })
}

// ------------------------------------------------------------------ drawing helpers

func (a *app) fill(hdc uintptr, r rc, col uint32) {
	pSetDCBrushColor.Call(hdc, uintptr(col))
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), a.stockBrush)
}

func grad(hdc uintptr, r rc, c1, c2 uint32, vertical bool) {
	if r.r <= r.l || r.b <= r.t {
		return
	}
	v := [2]triVertex{
		{r.l, r.t, uint16(c1&0xFF) << 8, uint16((c1>>8)&0xFF) << 8, uint16((c1>>16)&0xFF) << 8, 0},
		{r.r, r.b, uint16(c2&0xFF) << 8, uint16((c2>>8)&0xFF) << 8, uint16((c2>>16)&0xFF) << 8, 0},
	}
	g := gradRect{0, 1}
	mode := uintptr(0) // GRADIENT_FILL_RECT_H
	if vertical {
		mode = 1
	}
	pGradientFill.Call(hdc, uintptr(unsafe.Pointer(&v[0])), 2, uintptr(unsafe.Pointer(&g)), 1, mode)
}

func roundGrad(hdc uintptr, r rc, c1, c2 uint32, radius int32, vertical bool) {
	rgn, _, _ := pCreateRoundRectRgn.Call(uintptr(r.l), uintptr(r.t), uintptr(r.r+1), uintptr(r.b+1), uintptr(radius*2), uintptr(radius*2))
	pSelectClipRgn.Call(hdc, rgn)
	grad(hdc, r, c1, c2, vertical)
	pSelectClipRgn.Call(hdc, 0)
	pDeleteObject.Call(rgn)
}

func (a *app) text(hdc uintptr, s string, font uintptr, col uint32, r rc, flags uintptr, extra int32) {
	pSelectObject.Call(hdc, font)
	pSetTextColor.Call(hdc, uintptr(col))
	pSetTextCharExtra.Call(hdc, uintptr(extra))
	pDrawText.Call(hdc, uintptr(unsafe.Pointer(u16(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
	pSetTextCharExtra.Call(hdc, 0)
}

const (
	dtLeft       = 0x0
	dtCenter     = 0x1
	dtVCenter    = 0x4
	dtSingle     = 0x20
	dtNoPrefix   = 0x800
	dtNoClip     = 0x100
	dtPathEllips = 0x4000
	dtEndEllips  = 0x8000
)

func (a *app) mkFont(h float64, weight int, face string) uintptr {
	f, _, _ := pCreateFont.Call(uintptr(-a.sc(h)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5 /*CLEARTYPE*/, 0, uintptr(unsafe.Pointer(u16(face))))
	return f
}

func (a *app) polygon(hdc uintptr, pts []point) {
	pPolygon.Call(hdc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
}

func (a *app) palm(hdc uintptr, bx, by, height, lean float64) {
	pSelectObject.Call(hdc, a.palmBrush)
	pSelectObject.Call(hdc, a.nullPen)
	tw := float64(a.sc(5))
	tx, ty := bx+lean, by-height
	a.polygon(hdc, []point{
		{int32(bx - tw*1.4), int32(by)}, {int32(bx + tw*1.4), int32(by)},
		{int32(tx + tw*0.5), int32(ty)}, {int32(tx - tw*0.5), int32(ty)},
	})
	L := height * 0.55
	for _, deg := range []float64{-178, -152, -125, -98, -78, -52, -26, -2} {
		ang := deg * math.Pi / 180
		dx, dy := math.Cos(ang), math.Sin(ang)
		droop := L * 0.38
		if deg < -60 && deg > -120 {
			droop = L * 0.10
		}
		mx, my := tx+dx*L*0.55, ty+dy*L*0.55-L*0.16
		ex, ey := tx+dx*L, ty+dy*L+droop
		w := L * 0.09
		a.polygon(hdc, []point{
			{int32(tx), int32(ty)},
			{int32(mx - dy*w), int32(my + dx*w)},
			{int32(ex), int32(ey)},
			{int32(mx + dy*w), int32(my - dx*w)},
		})
	}
}

func hash(i int) int { x := uint32(i)*2654435761 + 12345; x ^= x >> 15; return int(x & 0x7FFFFFFF) }

func (a *app) drawHero(hdc uintptr, st state) {
	W, heroH := a.lay.W, a.lay.heroH
	// sky
	for y := int32(0); y < heroH; y += 2 {
		a.fill(hdc, rc{0, y, W, y + 2}, skyColor(float64(y)/float64(heroH)))
	}
	// sun
	cx, cy, r := int32(float64(W)*0.70), int32(float64(heroH)*0.68), a.sc(138)
	rgn, _, _ := pCreateEllipticRgn.Call(uintptr(cx-r), uintptr(cy-r), uintptr(cx+r), uintptr(cy+r))
	pSelectClipRgn.Call(hdc, rgn)
	grad(hdc, rc{cx - r, cy - r, cx + r, cy + r}, rgb(255, 226, 102), rgb(255, 61, 129), true)
	for i := 0; i < 7; i++ {
		y0 := cy + int32(float64(r)*0.02) + int32(float64(i)*float64(r)*0.15)
		th := a.sc(2) + int32(i)*a.sc(1.8)
		a.fill(hdc, rc{cx - r, y0, cx + r, y0 + th}, skyColor(float64(y0+th/2)/float64(heroH)))
	}
	pSelectClipRgn.Call(hdc, 0)
	pDeleteObject.Call(rgn)

	// skyline (two layers)
	backH := []int{70, 112, 88, 142, 96, 124, 160, 102, 132, 82, 150, 108, 92, 138, 116, 76, 146, 100}
	frontH := []int{48, 74, 58, 92, 66, 104, 54, 84, 70, 96, 60, 80}
	for i, x := 0, int32(0); x < W; i, x = i+1, x+a.sc(36) {
		h := a.sc(float64(backH[i%len(backH)]) * 1.1)
		a.fill(hdc, rc{x, heroH - h, x + a.sc(40), heroH}, rgb(46, 13, 84))
	}
	for i, x := 0, int32(a.sc(10)); x < W; i, x = i+1, x+a.sc(52) {
		h := a.sc(float64(frontH[(i*5)%len(frontH)]) * 1.15)
		bw := a.sc(46)
		a.fill(hdc, rc{x, heroH - h, x + bw, heroH}, rgb(20, 6, 40))
		for wy := heroH - h + a.sc(8); wy < heroH-a.sc(10); wy += a.sc(12) {
			for wx := x + a.sc(7); wx < x+bw-a.sc(9); wx += a.sc(10) {
				if hash(i*131+int(wy)*7+int(wx))%6 == 0 {
					a.fill(hdc, rc{wx, wy, wx + a.sc(3), wy + a.sc(4)}, rgb(255, 154, 213))
				}
			}
		}
	}
	// palms
	hh := float64(heroH)
	a.palm(hdc, float64(W)*0.045, hh, hh*0.74, float64(a.sc(26)))
	a.palm(hdc, float64(W)*0.545, hh, hh*0.60, -float64(a.sc(22)))
	a.palm(hdc, float64(W)*0.955, hh, hh*0.80, -float64(a.sc(30)))

	// title
	big := rc{a.sc(52), a.sc(104), a.sc(560), a.sc(230)}
	sh := big
	sh.l, sh.t = sh.l+a.sc(5), sh.t+a.sc(5)
	a.text(hdc, "LARP", a.f.title, colPink, sh, dtLeft|dtSingle|dtNoClip, a.sc(6))
	a.text(hdc, "LARP", a.f.title, colText, big, dtLeft|dtSingle|dtNoClip, a.sc(6))
	a.text(hdc, tr("tagline"), a.f.tag, rgb(255, 214, 235), rc{a.sc(58), a.sc(236), a.sc(560), a.sc(266)}, dtLeft|dtSingle|dtNoClip, a.sc(7))
}

func (a *app) hot(i int, enabled bool) bool { return enabled && a.hover == i }

func (a *app) button(hdc uintptr, i int, label string, font uintptr, enabled, primary bool) {
	r := a.lay.btn[i]
	hov := a.hot(i, enabled)
	if primary {
		if enabled {
			c1, c2 := colPink, colOrange
			if hov {
				c1, c2 = lerpC(c1, colText, 0.18), lerpC(c2, colText, 0.18)
			}
			if a.pressed == i {
				c1, c2 = lerpC(c1, 0, 0.2), lerpC(c2, 0, 0.2)
			}
			roundGrad(hdc, r, c1, c2, a.sc(8), false)
			a.text(hdc, label, font, colText, r, dtCenter|dtVCenter|dtSingle|dtNoPrefix, a.sc(3))
		} else {
			roundGrad(hdc, r, colDisabled, colDisabled, a.sc(8), false)
			a.text(hdc, label, font, colDim, r, dtCenter|dtVCenter|dtSingle|dtNoPrefix, a.sc(3))
		}
		return
	}
	// secondary: outlined
	rgn, _, _ := pCreateRoundRectRgn.Call(uintptr(r.l), uintptr(r.t), uintptr(r.r+1), uintptr(r.b+1), uintptr(a.sc(12)), uintptr(a.sc(12)))
	pSelectClipRgn.Call(hdc, rgn)
	edge := colOutline
	if !enabled {
		edge = colDisabled
	} else if hov {
		edge = colPink
	}
	a.fill(hdc, r, edge)
	in := rc{r.l + a.sc(1.5), r.t + a.sc(1.5), r.r - a.sc(1.5), r.b - a.sc(1.5)}
	bg := rgb(22, 14, 40)
	if hov {
		bg = rgb(44, 30, 72)
	}
	a.fill(hdc, in, bg)
	pSelectClipRgn.Call(hdc, 0)
	pDeleteObject.Call(rgn)
	tc := colSub
	if !enabled {
		tc = colDisabled
	} else if hov {
		tc = colText
	}
	a.text(hdc, label, font, tc, r, dtCenter|dtVCenter|dtSingle|dtNoPrefix, a.sc(1))
}

func (a *app) seg(hdc uintptr, i int, label string, selected, enabled bool) {
	if selected {
		r := a.lay.btn[i]
		c1, c2 := colPink, colOrange
		if !enabled {
			c1, c2 = colDisabled, colDisabled
		}
		roundGrad(hdc, r, c1, c2, a.sc(6), false)
		tc := colText
		if !enabled {
			tc = colDim
		}
		a.text(hdc, label, a.f.tbarB, tc, r, dtCenter|dtVCenter|dtSingle|dtNoPrefix, a.sc(1))
		return
	}
	a.button(hdc, i, label, a.f.tbarB, enabled, false)
}

func (a *app) checkbox(hdc uintptr, i int, label string, checked, enabled bool) {
	r := a.lay.btn[i]
	hov := a.hot(i, enabled)
	bs := a.sc(24)
	box := rc{r.l, r.t + (r.b-r.t-bs)/2, r.l + bs, r.t + (r.b-r.t-bs)/2 + bs}
	switch {
	case checked && enabled:
		c1, c2 := colPink, colOrange
		if hov {
			c1, c2 = lerpC(c1, colText, 0.18), lerpC(c2, colText, 0.18)
		}
		roundGrad(hdc, box, c1, c2, a.sc(5), false)
	default:
		edge := colOutline
		if !enabled {
			edge = colDisabled
		} else if hov {
			edge = colPink
		}
		roundGrad(hdc, box, edge, edge, a.sc(5), false)
		in := rc{box.l + a.sc(2), box.t + a.sc(2), box.r - a.sc(2), box.b - a.sc(2)}
		bg := rgb(22, 14, 40)
		if checked {
			bg = colDisabled
		}
		roundGrad(hdc, in, bg, bg, a.sc(4), false)
	}
	if checked {
		pSelectObject.Call(hdc, a.whitePen)
		pMoveToEx.Call(hdc, uintptr(box.l+a.sc(6)), uintptr(box.t+a.sc(12)), 0)
		pLineTo.Call(hdc, uintptr(box.l+a.sc(10)), uintptr(box.b-a.sc(7)))
		pLineTo.Call(hdc, uintptr(box.r-a.sc(5)), uintptr(box.t+a.sc(7)))
	}
	tc := colSub
	if !enabled {
		tc = colDisabled
	} else if hov {
		tc = colText
	}
	a.text(hdc, label, a.f.body, tc, rc{box.r + a.sc(12), r.t, r.r, r.b}, dtLeft|dtVCenter|dtSingle|dtNoPrefix, 0)
}

func (a *app) drawPanel(hdc uintptr, st state) {
	W, H, hy := a.lay.W, a.lay.H, a.lay.heroH
	a.fill(hdc, rc{0, hy, W, H}, colBg)
	grad(hdc, rc{0, hy, W, hy + a.sc(3)}, colPink, colOrange, false)

	x0 := a.sc(52)
	barW := a.sc(520)
	lw := x0 + barW + a.sc(40)
	enabled := !st.busy && !st.running

	if a.tab == 3 {
		names := []string{componentList[0].Name, componentList[1].Name}
		a.text(hdc, tr("lbl_addons"), a.f.tbarB, colDim, rc{x0, hy + a.sc(18), x0 + a.sc(400), hy + a.sc(36)}, dtLeft|dtSingle|dtNoClip, a.sc(2))
		for k := 0; k < 2; k++ {
			a.checkbox(hdc, 21+k, names[k], getCompWanted(k), enabled)
			ver := tr("comp_not_inst")
			if st.compVer[k] != "" {
				ver = tr("comp_installed", st.compVer[k])
			}
			r := a.lay.btn[21+k]
			a.text(hdc, ver, a.f.small, colDim, rc{r.r + a.sc(20), r.t, W - x0, r.b}, dtLeft|dtVCenter|dtSingle|dtNoPrefix|dtEndEllips, 0)
		}
		a.text(hdc, tr("comp_note"), a.f.small, colDim, rc{x0, hy + a.sc(138), W - x0, hy + a.sc(156)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
		a.text(hdc, tr("comp_note2"), a.f.small, colDim, rc{x0, hy + a.sc(158), W - x0, hy + a.sc(176)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
		a.text(hdc, st.compMsg, a.f.small, colSub, rc{x0, hy + a.sc(176), W - x0, hy + a.sc(196)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
		return
	}
	if a.tab == 2 {
		right := a.sc(520)
		a.text(hdc, "LARP Launcher", a.f.h1, colText, rc{x0, hy + a.sc(22), right, hy + a.sc(60)}, dtLeft|dtSingle|dtNoPrefix, 0)
		a.text(hdc, tr("l_version", launcherVersion), a.f.body, colSub, rc{x0, hy + a.sc(62), right, hy + a.sc(86)}, dtLeft|dtSingle|dtNoPrefix, 0)
		src := tr("l_src_unset")
		if a.cfg.LauncherRepo != "" {
			src = tr("l_src", a.cfg.LauncherRepo)
		}
		a.text(hdc, src, a.f.small, colDim, rc{x0, hy + a.sc(90), right, hy + a.sc(110)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
		a.text(hdc, st.lStatus, a.f.body, colSub, rc{x0, hy + a.sc(110), right, hy + a.sc(134)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
		lbl := tr("btn_check_launcher")
		if st.lAvail != "" {
			lbl = tr("btn_update_to", st.lAvail)
		}
		a.button(hdc, 12, lbl, a.f.tbarB, enabled && !st.lBusy, false)
		a.button(hdc, 23, tr("btn_defender"), a.f.tbarB, enabled && !st.lBusy, false)
		// language selector (always enabled)
		a.text(hdc, tr("lbl_language"), a.f.tbarB, colDim, rc{a.lay.btn[13].l, hy + a.sc(22), a.lay.btn[13].l + a.sc(260), hy + a.sc(42)}, dtLeft|dtSingle|dtNoClip, a.sc(2))
		for k, l := range langs {
			a.seg(hdc, 13+k, l.Name, getLang() == l.Code, true)
		}
		return
	}
	if a.tab == 1 {
		lab := func(s string, x int32) {
			a.text(hdc, s, a.f.tbarB, colDim, rc{x, hy + a.sc(22), x + a.sc(260), hy + a.sc(42)}, dtLeft|dtSingle|dtNoClip, a.sc(2))
		}
		lab(tr("lbl_edition"), a.lay.btn[5].l)
		lab(tr("lbl_launch_opts"), a.lay.btn[9].l)
		lab(tr("lbl_tools"), a.lay.btn[1].l)
		a.seg(hdc, 5, "SERIES X", st.series != "S", enabled)
		a.seg(hdc, 6, "SERIES S", st.series == "S", enabled)
		det := tr("gpu_unknown")
		switch a.detectedGPU {
		case "nvidia":
			det = "NVIDIA"
		case "amd":
			det = "AMD"
		}
		a.text(hdc, tr("lbl_gpu", det), a.f.tbarB, colDim, rc{a.lay.btn[17].l, hy + a.sc(92), a.lay.btn[17].l + a.sc(300), hy + a.sc(112)}, dtLeft|dtSingle|dtNoClip, a.sc(2))
		pref := getGPUPref()
		a.seg(hdc, 17, tr("gpu_auto"), pref == "auto", enabled)
		a.seg(hdc, 18, "NVIDIA", pref == "nvidia", enabled)
		a.seg(hdc, 19, "AMD", pref == "amd", enabled)
		a.checkbox(hdc, 9, tr("chk_skip_intro"), st.skipIntro, enabled)
		a.checkbox(hdc, 10, tr("chk_debug"), st.debug, enabled)
		a.button(hdc, 1, tr("btn_game_folder"), a.f.tbarB, enabled, false)
		a.button(hdc, 2, tr("btn_check_updates"), a.f.tbarB, enabled, false)
		g := tr("game_folder_unset")
		if st.game != "" {
			g = tr("game_folder", st.game)
		}
		a.text(hdc, st.buildLine, a.f.small, colDim, rc{x0, hy + a.sc(150), W - x0, hy + a.sc(170)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
		a.text(hdc, g, a.f.small, colDim, rc{x0, hy + a.sc(170), W - x0, hy + a.sc(190)}, dtLeft|dtSingle|dtNoPrefix|dtPathEllips, 0)
		return
	}

	a.text(hdc, st.title, a.f.h1, colText, rc{x0, hy + a.sc(26), lw, hy + a.sc(64)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
	a.text(hdc, st.sub, a.f.body, colSub, rc{x0, hy + a.sc(66), lw, hy + a.sc(90)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)

	if st.busy {
		tr := rc{x0, hy + a.sc(102), x0 + barW, hy + a.sc(110)}
		roundGrad(hdc, tr, colTrack, colTrack, a.sc(4), false)
		var fr rc
		if st.progress >= 0 {
			p := math.Min(1, st.progress)
			fr = rc{tr.l, tr.t, tr.l + int32(float64(barW)*p), tr.b}
		} else {
			seg := int32(float64(barW) * 0.30)
			ms := time.Now().UnixMilli() % 1500
			pos := int32(float64(ms)/1500*float64(barW+seg)) - seg
			fr = rc{max32(tr.l, tr.l+pos), tr.t, min32(tr.r, tr.l+pos+seg), tr.b}
		}
		if fr.r > fr.l {
			rgn, _, _ := pCreateRoundRectRgn.Call(uintptr(tr.l), uintptr(tr.t), uintptr(tr.r+1), uintptr(tr.b+1), uintptr(a.sc(8)), uintptr(a.sc(8)))
			pSelectClipRgn.Call(hdc, rgn)
			grad(hdc, fr, colPink, colOrange, false)
			pSelectClipRgn.Call(hdc, 0)
			pDeleteObject.Call(rgn)
		}
	}

	y := hy + a.sc(128)
	a.text(hdc, st.buildLine, a.f.small, colDim, rc{x0, y, lw, y + a.sc(20)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
	if st.shaderLine != "" {
		a.text(hdc, tr("shader_impact", st.shaderLine), a.f.small, colDim, rc{x0, y + a.sc(20), lw, y + a.sc(40)}, dtLeft|dtSingle|dtNoPrefix|dtEndEllips, 0)
	}
	g := tr("game_folder_unset")
	if st.game != "" {
		g = tr("game_folder", st.game)
	}
	a.text(hdc, g, a.f.small, colDim, rc{x0, y + a.sc(40), lw, y + a.sc(60)}, dtLeft|dtSingle|dtNoPrefix|dtPathEllips, 0)

	label := tr("btn_play")
	switch {
	case st.running:
		label = tr("btn_running")
	case st.busy:
		label = tr("btn_wait")
	case st.isErr:
		label = tr("btn_retry")
	}
	bf := a.f.btn
	if len([]rune(label)) > 8 {
		bf = a.f.btnS
	}
	a.button(hdc, 0, label, bf, enabled, true)
	ed := "Series X"
	if st.series == "S" {
		ed = "Series S"
	}
	a.text(hdc, ed, a.f.small, colDim, rc{a.lay.btn[0].l, a.lay.btn[0].b + a.sc(10), a.lay.btn[0].r, a.lay.btn[0].b + a.sc(30)}, dtCenter|dtSingle|dtNoPrefix, 0)
}

func min32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}
func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func (a *app) drawTitlebar(hdc uintptr) {
	a.text(hdc, "LARP LAUNCHER", a.f.tbarB, rgb(240, 228, 255), rc{a.sc(20), a.sc(10), a.sc(400), a.sc(32)}, dtLeft|dtSingle|dtNoClip, a.sc(3))
	for _, i := range []int{7, 8, 11, 20} {
		r := a.lay.btn[i]
		lbl := tr("tab_home")
		switch i {
		case 8:
			lbl = tr("tab_settings")
		case 11:
			lbl = tr("tab_launcher")
		case 20:
			lbl = tr("tab_addons")
		}
		col := colSub
		if a.tab == tabOf(i) {
			col = colText
		} else if a.hover == i {
			col = rgb(235, 225, 255)
		}
		a.text(hdc, lbl, a.f.tbarB, col, r, dtCenter|dtVCenter|dtSingle|dtNoPrefix, a.sc(2))
		if a.tab == tabOf(i) {
			grad(hdc, rc{r.l + a.sc(10), r.b - a.sc(3), r.r - a.sc(10), r.b}, colPink, colOrange, false)
		}
	}
	for _, i := range []int{3, 4} {
		r := a.lay.btn[i]
		if a.hover == i {
			col := rgb(90, 56, 130)
			if i == 4 {
				col = rgb(232, 17, 35)
			}
			a.fill(hdc, r, col)
		}
		cx, cy := (r.l+r.r)/2, (r.t+r.b)/2
		d := a.sc(5)
		pSelectObject.Call(hdc, a.whitePen)
		if i == 3 {
			pMoveToEx.Call(hdc, uintptr(cx-d), uintptr(cy), 0)
			pLineTo.Call(hdc, uintptr(cx+d+1), uintptr(cy))
		} else {
			pMoveToEx.Call(hdc, uintptr(cx-d), uintptr(cy-d), 0)
			pLineTo.Call(hdc, uintptr(cx+d+1), uintptr(cy+d+1))
			pMoveToEx.Call(hdc, uintptr(cx+d), uintptr(cy-d), 0)
			pLineTo.Call(hdc, uintptr(cx-d-1), uintptr(cy+d+1))
		}
	}
	// 1px border
	b := rgb(70, 40, 110)
	W, H := a.lay.W, a.lay.H
	a.fill(hdc, rc{0, 0, W, 1}, b)
	a.fill(hdc, rc{0, H - 1, W, H}, b)
	a.fill(hdc, rc{0, 0, 1, H}, b)
	a.fill(hdc, rc{W - 1, 0, W, H}, b)
}

func (a *app) paint(hdc uintptr) {
	pSetBkMode.Call(hdc, 1) // TRANSPARENT
	st := a.snapshot()
	a.drawHero(hdc, st)
	a.drawPanel(hdc, st)
	a.drawTitlebar(hdc)
}

// ------------------------------------------------------------------ input

func (a *app) visible(i int) bool {
	switch i {
	case 0:
		return a.tab == 0
	case 1, 2, 5, 6, 9, 10, 17, 18, 19:
		return a.tab == 1
	case 12, 13, 14, 15, 16, 23:
		return a.tab == 2
	case 21, 22:
		return a.tab == 3
	}
	return true
}

func (a *app) hit(x, y int32) int {
	for i, r := range a.lay.btn {
		if !a.visible(i) {
			continue
		}
		if x >= r.l && x < r.r && y >= r.t && y < r.b {
			return i
		}
	}
	return -1
}

func (a *app) refresh() { pInvalidateRect.Call(a.hwnd, 0, 0) }

func (a *app) click(i int) {
	st := a.snapshot()
	idle := !st.busy && !st.running
	switch i {
	case 0:
		if !idle {
			return
		}
		if st.isErr {
			a.startPipeline()
		} else {
			a.play()
		}
	case 1:
		if !idle {
			return
		}
		if p := browseFolder(a.hwnd, tr("st_select_folder")); p != "" {
			if err := writeGameDir(a.larpDir, p); err != nil {
				a.setStatus(tr("st_folder_save_fail"), errText(err), -1)
			} else {
				a.refreshGameDir()
			}
		}
	case 2:
		if !idle {
			return
		}
		a.tab = 0
		a.startPipeline()
	case 5, 6:
		if !idle {
			return
		}
		sel := "X"
		if i == 6 {
			sel = "S"
		}
		saveSettings(a.exeDir, sel, st.skipIntro, st.debug)
		a.update(func(s *state) { s.series = sel })
	case 9:
		if !idle {
			return
		}
		saveSettings(a.exeDir, st.series, !st.skipIntro, st.debug)
		a.update(func(s *state) { s.skipIntro = !s.skipIntro })
	case 10:
		if !idle {
			return
		}
		saveSettings(a.exeDir, st.series, st.skipIntro, !st.debug)
		a.update(func(s *state) { s.debug = !s.debug })
	case 7, 8, 11, 20:
		a.tab = tabOf(i)
		a.hover = -1
		a.refresh()
	case 12:
		if !idle || st.lBusy {
			return
		}
		if st.lAvail != "" {
			a.applyLauncherUpdate()
		} else {
			a.checkLauncher()
		}
	case 17, 18, 19:
		if !idle {
			return
		}
		prev := getGPUPref()
		before := effectiveVariant(a.detectedGPU)
		setGPUPref([]string{"auto", "nvidia", "amd"}[i-17])
		saveSettings(a.exeDir, st.series, st.skipIntro, st.debug)
		a.refresh()
		if effectiveVariant(a.detectedGPU) != before {
			// Switching between NVIDIA and AMD by hand: the pipeline asks for confirmation
			// before it installs that FULL package (and puts the old setting back on "No").
			a.mu.Lock()
			a.gpuAsk, a.gpuPrev = true, prev
			a.mu.Unlock()
			a.tab = 0
			a.startPipeline()
		}
	case 21, 22:
		if !idle {
			return
		}
		a.toggleComponent(i-21, st)
	case 23:
		if !idle || st.lBusy {
			return
		}
		a.defenderFromButton()
	case 13, 14, 15, 16:
		setLang(langs[i-13].Code)
		saveSettings(a.exeDir, st.series, st.skipIntro, st.debug)
		a.relocalize()
	case 3:
		pShowWindow.Call(a.hwnd, swMinimize)
	case 4:
		pDestroyWindow.Call(a.hwnd)
	}
}

func lo(l uintptr) int32 { return int32(int16(l & 0xFFFF)) }
func hi(l uintptr) int32 { return int32(int16((l >> 16) & 0xFFFF)) }

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	if a == nil {
		r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
		return r
	}
	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		mem, _, _ := pCreateCompatibleDC.Call(hdc)
		bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(a.lay.W), uintptr(a.lay.H))
		old, _, _ := pSelectObject.Call(mem, bmp)
		a.paint(mem)
		pBitBlt.Call(hdc, 0, 0, uintptr(a.lay.W), uintptr(a.lay.H), mem, 0, 0, 0x00CC0020)
		pSelectObject.Call(mem, old)
		pDeleteObject.Call(bmp)
		pDeleteDC.Call(mem)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmNCHitTest:
		pt := point{lo(lp), hi(lp)}
		pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		if pt.y < a.sc(40) && a.hit(pt.x, pt.y) < 0 {
			return htCaption
		}
		return htClient
	case wmMouseMove:
		h := a.hit(lo(lp), hi(lp))
		if !a.tracking {
			tm := trackMouse{size: uint32(unsafe.Sizeof(trackMouse{})), flags: 2, hwnd: hwnd}
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tm)))
			a.tracking = true
		}
		if h != a.hover {
			a.hover = h
			a.refresh()
		}
		return 0
	case wmMouseLeave:
		a.tracking = false
		a.hover = -1
		a.refresh()
		return 0
	case wmSetCursor:
		if a.hover >= 0 && (lp&0xFFFF) == htClient {
			c, _, _ := pLoadCursor.Call(0, 32649) // IDC_HAND
			pSetCursor.Call(c)
			return 1
		}
	case wmLButtonDown:
		a.pressed = a.hit(lo(lp), hi(lp))
		if a.pressed >= 0 {
			pSetCapture.Call(hwnd)
		}
		a.refresh()
		return 0
	case wmLButtonUp:
		h := a.hit(lo(lp), hi(lp))
		p := a.pressed
		a.pressed = -1
		pReleaseCapture.Call()
		a.refresh()
		if h >= 0 && h == p {
			a.click(h)
		}
		return 0
	case wmTimer:
		if st := a.snapshot(); st.busy && st.progress < 0 {
			a.refresh()
		}
		return 0
	case wmAppRefresh:
		a.refresh()
		return 0
	case wmAppBrowse:
		p := browseFolder(hwnd, tr("st_select_folder"))
		select {
		case a.browseCh <- p:
		default:
		}
		return 0
	case wmAppAsk:
		a.mu.Lock()
		txt, defNo := a.askText, a.askDefNo
		a.mu.Unlock()
		flags := uintptr(0x4 | 0x20 | 0x10000) // YESNO | ICONQUESTION | SETFOREGROUND
		if defNo {
			flags |= 0x100 // DEFBUTTON2
		}
		r, _, _ := pMessageBox.Call(hwnd, uintptr(unsafe.Pointer(u16(txt))), uintptr(unsafe.Pointer(u16("LARP Launcher"))), flags)
		select {
		case a.askCh <- r == 6: // IDYES
		default:
		}
		return 0
	case wmDestroy:
		a.cancel()
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

func browseFolder(owner uintptr, title string) string {
	display := make([]uint16, 260)
	bi := browseInfo{owner: owner, displayName: &display[0], title: u16(title), flags: 0x1 | 0x40} // RETURNONLYFSDIRS | NEWDIALOGSTYLE
	pidl, _, _ := pSHBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(pidl)
	buf := make([]uint16, 520)
	if r, _, _ := pSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// askYesNo is called from the worker goroutine: the box runs on the UI thread.
func (a *app) askYesNo(text string) bool { return a.askYesNoDef(text, false) }

func (a *app) askYesNoDef(text string, defaultNo bool) bool {
	select {
	case <-a.askCh:
	default:
	}
	a.mu.Lock()
	a.askText, a.askDefNo = text, defaultNo
	a.mu.Unlock()
	pPostMessage.Call(a.hwnd, wmAppAsk, 0, 0)
	select {
	case v := <-a.askCh:
		return v
	case <-a.ctx.Done():
		return false
	}
}

// askFolder is called from the worker goroutine: the dialog runs on the UI thread.
func (a *app) askFolder() string {
	select {
	case <-a.browseCh:
	default:
	}
	pPostMessage.Call(a.hwnd, wmAppBrowse, 0, 0)
	select {
	case p := <-a.browseCh:
		return p
	case <-a.ctx.Done():
		return ""
	}
}

// ------------------------------------------------------------------ pipeline

func (a *app) refreshLocalInfo() {
	l := readLocal(a.larpDir)
	line := tr("not_installed")
	switch {
	case l.Info.Title != "":
		line = l.Info.Title
	case l.HasVer:
		line = "LARP " + l.Ver.String()
	}
	var cv [2]string
	for k, c := range componentList {
		dir := componentPath(a.larpDir, c)
		if componentFilesPresent(dir, c) {
			cv[k] = readComponentVersion(dir)
			if cv[k] == "" {
				cv[k] = "?"
			}
		}
	}
	a.update(func(s *state) { s.buildLine, s.shaderLine, s.compVer = line, l.Info.Shader, cv })
}

// detectGPU reads the display adapters from the registry (no external tools).
// Returns "nvidia", "amd" or "" when unknown.
func detectGPU() string {
	const classPath = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	var root syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, syscall.StringToUTF16Ptr(classPath), 0, syscall.KEY_READ, &root) != nil {
		return ""
	}
	defer syscall.RegCloseKey(root)
	regStr := func(k syscall.Handle, name string) string {
		var typ, n uint32
		p := syscall.StringToUTF16Ptr(name)
		if syscall.RegQueryValueEx(k, p, nil, &typ, nil, &n) != nil || n == 0 || typ != syscall.REG_SZ {
			return ""
		}
		buf := make([]uint16, n/2+1)
		n = uint32(len(buf) * 2)
		if syscall.RegQueryValueEx(k, p, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
			return ""
		}
		return syscall.UTF16ToString(buf)
	}
	var items []string
	for i := uint32(0); i < 64; i++ {
		var name [256]uint16
		n := uint32(len(name))
		if syscall.RegEnumKeyEx(root, i, &name[0], &n, nil, nil, nil, nil) != nil {
			break
		}
		sub := syscall.UTF16ToString(name[:n])
		if len(sub) != 4 {
			continue
		}
		var k syscall.Handle
		if syscall.RegOpenKeyEx(root, syscall.StringToUTF16Ptr(sub), 0, syscall.KEY_READ, &k) != nil {
			continue
		}
		items = append(items, regStr(k, "MatchingDeviceId"), regStr(k, "DriverDesc"))
		syscall.RegCloseKey(k)
	}
	return gpuFromAdapters(items)
}

// relocalize re-renders texts after a language change.
func (a *app) relocalize() {
	a.refreshLocalInfo()
	a.update(func(s *state) {
		s.lStatus = ""
		if !s.busy && !s.running && !s.isErr {
			s.title, s.sub = tr("st_ready"), ""
		}
	})
}

func (a *app) refreshGameDir() {
	g := readGameDir(a.larpDir)
	a.update(func(s *state) { s.game = g })
}

// findLaunchScript returns Larp\bin\launch.ps1 (what series-x.cmd / series-s.cmd run).
func (a *app) findLaunchScript() string {
	p := filepath.Join(a.larpDir, "bin", "launch.ps1")
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

// launcher-settings.txt: "series=X|S", "skipIntro=1|0", "debug=1|0", "lang=en|hu|de|pl", "gpu=auto|nvidia|amd" (legacy: a lone "X"/"S").
func loadSettings(exeDir string) (series string, skipIntro, debug bool, lang, gpu string) {
	series, lang, gpu = "X", "en", "auto"
	b, err := os.ReadFile(filepath.Join(exeDir, "launcher-settings.txt"))
	if err != nil {
		return
	}
	for _, ln := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		ln = strings.TrimSpace(ln)
		k, v, ok := strings.Cut(ln, "=")
		if !ok {
			if strings.EqualFold(ln, "S") {
				series = "S"
			}
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "series":
			if strings.EqualFold(v, "S") {
				series = "S"
			}
		case "skipintro":
			skipIntro = v == "1" || strings.EqualFold(v, "true")
		case "debug":
			debug = v == "1" || strings.EqualFold(v, "true")
		case "lang":
			lang = strings.ToLower(v)
		case "gpu":
			gpu = strings.ToLower(v)
		case "streamline":
			setCompWanted(0, v == "1" || strings.EqualFold(v, "true"))
		case "mfg":
			setCompWanted(1, v == "1" || strings.EqualFold(v, "true"))
		case "defender":
			if n, err := strconv.Atoi(v); err == nil {
				setDefenderState(n)
			}
		}
	}
	return
}

func saveSettings(exeDir, series string, skipIntro, debug bool) {
	b2s := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	_ = os.WriteFile(filepath.Join(exeDir, "launcher-settings.txt"),
		[]byte("series="+series+"\r\nskipIntro="+b2s(skipIntro)+"\r\ndebug="+b2s(debug)+"\r\nlang="+getLang()+"\r\ngpu="+getGPUPref()+"\r\nstreamline="+b2s(getCompWanted(0))+"\r\nmfg="+b2s(getCompWanted(1))+"\r\ndefender="+strconv.Itoa(getDefenderState())+"\r\n"), 0o644)
}

func (a *app) checkLauncher() {
	repo := a.cfg.LauncherRepo
	if repo == "" {
		a.update(func(s *state) { s.lStatus = tr("l_no_source") })
		return
	}
	a.update(func(s *state) { s.lBusy, s.lStatus = true, tr("l_checking") })
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		rels, err := fetchReleases(ctx, a.client, repo)
		if err != nil {
			a.update(func(s *state) { s.lBusy, s.lStatus = false, errText(err) })
			return
		}
		r, v, as := latestLauncher(rels)
		cur, _ := parseVersion(launcherVersion)
		switch {
		case r == nil:
			a.update(func(s *state) { s.lBusy, s.lStatus = false, tr("l_none") })
		case cur.Less(v):
			a.update(func(s *state) {
				a.lNew = &launcherUpdate{asset: as, ver: v}
				s.lBusy, s.lAvail, s.lStatus = false, v.String(), tr("l_avail", v.String())
			})
		default:
			a.update(func(s *state) { s.lBusy, s.lStatus = false, tr("l_uptodate") })
		}
	}()
}

func (a *app) applyLauncherUpdate() {
	a.mu.Lock()
	u := a.lNew
	a.mu.Unlock()
	if u == nil {
		return
	}
	a.update(func(s *state) { s.lBusy, s.lStatus = true, tr("l_downloading", u.ver.String()) })
	go func() {
		exe, err := os.Executable()
		if err == nil {
			var last time.Time
			err = installLauncherUpdate(a.ctx, a.client, exe, u.asset, func(d, t int64) {
				if time.Since(last) < 150*time.Millisecond && d != t {
					return
				}
				last = time.Now()
				msg := tr("l_dl_bytes", fmtBytes(d))
				if t > 0 {
					msg = tr("l_dl_pct", int(float64(d)/float64(t)*100))
				}
				a.update(func(s *state) { s.lStatus = msg })
			})
		}
		if err != nil {
			a.update(func(s *state) { s.lBusy, s.lStatus = false, tr("l_failed", errText(err)) })
			return
		}
		cmd := exec.Command(exe, "--restarted")
		cmd.Dir = a.exeDir
		if err := cmd.Start(); err != nil {
			a.update(func(s *state) { s.lBusy, s.lAvail, s.lStatus = false, "", tr("l_done") })
			return
		}
		pPostMessage.Call(a.hwnd, 0x0010, 0, 0) // WM_CLOSE
	}()
}

type runMode int

const (
	modeNormal     runMode = iota
	modeStartup            // first run after start: update the launcher itself first
	modeComponents         // only install / update the add-ons
)

func (a *app) startPipeline() { a.startPipelineMode(modeNormal) }

func (a *app) startPipelineMode(m runMode) {
	a.mu.Lock()
	if a.st.busy || a.st.running {
		a.mu.Unlock()
		return
	}
	a.st.busy, a.st.isErr, a.st.progress = true, false, -1
	a.mu.Unlock()
	go a.pipeline(m)
}

func (a *app) fail(err error) {
	a.update(func(s *state) {
		s.busy, s.isErr, s.progress = false, true, -1
		s.title, s.sub = tr("st_error"), errText(err)
	})
}

func (a *app) pipeline(mode runMode) {
	defer func() {
		if r := recover(); r != nil {
			a.fail(kerr("err_internal", fmt.Sprint(r)))
		}
	}()
	cleanupTemp(a.root)
	a.mu.Lock()
	manualGPU, prevGPU := a.gpuAsk, a.gpuPrev
	a.gpuAsk = false
	a.mu.Unlock()
	if mode == modeStartup {
		// The launcher updates itself first; on success it restarts and this run ends here.
		if a.autoUpdateLauncher() {
			return
		}
	}
	a.refreshLocalInfo()
	if mode == modeComponents && isDir(a.larpDir) {
		changed, fails := a.syncComponents()
		a.refreshLocalInfo()
		note := strings.Join(fails, " · ")
		if note == "" && len(changed) > 0 {
			note = tr("note_comp_done", strings.Join(changed, ", "))
		}
		a.update(func(s *state) {
			s.busy, s.isErr, s.progress = false, false, -1
			s.title, s.sub, s.compMsg = tr("st_ready"), note, note
		})
		return
	}
	local := readLocal(a.larpDir)

	a.setStatus(tr("st_checking"), tr("st_contacting"), -1)
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	rels, err := fetchReleasesFor(ctx, a.client, a.cfg)
	cancel()
	cfgV := a.cfg
	cfgV.Variant = effectiveVariant(a.detectedGPU)
	decision := "none"
	if err == nil && local.HasVer {
		decision = variantDecision(local.Variant, cfgV.Variant, getGPUPref())
	}
	if decision != "none" {
		if manualGPU {
			// The vendor was changed by hand: always confirm before the FULL package is installed.
			a.setStatus(tr("st_decision"), tr("st_variant_sub"), -1)
			inst, sel := strings.ToUpper(local.Variant), strings.ToUpper(cfgV.Variant)
			if a.askYesNoDef(tr("dlg_gpu_manual", sel, sel, inst), true) {
				local = Local{} // fresh FULL install of the selected variant
			} else {
				setGPUPref(prevGPU) // cancelled: put the previous setting back
				cfgV.Variant = local.Variant
				snap := a.snapshot()
				saveSettings(a.exeDir, snap.series, snap.skipIntro, snap.debug)
			}
		} else {
			// Start-up / update check: the detected (or chosen) GPU's package is installed without asking,
			// even when it is older than the installed build of the other vendor.
			local = Local{}
		}
	}
	var plans []Plan
	if err == nil {
		plans, err = makePlans(local, rels, cfgV)
	}
	canPlay := a.findLaunchScript() != ""
	note := ""
	if err == nil && len(plans) == 0 && !canPlay {
		// BUILD.txt says we're current, but the launch script is missing: reinstall FULL.
		plans, err = makePlans(Local{}, rels, cfgV)
	}
	if err != nil {
		if !canPlay {
			a.fail(err)
			return
		}
		note = tr("st_no_check", errText(err))
		plans = nil
	}

	defNote := ""
	if len(plans) > 0 && getDefenderState() == 0 {
		// Before anything is downloaded: Defender may delete the package while it is written.
		defNote = a.offerDefender()
	}

	title := tr("st_ready")
	if len(plans) > 0 {
		// Step by step: every version after the installed one, oldest first.
		done := 0
		var ierr error
		stopped := ""
		for i, p := range plans {
			if p.Kind == "update" && p.Fallback {
				size := ""
				if p.Asset != nil && p.Asset.Size > 0 {
					size = " (" + fmtBytes(p.Asset.Size) + ")"
				}
				a.setStatus(tr("st_decision"), tr("st_decision_sub", p.Version.String()), -1)
				if !a.askYesNo(tr("dlg_fallback", p.Version.String(), size)) {
					stopped = p.Version.String()
					break
				}
			}
			if ierr = a.install(p, i+1, len(plans)); ierr != nil {
				break
			}
			done++
			a.refreshLocalInfo()
		}
		last := plans[len(plans)-1]
		switch {
		case stopped != "":
			note = tr("st_stopped", stopped)
			title = tr("st_ready_partial")
		case ierr != nil && canPlay && plans[0].Kind == "update":
			note = tr("st_upd_failed", plans[done].Version.String(), errText(ierr))
			title = tr("st_ready_partial")
		case ierr != nil:
			a.fail(ierr)
			return
		case last.Kind == "full":
			title = tr("st_install_done")
		default:
			title = tr("st_update_done", last.Version.String())
		}
	} else if note == "" {
		note = tr("st_uptodate")
	}

	if defNote != "" {
		if note == "" {
			note = defNote
		} else {
			note += " · " + defNote
		}
	}
	if changed, fails := a.syncComponents(); len(changed)+len(fails) > 0 {
		extra := strings.Join(fails, " · ")
		if extra == "" {
			extra = tr("note_comp_done", strings.Join(changed, ", "))
		}
		if note == "" || note == tr("st_uptodate") {
			note = extra
		} else {
			note += " · " + extra
		}
	}

	_ = ensureGameDirFile(a.larpDir)
	dir := readGameDir(a.larpDir)
	if dir == "" || !isDir(dir) {
		a.setStatus(tr("st_select_folder"), tr("st_select_folder_sub"), -1)
		if p := a.askFolder(); p != "" {
			if err := writeGameDir(a.larpDir, p); err != nil {
				note = tr("note_folder_save_fail", errText(err))
			}
		} else {
			note = tr("st_folder_none")
		}
	}
	a.refreshGameDir()

	if a.findLaunchScript() == "" {
		a.fail(kerr("err_no_launch"))
		return
	}
	a.update(func(s *state) {
		s.busy, s.isErr, s.progress = false, false, -1
		s.title, s.sub = title, note
	})
}

// autoUpdateLauncher checks the launcher repo at start-up and, when a newer launcher exists,
// installs it and restarts. Returns true when the process is being replaced (the caller stops).
// Failures are silent: the game update simply goes on with the current launcher.
func (a *app) autoUpdateLauncher() bool {
	repo := a.cfg.LauncherRepo
	if repo == "" || a.restarted {
		return false
	}
	a.setStatus(tr("st_checking"), tr("st_launcher_check"), -1)
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	rels, err := fetchReleases(ctx, a.client, repo)
	cancel()
	if err != nil {
		return false
	}
	r, v, as := latestLauncher(rels)
	cur, ok := parseVersion(launcherVersion)
	if r == nil || as == nil || !ok || !cur.Less(v) {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	a.setStatus(tr("st_launcher_updating", v.String()), tr("inst_starting"), -1)
	var last time.Time
	err = installLauncherUpdate(a.ctx, a.client, exe, as, func(d, t int64) {
		if time.Since(last) < 100*time.Millisecond && d != t {
			return
		}
		last = time.Now()
		sub, frac := tr("dl_simple_nototal", fmtBytes(d)), -1.0
		if t > 0 {
			frac = float64(d) / float64(t)
			sub = tr("dl_simple", fmtBytes(d), fmtBytes(t), int(frac*100))
		}
		a.update(func(s *state) { s.sub, s.progress = sub, frac })
	})
	if err != nil {
		return false
	}
	a.setStatus(tr("st_launcher_restart"), "", -1)
	cmd := exec.Command(exe, "--restarted")
	cmd.Dir = a.exeDir
	if cmd.Start() != nil {
		return false // updated on disk; keep running this instance
	}
	pPostMessage.Call(a.hwnd, 0x0010, 0, 0) // WM_CLOSE
	return true
}

// syncComponents installs / updates every add-on the user turned on. It returns the names
// that changed and the (translated) failures; it never aborts the game update.
func (a *app) syncComponents() (changed, fails []string) {
	for k, c := range componentList {
		if !getCompWanted(k) {
			continue
		}
		fail := func(err error) { fails = append(fails, tr("note_comp_failed", c.Name, errText(err))) }
		dir := componentPath(a.larpDir, c)
		if k == 1 && !componentFilesPresent(componentPath(a.larpDir, componentList[0]), componentList[0]) {
			fail(kerr("err_comp_needs_sl")) // MFG Unlocker cannot work without Streamline
			continue
		}
		a.setStatus(tr("comp_checking", c.Name), tr("st_contacting"), -1)
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		rels, err := fetchReleases(ctx, a.client, c.Repo)
		cancel()
		if err != nil {
			fail(err)
			continue
		}
		rel, ver, as := latestComponent(rels, c)
		if rel == nil {
			fail(kerr("err_comp_no_release"))
			continue
		}
		if !componentNeedsUpdate(readComponentVersion(dir), ver) && componentFilesPresent(dir, c) {
			continue
		}
		a.setStatus(tr("comp_installing", c.Name, rel.Tag), tr("inst_starting"), -1)
		var last time.Time
		err = installComponent(a.ctx, a.client, a.root, a.larpDir, c, rel, as, func(d, t int64) {
			if time.Since(last) < 100*time.Millisecond && d != t {
				return
			}
			last = time.Now()
			sub, frac := tr("dl_simple_nototal", fmtBytes(d)), -1.0
			if t > 0 {
				frac = float64(d) / float64(t)
				sub = tr("dl_simple", fmtBytes(d), fmtBytes(t), int(frac*100))
			}
			if d == t && t > 0 {
				sub = tr("comp_extracting")
			}
			a.update(func(s *state) { s.sub, s.progress = sub, frac })
		})
		if err != nil {
			fail(err)
			continue
		}
		changed = append(changed, c.Name+" "+rel.Tag)
	}
	return
}

// toggleComponent flips an add-on checkbox (UI thread). Streamline is required by MFG Unlocker:
// turning MFG on turns Streamline on, turning Streamline off turns MFG off. Turning one off
// deletes its files; turning one on starts the install in the background.
func (a *app) toggleComponent(k int, st state) {
	before := [2]bool{getCompWanted(0), getCompWanted(1)}
	want := !before[k]
	setCompWanted(k, want)
	if k == 1 && want {
		setCompWanted(0, true)
	}
	if k == 0 && !want {
		setCompWanted(1, false)
	}
	saveSettings(a.exeDir, st.series, st.skipIntro, st.debug)
	msg := ""
	turnedOn := false
	for i, c := range componentList {
		now := getCompWanted(i)
		switch {
		case now && !before[i]:
			turnedOn = true
		case !now && before[i]:
			if err := removeComponent(a.larpDir, c); err != nil {
				msg = tr("note_comp_remove", c.Name, err.Error())
			}
		}
	}
	a.refreshLocalInfo()
	a.update(func(s *state) { s.compMsg = msg })
	if turnedOn {
		a.tab = 0
		a.startPipelineMode(modeComponents)
	} else {
		a.refresh()
	}
}

// runElevatedPowerShell runs a script in an elevated (UAC) PowerShell and returns its exit code.
func runElevatedPowerShell(owner uintptr, script string) (uint32, error) {
	u := utf16.Encode([]rune(script))
	buf := make([]byte, 0, len(u)*2)
	for _, c := range u {
		buf = append(buf, byte(c), byte(c>>8))
	}
	params := "-NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden -EncodedCommand " + base64.StdEncoding.EncodeToString(buf)
	type shellExecInfo struct {
		cbSize         uint32
		fMask          uint32
		hwnd           uintptr
		lpVerb         *uint16
		lpFile         *uint16
		lpParameters   *uint16
		lpDirectory    *uint16
		nShow          int32
		hInstApp       uintptr
		lpIDList       uintptr
		lpClass        *uint16
		hkeyClass      uintptr
		dwHotKey       uint32
		hIconOrMonitor uintptr
		hProcess       uintptr
	}
	sei := shellExecInfo{fMask: 0x40, hwnd: owner, lpVerb: u16("runas"), lpFile: u16("powershell.exe"), lpParameters: u16(params)} // SEE_MASK_NOCLOSEPROCESS, SW_HIDE
	sei.cbSize = uint32(unsafe.Sizeof(sei))
	r, _, e := pShellExecuteEx.Call(uintptr(unsafe.Pointer(&sei)))
	if r == 0 {
		if errno, ok := e.(syscall.Errno); ok && errno == 1223 { // ERROR_CANCELLED: UAC declined
			return 0, kerr("err_defender_cancel")
		}
		return 0, kerr("err_defender_start", e.Error())
	}
	defer syscall.CloseHandle(syscall.Handle(sei.hProcess))
	pWaitForSingleObject.Call(sei.hProcess, 120000)
	var code uint32
	pGetExitCodeProcess.Call(sei.hProcess, uintptr(unsafe.Pointer(&code)))
	return code, nil
}

// defenderFolders: the folder the launcher runs from (plus the root when the exe sits inside Larp).
func (a *app) defenderFolders() []string {
	dirs := []string{a.exeDir}
	if !strings.EqualFold(a.root, a.exeDir) {
		dirs = append(dirs, a.root)
	}
	return dirs
}

// addDefenderExclusion adds the launcher folder to the Windows Defender exclusions (asks UAC).
func (a *app) addDefenderExclusion() error {
	var q []string
	for _, d := range a.defenderFolders() {
		q = append(q, "'"+strings.ReplaceAll(d, "'", "''")+"'")
	}
	script := "$ErrorActionPreference='Stop'; try { Add-MpPreference -ExclusionPath @(" + strings.Join(q, ",") + ") } catch { exit 1 }; exit 0"
	code, err := runElevatedPowerShell(a.hwnd, script)
	if err != nil {
		return err
	}
	if code != 0 {
		return kerr("err_defender_exit", int(code))
	}
	return nil
}

func (a *app) saveCurrentSettings() {
	snap := a.snapshot()
	saveSettings(a.exeDir, snap.series, snap.skipIntro, snap.debug)
}

// offerDefender asks once (before the first download) whether to add the exclusion. Returns a note on failure.
func (a *app) offerDefender() string {
	a.setStatus(tr("st_defender_ask"), "", -1)
	if !a.askYesNoDef(tr("dlg_defender", strings.Join(a.defenderFolders(), "\n")), true) {
		setDefenderState(2)
		a.saveCurrentSettings()
		return ""
	}
	a.setStatus(tr("st_defender_ask"), tr("st_defender_wait"), -1)
	if err := a.addDefenderExclusion(); err != nil {
		setDefenderState(2)
		a.saveCurrentSettings()
		return tr("defender_failed", errText(err))
	}
	setDefenderState(1)
	a.saveCurrentSettings()
	return ""
}

// defenderFromButton is the manual variant on the Launcher tab (no question, the click is the consent).
func (a *app) defenderFromButton() {
	a.update(func(s *state) { s.lBusy, s.lStatus = true, tr("st_defender_wait") })
	go func() {
		err := a.addDefenderExclusion()
		if err == nil {
			setDefenderState(1)
			a.saveCurrentSettings()
		}
		msg := tr("defender_ok")
		if err != nil {
			msg = tr("defender_failed", errText(err))
		}
		a.update(func(s *state) { s.lBusy, s.lStatus = false, msg })
	}()
}

func (a *app) install(p Plan, idx, n int) error {
	verbKey := "inst_installing"
	if p.Kind == "update" {
		verbKey = "inst_updating"
	}
	step := ""
	if n > 1 {
		step = fmt.Sprintf(" (%d/%d)", idx, n)
	}
	a.setStatus(tr(verbKey, p.Version.String(), step), tr("inst_preparing"), -1)
	var last time.Time
	var lastBytes int64
	var speed float64
	phase := "download"
	return installPlan(a.ctx, a.client, a.root, p,
		func(ph string) {
			phase, last = ph, time.Time{}
			if ph == "extract" {
				a.setStatus(tr("inst_installing_files", p.Version.String(), step), tr("inst_extracting"), 0)
			} else {
				a.setStatus(tr("inst_downloading", p.Version.String(), step), tr("inst_starting"), -1)
			}
		},
		func(done, total int64) {
			now := time.Now()
			if !last.IsZero() && now.Sub(last) < 100*time.Millisecond && done != total {
				return
			}
			if !last.IsZero() {
				if dt := now.Sub(last).Seconds(); dt > 0 {
					inst := float64(done-lastBytes) / dt
					if speed == 0 {
						speed = inst
					} else {
						speed = 0.7*speed + 0.3*inst
					}
				}
			}
			last, lastBytes = now, done
			frac := -1.0
			if total > 0 {
				frac = float64(done) / float64(total)
			}
			var sub string
			switch {
			case phase == "extract":
				sub = tr("inst_extracting_pct", int(frac*100))
			case total > 0:
				sub = tr("dl_progress", fmtBytes(done), fmtBytes(total), fmtBytes(int64(speed)), int(frac*100))
			default:
				sub = tr("dl_progress_nototal", fmtBytes(done), fmtBytes(int64(speed)))
			}
			a.update(func(s *state) { s.sub, s.progress = sub, frac })
		})
}

func (a *app) play() {
	script := a.findLaunchScript()
	if script == "" {
		a.startPipeline()
		return
	}
	_ = ensureGameDirFile(a.larpDir)
	if g := readGameDir(a.larpDir); g == "" || !isDir(g) {
		p := browseFolder(a.hwnd, tr("st_select_folder"))
		if p == "" {
			a.setStatus(tr("st_select_folder"), tr("play_need_folder"), -1)
			return
		}
		if err := writeGameDir(a.larpDir, p); err != nil {
			a.setStatus(tr("st_folder_save_fail"), errText(err), -1)
			return
		}
		a.refreshGameDir()
	}
	// Same as series-x.cmd / series-s.cmd:
	//   powershell -NoProfile -ExecutionPolicy Bypass -File "bin\launch.ps1" [-SeriesS]  &  pause
	snap := a.snapshot()
	series, extra := "Series X", ""
	if snap.series == "S" {
		series, extra = "Series S", " -SeriesS"
	}
	if !snap.skipIntro {
		extra += " -Intro"
	}
	sub := ""
	attr := &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	if snap.debug {
		attr = &syscall.SysProcAttr{}
		sub = tr("play_running_sub")
	}
	var line, tmpCmd string
	if src := findSeriesCmd(a.larpDir, snap.series); src != "" {
		// Use the current series-x/s.cmd, adapted to the launcher options.
		raw, err := os.ReadFile(src)
		if err != nil {
			a.setStatus(tr("play_read_fail", filepath.Base(src)), errText(err), -1)
			return
		}
		tmpCmd = filepath.Join(a.larpDir, ".launcher-run.cmd")
		if err := os.WriteFile(tmpCmd, []byte(transformCmd(string(raw), snap.skipIntro, snap.debug)), 0o644); err != nil {
			a.setStatus(tr("play_prep_fail"), errText(err), -1)
			return
		}
		line = `"` + tmpCmd + `"`
	} else {
		// Fallback when the .cmd file is missing: the same command built in.
		line = `powershell -NoProfile -ExecutionPolicy Bypass -File "` + script + `"` + extra
		if snap.debug {
			line += " & pause"
		}
	}
	cmd := exec.Command("cmd.exe")
	cmd.Dir = a.larpDir
	attr.CmdLine = `cmd.exe /d /c "` + line + `"`
	cmd.SysProcAttr = attr
	if err := cmd.Start(); err != nil {
		a.setStatus(tr("play_start_fail"), errText(err), -1)
		return
	}
	a.update(func(s *state) { s.running, s.title, s.sub = true, tr("play_running", series), sub })
	go func() {
		_ = cmd.Wait()
		if tmpCmd != "" {
			os.Remove(tmpCmd)
		}
		a.update(func(s *state) { s.running, s.title, s.sub = false, tr("st_ready"), "" })
	}()
}

// ------------------------------------------------------------------ setup

func makeIcon(hinst uintptr) uintptr {
	const n = 32
	xor := make([]byte, n*n*4)
	and := make([]byte, n*n/8)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			d := math.Hypot(float64(x)-15.5, float64(y)-15.5)
			i := (y*n + x) * 4
			cut := y >= 19 && (y == 20 || y == 24 || y == 28)
			if d <= 15 && !cut {
				c := lerpC(rgb(255, 226, 102), rgb(255, 61, 129), float64(y)/n)
				xor[i], xor[i+1], xor[i+2], xor[i+3] = byte(c>>16), byte(c>>8), byte(c), 255
			} else {
				and[y*(n/8)+x/8] |= 0x80 >> uint(x%8)
			}
		}
	}
	h, _, _ := pCreateIcon.Call(hinst, n, n, 1, 32, uintptr(unsafe.Pointer(&and[0])), uintptr(unsafe.Pointer(&xor[0])))
	return h
}

func fatal(msg string) {
	pMessageBox.Call(0, uintptr(unsafe.Pointer(u16(msg))), uintptr(unsafe.Pointer(u16("LARP Launcher"))), 0x10)
	os.Exit(1)
}

func main() {
	restarted := len(os.Args) > 1 && os.Args[1] == "--restarted"
	for try := 0; ; try++ {
		h, _, e := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(u16(`Local\LarpLauncherSingleton`))))
		if e != syscall.Errno(183) {
			break // we own it now (kept open for the process lifetime)
		}
		syscall.CloseHandle(syscall.Handle(h))
		if !restarted || try >= 24 {
			return // already running
		}
		time.Sleep(250 * time.Millisecond) // self-update: wait for the old instance to exit
	}
	exe, err := os.Executable()
	if err != nil {
		fatal(tr("fatal_location", err.Error()))
	}
	if r, e := filepath.EvalSymlinks(exe); e == nil {
		exe = r
	}
	exeDir := filepath.Dir(exe)
	_ = os.Remove(exe + ".old") // leftover from a launcher self-update
	root := exeDir
	if strings.EqualFold(filepath.Base(exeDir), larpDirName) {
		root = filepath.Dir(exeDir) // exe was put inside the Larp folder: don't nest Larp/Larp
	}

	pSetProcessDPIAware.Call()
	pCoInitializeEx.Call(0, 2) // STA, needed by the folder dialog

	ctx, cancel := context.WithCancel(context.Background())
	a := &app{
		restarted: restarted, exeDir: exeDir, root: root, larpDir: filepath.Join(root, larpDirName), cfg: loadConfig(exeDir),
		ctx: ctx, cancel: cancel, hover: -1, pressed: -1, browseCh: make(chan string, 1), askCh: make(chan bool, 1),
		client: &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		}},
	}
	ser, skip, dbg, lng, gp := loadSettings(exeDir)
	setLang(lng)
	setGPUPref(gp)
	a.st = state{title: tr("st_starting"), progress: -1, series: ser, skipIntro: skip, debug: dbg}
	theApp = a
	a.detectedGPU = detectGPU()

	dc, _, _ := pGetDC.Call(0)
	dpi, _, _ := pGetDeviceCaps.Call(dc, 88) // LOGPIXELSX
	pReleaseDC.Call(0, dc)
	a.scale = float64(dpi) / 96
	if a.scale < 1 {
		a.scale = 1
	}

	a.f = fonts{
		title: a.mkFont(112, 900, "Segoe UI Black"),
		tag:   a.mkFont(17, 600, "Segoe UI Semibold"),
		h1:    a.mkFont(26, 600, "Segoe UI Semibold"),
		body:  a.mkFont(15, 400, "Segoe UI"),
		small: a.mkFont(13, 400, "Segoe UI"),
		btn:   a.mkFont(28, 900, "Segoe UI Black"),
		btnS:  a.mkFont(20, 900, "Segoe UI Black"),
		tbar:  a.mkFont(12, 400, "Segoe UI"),
		tbarB: a.mkFont(12, 700, "Segoe UI"),
	}
	a.stockBrush, _, _ = pGetStockObject.Call(18) // DC_BRUSH
	a.nullPen, _, _ = pGetStockObject.Call(8)     // NULL_PEN
	a.palmBrush, _, _ = pCreateSolidBrush.Call(uintptr(rgb(10, 4, 24)))
	a.whitePen, _, _ = pCreatePen.Call(0, uintptr(a.sc(1.5)), uintptr(rgb(255, 255, 255)))

	W, H, hero := a.sc(980), a.sc(600), a.sc(400)
	a.lay = layout{W: W, H: H, heroH: hero}
	pw := a.sc(310)
	px := W - a.sc(52) - pw
	a.lay.btn[0] = rc{px, hero + a.sc(34), px + pw, hero + a.sc(34) + a.sc(72)}
	ax, bx, cx := a.sc(52), a.sc(360), a.sc(668)
	row1 := hero + a.sc(50)
	half := a.sc(126)
	a.lay.btn[5] = rc{ax, row1, ax + half, row1 + a.sc(38)}
	a.lay.btn[6] = rc{ax + half + a.sc(8), row1, ax + 2*half + a.sc(8), row1 + a.sc(38)}
	a.lay.btn[9] = rc{bx, row1, bx + a.sc(260), row1 + a.sc(38)}
	a.lay.btn[10] = rc{bx, row1 + a.sc(46), bx + a.sc(260), row1 + a.sc(84)}
	a.lay.btn[1] = rc{cx, row1, cx + a.sc(260), row1 + a.sc(38)}
	a.lay.btn[2] = rc{cx, row1 + a.sc(46), cx + a.sc(260), row1 + a.sc(84)}
	a.lay.btn[11] = rc{a.sc(495), 0, a.sc(645), a.sc(36)}
	a.lay.btn[12] = rc{a.sc(52), hero + a.sc(142), a.sc(52) + a.sc(440), hero + a.sc(142) + a.sc(40)}
	gw := a.sc(82)
	gy := hero + a.sc(116)
	a.lay.btn[17] = rc{ax, gy, ax + gw, gy + a.sc(30)}
	a.lay.btn[18] = rc{ax + gw + a.sc(7), gy, ax + 2*gw + a.sc(7), gy + a.sc(30)}
	a.lay.btn[19] = rc{ax + 2*gw + a.sc(14), gy, ax + 3*gw + a.sc(14), gy + a.sc(30)}
	lx1, lx2, lw2 := a.sc(560), a.sc(748), a.sc(180)
	a.lay.btn[23] = rc{lx1, hero + a.sc(142), lx2 + lw2, hero + a.sc(142) + a.sc(40)}
	a.lay.btn[13] = rc{lx1, row1, lx1 + lw2, row1 + a.sc(38)}
	a.lay.btn[14] = rc{lx2, row1, lx2 + lw2, row1 + a.sc(38)}
	a.lay.btn[15] = rc{lx1, row1 + a.sc(46), lx1 + lw2, row1 + a.sc(84)}
	a.lay.btn[16] = rc{lx2, row1 + a.sc(46), lx2 + lw2, row1 + a.sc(84)}
	a.lay.btn[20] = rc{a.sc(645), 0, a.sc(785), a.sc(36)}
	a.lay.btn[21] = rc{ax, hero + a.sc(46), ax + a.sc(280), hero + a.sc(46) + a.sc(38)}
	a.lay.btn[22] = rc{ax, hero + a.sc(46) + a.sc(54), ax + a.sc(280), hero + a.sc(46) + a.sc(54) + a.sc(38)}
	a.lay.btn[7] = rc{a.sc(215), 0, a.sc(325), a.sc(36)}
	a.lay.btn[8] = rc{a.sc(325), 0, a.sc(495), a.sc(36)}
	cw, ch := a.sc(46), a.sc(36)
	a.lay.btn[4] = rc{W - cw, 0, W, ch}
	a.lay.btn[3] = rc{W - 2*cw, 0, W - cw, ch}

	hinst, _, _ := pGetModuleHandle.Call(0)
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	icon := makeIcon(hinst)
	cls := u16("LarpLauncherWnd")
	wc := wndClassEx{
		size: uint32(unsafe.Sizeof(wndClassEx{})), wndProc: syscall.NewCallback(wndProc), instance: hinst,
		icon: icon, iconSm: icon, cursor: cursor, className: cls,
	}
	if r, _, e := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		fatal(tr("fatal_class", e.Error()))
	}
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	x, y := (int32(sw)-W)/2, (int32(sh)-H)/2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	hwnd, _, e := pCreateWindowEx.Call(wsExAppWindow, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("LARP Launcher"))),
		wsPopup|wsSysMenu|wsMinimizeBox, uintptr(x), uintptr(y), uintptr(W), uintptr(H), 0, 0, hinst, 0)
	if hwnd == 0 {
		fatal(tr("fatal_window", e.Error()))
	}
	a.hwnd = hwnd
	pSendMessage.Call(hwnd, 0x0080, 1, icon) // WM_SETICON big
	pSendMessage.Call(hwnd, 0x0080, 0, icon) // small
	pSetTimer.Call(hwnd, 1, 40, 0)
	pShowWindow.Call(hwnd, swShow)
	pUpdateWindow.Call(hwnd)

	a.startPipelineMode(modeStartup)

	var m msgT
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
