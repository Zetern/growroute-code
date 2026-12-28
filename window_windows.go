package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	windowClass = "GrowRouteWindow"
	mutexName   = `Local\GrowRoute.SingleInstance`
	iconID      = 1

	windowW, windowH = 980, 700 // in 96-dpi units, like the minimum size
	minW, minH       = 720, 520
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	dwmapi  = windows.NewLazySystemDLL("dwmapi.dll")
	kernel  = windows.NewLazySystemDLL("kernel32.dll")
	findWnd = user32.NewProc("FindWindowW")
	showWnd = user32.NewProc("ShowWindow")
	isIcon  = user32.NewProc("IsIconic")
	setFore = user32.NewProc("SetForegroundWindow")
	setPos  = user32.NewProc("SetWindowPos")
	sendMsg = user32.NewProc("SendMessageW")
	loadImg = user32.NewProc("LoadImageW")
	metrics = user32.NewProc("GetSystemMetrics")
	sysInfo = user32.NewProc("SystemParametersInfoW")
	sysDPI  = user32.NewProc("GetDpiForSystem") // Windows 10 1607+
	setAttr = dwmapi.NewProc("DwmSetWindowAttribute")
	modHdl  = kernel.NewProc("GetModuleHandleW")
)

func init() {
	// Win32 windows and WebView2 belong to the thread that made them. An init function runs on the
	// main goroutine, so this pins main() to the main thread for good.
	runtime.LockOSThread()
}

// claimSingleInstance returns false if GrowRoute already runs, after bringing it to the front.
func claimSingleInstance() bool {
	name, _ := windows.UTF16PtrFromString(mutexName)
	// The handle is kept open on purpose: Windows frees the mutex when the process ends.
	_, err := windows.CreateMutex(nil, false, name)
	if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return true
	}
	class, _ := windows.UTF16PtrFromString(windowClass)
	dialog, _ := windows.UTF16PtrFromString("#32770")
	title, _ := windows.UTF16PtrFromString(appName)
	for range 30 { // the first copy may still be starting
		hwnd, _, _ := findWnd.Call(uintptr(unsafe.Pointer(class)), 0)
		if hwnd == 0 { // running in the browser: show its message box, which has the address
			hwnd, _, _ = findWnd.Call(uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(title)))
		}
		if hwnd != 0 {
			if iconic, _, _ := isIcon.Call(hwnd); iconic != 0 {
				showWnd.Call(hwnd, windows.SW_RESTORE)
			}
			setFore.Call(hwnd)
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// openWindow shows base in the app window and returns when it is closed.
func openWindow(base, dataDir string) error {
	err := runWebView(base, dataDir)
	if err == nil || errors.Is(err, webview2.ErrClosed) {
		return nil
	}
	log.Printf("no app window: %v", err)
	if err := openInEdge(base); err != nil {
		log.Printf("no Edge window: %v", err)
		if err := openBrowser(base); err != nil {
			log.Printf("no browser: %v", err)
		}
	}
	messageBox("GrowRoute is running in your browser. Press OK to quit.\n\nAddress: "+base,
		windows.MB_OK|windows.MB_ICONINFORMATION)
	return nil
}

func runWebView(base, dataDir string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("window failed: %v", r)
		}
	}()
	v, err := webviewloader.GetInstalledVersion()
	if err != nil {
		return err
	}
	if v == "" {
		return errors.New("the WebView2 runtime is not installed")
	}
	log.Printf("WebView2 runtime %s", v)

	// Shown by WebView2 until the page has drawn, so there is no white flash.
	os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", fmt.Sprintf("0xFF%06X", background))
	leave := func(uri string) {
		go func() {
			if err := openExternal(uri); err != nil {
				log.Printf("blocked link %q: %v", uri, err)
			}
		}()
	}
	w, err := webview2.Open(webview2.WebViewOptions{
		DataPath:  dataDir,
		AutoFocus: true,
		OnNavigate: func(uri string) bool {
			if isAppURL(base, uri) {
				return true
			}
			leave(uri)
			return false
		},
		OnNewWindow: leave,
		WindowOptions: webview2.WindowOptions{
			Title:      appName,
			ClassName:  windowClass,
			IconId:     iconID,
			Width:      windowW,
			Height:     windowH,
			MinWidth:   minW,
			MinHeight:  minH,
			Background: background&0xFF<<16 | background&0xFF00 | background>>16&0xFF, // BGR
			BeforeShow: styleWindow,
		},
	})
	if err != nil {
		return err
	}
	w.Navigate(base + "/")
	w.Run()
	return nil
}

