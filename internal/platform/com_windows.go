package platform

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32                       = windows.NewLazySystemDLL("ole32.dll")
	shell32                     = windows.NewLazySystemDLL("shell32.dll")
	procCoCreateInstance        = ole32.NewProc("CoCreateInstance")
	procWindowStore             = shell32.NewProc("SHGetPropertyStoreForWindow")
	procSHChangeNotify          = shell32.NewProc("SHChangeNotify")
	clsidShellLink              = guid("{00021401-0000-0000-C000-000000000046}")
	iidShellLink                = guid("{000214F9-0000-0000-C000-000000000046}")
	iidPersistFile              = guid("{0000010B-0000-0000-C000-000000000046}")
	iidPropertyStore            = guid("{886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99}")
	appUserModel                = guid("{9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3}")
	keyRelaunchCommand          = propertyKey{appUserModel, 2}
	keyRelaunchIcon             = propertyKey{appUserModel, 3}
	keyRelaunchName             = propertyKey{appUserModel, 4}
	keyAppID                    = propertyKey{appUserModel, 5}
	vtString             uint16 = 31
)

type propertyKey struct {
	set windows.GUID
	id  uint32
}

type propVariant struct {
	kind uint16
	_    [3]uint16
	text *uint16
	_    uintptr
}

func guid(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

// object is a COM object: a pointer to its table of methods.
type object struct{ methods *[32]uintptr }

func (o *object) call(method int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return hresult(r)
}

func hresult(r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("windows error 0x%08X", uint32(r))
	}
	return nil
}

func (o *object) release() { _ = o.call(2) }

func (o *object) query(iid *windows.GUID) (*object, error) {
	var out *object
	err := o.call(0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, err
}

func (o *object) setText(method int, text string) error {
	p, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	err = o.call(method, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	return err
}

func (o *object) setProperty(key propertyKey, text string) error {
	p, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	v := propVariant{kind: vtString, text: p}
	err = o.call(6, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&v)))
	runtime.KeepAlive(p)
	return err
}

// withCOM runs f on a thread where COM is ready.
func withCOM(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil || err == syscall.Errno(1) {
		defer windows.CoUninitialize()
	}
	return f()
}

// CreateShortcut writes a .lnk file.
func CreateShortcut(s Shortcut) error {
	return withCOM(func() error {
		var link *object
		r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(&link)))
		if err := hresult(r); err != nil {
			return err
		}
		defer link.release()
		for method, text := range map[int]string{20: s.Target, 11: s.Args, 7: s.Description} {
			if err := link.setText(method, text); err != nil {
				return err
			}
		}
		icon, err := windows.UTF16PtrFromString(s.Icon)
		if err != nil {
			return err
		}
		if err := link.call(17, uintptr(unsafe.Pointer(icon)), 0); err != nil {
			return err
		}
		store, err := link.query(&iidPropertyStore)
		if err != nil {
			return err
		}
		defer store.release()
		if err := store.setProperty(keyAppID, s.AppID); err != nil {
			return err
		}
		if err := store.call(7); err != nil {
			return err
		}
		file, err := link.query(&iidPersistFile)
		if err != nil {
			return err
		}
		defer file.release()
		path, err := windows.UTF16PtrFromString(s.Path)
		if err != nil {
			return err
		}
		return file.call(6, uintptr(unsafe.Pointer(path)), 1)
	})
}

// ShortcutArgs reads back the arguments of a shortcut.
func ShortcutArgs(path string) (string, error) {
	args := ""
	err := withCOM(func() error {
		var link *object
		r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(&link)))
		if err := hresult(r); err != nil {
			return err
		}
		defer link.release()
		file, err := link.query(&iidPersistFile)
		if err != nil {
			return err
		}
		defer file.release()
		p, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		if err := file.call(5, uintptr(unsafe.Pointer(p)), 0); err != nil {
			return err
		}
		buffer := make([]uint16, 1024)
		err = link.call(10, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
		args = windows.UTF16ToString(buffer)
		return err
	})
	return args, err
}

// RefreshIcons asks the desktop to read the icons again.
func RefreshIcons() { _, _, _ = procSHChangeNotify.Call(0x08000000, 0, 0, 0) }

func windowsOf(pids []int) []windows.HWND {
	wanted := map[uint32]bool{}
	for _, p := range pids {
		wanted[uint32(p)] = true
	}
	var found []windows.HWND
	_ = windows.EnumWindows(syscall.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(h, &pid)
		if wanted[pid] && windows.IsWindowVisible(h) {
			found = append(found, h)
		}
		return 1
	}), nil)
	return found
}

// TagWindows gives the windows of these processes the identity of a profile.
func TagWindows(pids []int, id Identity) (int, error) {
	n := 0
	err := withCOM(func() error {
		for _, h := range windowsOf(pids) {
			var store *object
			r, _, _ := procWindowStore.Call(uintptr(h), uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(&store)))
			if err := hresult(r); err != nil {
				return err
			}
			for _, p := range []struct {
				key  propertyKey
				text string
			}{{keyRelaunchCommand, id.Command}, {keyRelaunchName, id.Name}, {keyRelaunchIcon, id.Icon + ",0"}, {keyAppID, id.AppID}} {
				if err := store.setProperty(p.key, p.text); err != nil {
					store.release()
					return err
				}
			}
			err := store.call(7)
			store.release()
			if err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}
