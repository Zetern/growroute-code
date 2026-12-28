//go:build windows
// +build windows

package edge

// GrowRoute patch: NavigationStarting and NewWindowRequested events, plus Close.

import (
	"unsafe"

	"github.com/jchv/go-webview2/internal/w32"
	"golang.org/x/sys/windows"
)

type navigationStartingEventArgs struct {
	vtbl *struct {
		_IUnknownVtbl
		GetURI             ComProc
		GetIsUserInitiated ComProc
		GetIsRedirected    ComProc
		GetRequestHeaders  ComProc
		GetCancel          ComProc
		PutCancel          ComProc
		GetNavigationID    ComProc
	}
}

type newWindowRequestedEventArgs struct {
	vtbl *struct {
		_IUnknownVtbl
		GetURI             ComProc
		PutNewWindow       ComProc
		GetNewWindow       ComProc
		PutHandled         ComProc
		GetHandled         ComProc
		GetIsUserInitiated ComProc
		GetDeferral        ComProc
		GetWindowFeatures  ComProc
	}
}

type navigationVtbl struct {
	_IUnknownVtbl
	Invoke ComProc
}

type navigationStartingEventHandler struct {
	vtbl *navigationVtbl
	impl *Chromium
}

type newWindowRequestedEventHandler struct {
	vtbl *navigationVtbl
	impl *Chromium
}

var navigationStartingFn = navigationVtbl{
	_IUnknownVtbl{
		NewComProc(func(this *navigationStartingEventHandler, refiid, object uintptr) uintptr {
			return this.impl.QueryInterface(refiid, object)
		}),
		NewComProc(func(this *navigationStartingEventHandler) uintptr { return this.impl.AddRef() }),
		NewComProc(func(this *navigationStartingEventHandler) uintptr { return this.impl.Release() }),
	},
	NewComProc(func(this *navigationStartingEventHandler, sender *ICoreWebView2, args *navigationStartingEventArgs) uintptr {
		cb := this.impl.NavigationStartingCallback
		if cb == nil {
			return 0
		}
		if !cb(readURI(args.vtbl.GetURI, unsafe.Pointer(args))) {
			_, _, _ = args.vtbl.PutCancel.Call(uintptr(unsafe.Pointer(args)), 1)
		}
		return 0
	}),
}

var newWindowRequestedFn = navigationVtbl{
	_IUnknownVtbl{
		NewComProc(func(this *newWindowRequestedEventHandler, refiid, object uintptr) uintptr {
			return this.impl.QueryInterface(refiid, object)
		}),
		NewComProc(func(this *newWindowRequestedEventHandler) uintptr { return this.impl.AddRef() }),
		NewComProc(func(this *newWindowRequestedEventHandler) uintptr { return this.impl.Release() }),
	},
	NewComProc(func(this *newWindowRequestedEventHandler, sender *ICoreWebView2, args *newWindowRequestedEventArgs) uintptr {
		cb := this.impl.NewWindowCallback
		if cb == nil {
			return 0
		}
		_, _, _ = args.vtbl.PutHandled.Call(uintptr(unsafe.Pointer(args)), 1)
		cb(readURI(args.vtbl.GetURI, unsafe.Pointer(args)))
		return 0
	}),
}

func readURI(get ComProc, args unsafe.Pointer) string {
	var uri *uint16
	_, _, _ = get.Call(uintptr(args), uintptr(unsafe.Pointer(&uri)))
	if uri == nil {
		return ""
	}
	s := w32.Utf16PtrToString(uri)
	windows.CoTaskMemFree(unsafe.Pointer(uri))
	return s
}

func newNavigationStartingEventHandler(e *Chromium) *navigationStartingEventHandler {
	return &navigationStartingEventHandler{vtbl: &navigationStartingFn, impl: e}
}

func newNewWindowRequestedEventHandler(e *Chromium) *newWindowRequestedEventHandler {
	return &newWindowRequestedEventHandler{vtbl: &newWindowRequestedFn, impl: e}
}

func (e *Chromium) addNavigationHandlers() {
	var token _EventRegistrationToken
	_, _, _ = e.webview.vtbl.AddNavigationStarting.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(e.navigationStarting)),
		uintptr(unsafe.Pointer(&token)),
	)
	_, _, _ = e.webview.vtbl.AddNewWindowRequested.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(e.newWindowRequested)),
		uintptr(unsafe.Pointer(&token)),
	)
}

// Close shuts the browser down. Call it before the parent window is destroyed.
func (e *Chromium) Close() {
	c := e.controller
	if c == nil {
		return
	}
	e.controller = nil
	_, _, _ = c.vtbl.Close.Call(uintptr(unsafe.Pointer(c)))
}