// background is --bg in ui/style.css as 0xRRGGBB.
const background = 0x1B2333

// styleWindow gives the new window its size, dark title bar and small icon before it is visible.
func styleWindow(hwnd uintptr) {
	dpi := uintptr(96)
	if sysDPI.Find() == nil {
		if d, _, _ := sysDPI.Call(); d != 0 {
			dpi = d
		}
	}
	var area windows.Rect
	const spiGetWorkArea = 0x30
	sysInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&area)), 0)
	aw, ah := int(area.Right-area.Left), int(area.Bottom-area.Top)
	if aw > 0 && ah > 0 {
		w, h := min(windowW*int(dpi)/96, aw), min(windowH*int(dpi)/96, ah)
		x, y := int(area.Left)+(aw-w)/2, int(area.Top)+(ah-h)/2
		const noZOrder, noActivate = 0x4, 0x10
		setPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), noZOrder|noActivate)
	}

	dark := int32(1)
	const useDarkMode, useDarkModeOld = 20, 19 // 19 before Windows 10 2004
	if setAttr.Find() == nil {
		if hr, _, _ := setAttr.Call(hwnd, useDarkMode, uintptr(unsafe.Pointer(&dark)), 4); int32(hr) < 0 {
			setAttr.Call(hwnd, useDarkModeOld, uintptr(unsafe.Pointer(&dark)), 4)
		}
	}

	// The class icon is the large one; ask for the size the title bar really uses.
	const cxSmIcon, cySmIcon, imageIcon, wmSetIcon, iconSmall = 49, 50, 1, 0x80, 0
	cx, _, _ := metrics.Call(cxSmIcon)
	cy, _, _ := metrics.Call(cySmIcon)
	module, _, _ := modHdl.Call(0)
	if icon, _, _ := loadImg.Call(module, iconID, imageIcon, cx, cy, 0); icon != 0 {
		sendMsg.Call(hwnd, wmSetIcon, iconSmall, icon)
	}
}

func openInEdge(url string) error {
	var candidates []string
	const appPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if k, err := registry.OpenKey(root, appPath, registry.QUERY_VALUE); err == nil {
			if p, _, err := k.GetStringValue(""); err == nil {
				candidates = append(candidates, p)
			}
			k.Close()
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if dir := os.Getenv(env); dir != "" {
			candidates = append(candidates, filepath.Join(dir, `Microsoft\Edge\Application\msedge.exe`))
		}
	}
	for _, p := range candidates {
		if !filepath.IsAbs(p) {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return exec.Command(p, "--app="+url).Start()
		}
	}
	return errors.New("Edge was not found")
}

// openBrowser opens an http(s) address in the default browser. Callers check the address.
func openBrowser(url string) error {
	result := make(chan error, 1)
	go func() {
		// Some shell handlers need COM, so use a thread of our own; it ends with the goroutine.
		runtime.LockOSThread()
		_ = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
		verb, _ := windows.UTF16PtrFromString("open")
		target, err := windows.UTF16PtrFromString(url)
		if err == nil {
			err = windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
		}
		result <- err
	}()
	return <-result
}

func showError(text string) { messageBox(text, windows.MB_OK|windows.MB_ICONERROR) }

func messageBox(text string, flags uint32) {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString(appName)
	_, _ = windows.MessageBox(0, t, title, flags|windows.MB_SETFOREGROUND)
}
