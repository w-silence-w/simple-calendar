//go:build windows

package win32

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	trayUID = 1

	menuIDToggle   = 1001
	menuIDTakeover = 1002
	menuIDSync     = 1003
	menuIDAuto     = 1004
	menuIDQuit     = 1005
)

type Tray struct {
	hwnd             uintptr
	icon             uintptr
	added            bool
	taskbarCreatedWM uint32
}

func NewTray(hwnd uintptr, day int) *Tray {
	wm, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16Ptr("TaskbarCreated"))))
	t := &Tray{
		hwnd:             hwnd,
		taskbarCreatedWM: uint32(wm),
	}
	t.Add(day)
	return t
}

func (t *Tray) TaskbarCreatedWM() uint32 {
	return t.taskbarCreatedWM
}

func (t *Tray) buildNID(icon uintptr) NOTIFYICONDATAW {
	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = t.hwnd
	nid.UID = trayUID
	nid.UFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP
	nid.UCallbackMessage = WM_APP_TRAY
	nid.HIcon = icon
	tip, _ := windows.UTF16FromString("简单日历")
	copy(nid.SzTip[:], tip)
	return nid
}

func (t *Tray) Add(day int) {
	newIcon := CreateDayIcon(day)
	nid := t.buildNID(newIcon)
	if ok, _, _ := procShell_NotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid))); ok != 0 {
		if t.icon != 0 && t.icon != newIcon {
			_, _, _ = procDestroyIcon.Call(t.icon)
		}
		t.icon = newIcon
		t.added = true
	} else {
		_, _, _ = procDestroyIcon.Call(newIcon)
	}
}

func (t *Tray) UpdateDay(day int) {
	if !t.added {
		t.Add(day)
		return
	}
	newIcon := CreateDayIcon(day)
	nid := t.buildNID(newIcon)
	if ok, _, _ := procShell_NotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid))); ok != 0 {
		if t.icon != 0 && t.icon != newIcon {
			_, _, _ = procDestroyIcon.Call(t.icon)
		}
		t.icon = newIcon
	} else {
		_, _, _ = procDestroyIcon.Call(newIcon)
	}
}

func (t *Tray) Remove() {
	if t.added {
		var nid NOTIFYICONDATAW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = t.hwnd
		nid.UID = trayUID
		_, _, _ = procShell_NotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
		t.added = false
	}
	if t.icon != 0 {
		_, _, _ = procDestroyIcon.Call(t.icon)
		t.icon = 0
	}
}

func (t *Tray) ShowContextMenu(takeover, autostart bool) uint32 {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return 0
	}
	defer procDestroyMenu.Call(menu)

	appendItem := func(flags uintptr, id uintptr, text string) {
		var p uintptr
		if text != "" {
			p = uintptr(unsafe.Pointer(utf16Ptr(text)))
		}
		_, _, _ = procAppendMenuW.Call(menu, flags, id, p)
	}

	appendItem(MF_STRING, menuIDToggle, "打开 / 隐藏日历")

	takeFlag := uintptr(MF_STRING | MF_UNCHECKED)
	if takeover {
		takeFlag = MF_STRING | MF_CHECKED
	}
	appendItem(takeFlag, menuIDTakeover, "接管任务栏时钟")

	appendItem(MF_STRING, menuIDSync, "同步节假日与订阅")

	autoFlag := uintptr(MF_STRING | MF_UNCHECKED)
	if autostart {
		autoFlag = MF_STRING | MF_CHECKED
	}
	appendItem(autoFlag, menuIDAuto, "开机自动启动")

	appendItem(MF_SEPARATOR, 0, "")
	appendItem(MF_STRING, menuIDQuit, "退出 简单日历")

	var pt POINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(t.hwnd)

	const tpmReturnCmd = 0x0100
	cmd, _, _ := procTrackPopupMenuEx.Call(
		menu,
		TPM_RIGHTBUTTON|TPM_BOTTOMALIGN|TPM_RIGHTALIGN|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		t.hwnd,
		0,
	)
	_, _, _ = procPostMessageW.Call(t.hwnd, WM_NULL, 0, 0)
	return uint32(cmd)
}
