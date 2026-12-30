// Added for MuseFlow: choosing the output device, which oto leaves to Windows'
// default. Not part of the upstream project.

package oto

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Device is a place sound can be sent to.
type Device struct {
	ID, Name string
	// Default is the one Windows uses.
	Default bool
}

var choice struct {
	sync.Mutex
	// wanted is the chosen device's ID, "" for Windows' default; refused is
	// one that would not open; current is the one being played to.
	wanted, refused, current string
}

// SetDevice sends the sound to the device with this ID from now on, or to
// Windows' default when it is empty, missing or will not open. Playing moves
// over within half a second.
func SetDevice(id string) {
	choice.Lock()
	defer choice.Unlock()
	choice.wanted, choice.refused = id, ""
}

// CurrentDevice is the ID being played to, or "" before anything has played.
func CurrentDevice() string {
	choice.Lock()
	defer choice.Unlock()
	return choice.current
}

func wantedDevice() string {
	choice.Lock()
	defer choice.Unlock()
	if choice.wanted == choice.refused {
		return ""
	}
	return choice.wanted
}

func refuseDevice(id string) {
	choice.Lock()
	defer choice.Unlock()
	choice.refused = id
}

func nowPlayingTo(id string) {
	choice.Lock()
	defer choice.Unlock()
	choice.current = id
}

const (
	_DEVICE_STATE_ACTIVE = 1
	_STGM_READ           = 0
	_VT_LPWSTR           = 31
)

type _PROPERTYKEY struct {
	fmtid windows.GUID
	pid   uint32
}

var keyFriendlyName = _PROPERTYKEY{windows.GUID{Data1: 0xa45c254e, Data2: 0xdf1c, Data3: 0x4efd, Data4: [8]byte{0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0}}, 14}

// propText is a PROPVARIANT holding a string.
type propText struct {
	vt      uint16
	_, _, _ uint16
	value   *uint16
	_       uintptr
}

var procPropVariantClear = windows.NewLazySystemDLL("ole32").NewProc("PropVariantClear")

type comObject struct{ vtbl *[16]uintptr }

func (o *comObject) call(method int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.vtbl[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return fmt.Errorf("oto: HRESULT(%#x)", uint32(r))
	}
	return nil
}

func (o *comObject) release() { syscall.SyscallN(o.vtbl[2], uintptr(unsafe.Pointer(o))) }

func (i *_IMMDeviceEnumerator) device(id string) (*_IMMDevice, error) {
	name, err := windows.UTF16PtrFromString(id)
	if err != nil {
		return nil, err
	}
	var device *_IMMDevice
	r, _, _ := syscall.SyscallN(i.vtbl.GetDevice, uintptr(unsafe.Pointer(i)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&device)))
	runtime.KeepAlive(name)
	if int32(r) < 0 || device == nil {
		return nil, errDeviceNotFound
	}
	var state uint32
	o := (*comObject)(unsafe.Pointer(device))
	// IMMDevice::GetState
	if err := o.call(6, uintptr(unsafe.Pointer(&state))); err != nil || state != _DEVICE_STATE_ACTIVE {
		device.Release()
		return nil, errDeviceNotFound
	}
	return device, nil
}

// target is the device that should be playing: the chosen one while it is
// there, and Windows' default otherwise.
func (c *wasapiContext) target() (*_IMMDevice, error) {
	if id := wantedDevice(); id != "" {
		if device, err := c.enumerator.device(id); err == nil {
			return device, nil
		}
	}
	return c.enumerator.GetDefaultAudioEndPoint(eRender, eConsole)
}

// Devices lists the outputs that are there now.
func Devices() ([]Device, error) {
	type answer struct {
		devices []Device
		err     error
	}
	done := make(chan answer, 1)
	// On a thread of its own, so that the caller's COM apartment is not touched.
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && !errors.Is(err, syscall.Errno(windows.S_FALSE)) {
			done <- answer{err: err}
			return
		}
		defer windows.CoUninitialize()
		devices, err := listDevices()
		done <- answer{devices, err}
	}()
	out := <-done
	return out.devices, out.err
}

func listDevices() ([]Device, error) {
	e, err := _CoCreateInstance(&uuidMMDeviceEnumerator, nil, uint32(_CLSCTX_ALL), &uuidIMMDeviceEnumerator)
	if err != nil {
		return nil, err
	}
	enumerator := (*_IMMDeviceEnumerator)(e)
	defer enumerator.Release()
	standard := ""
	if device, err := enumerator.GetDefaultAudioEndPoint(eRender, eConsole); err == nil {
		standard, _ = device.GetId()
		device.Release()
	}
	var list *comObject
	// IMMDeviceEnumerator::EnumAudioEndpoints
	r, _, _ := syscall.SyscallN(enumerator.vtbl.EnumAudioEndpoints, uintptr(unsafe.Pointer(enumerator)),
		uintptr(eRender), _DEVICE_STATE_ACTIVE, uintptr(unsafe.Pointer(&list)))
	if int32(r) < 0 || list == nil {
		return nil, fmt.Errorf("oto: listing devices: HRESULT(%#x)", uint32(r))
	}
	defer list.release()
	var count uint32
	// IMMDeviceCollection::GetCount
	if err := list.call(3, uintptr(unsafe.Pointer(&count))); err != nil {
		return nil, err
	}
	var out []Device
	for i := range count {
		var device *_IMMDevice
		// IMMDeviceCollection::Item
		if err := list.call(4, uintptr(i), uintptr(unsafe.Pointer(&device))); err != nil {
			continue
		}
		if id, err := device.GetId(); err == nil {
			out = append(out, Device{ID: id, Name: friendlyName(device), Default: id == standard})
		}
		device.Release()
	}
	return out, nil
}

func friendlyName(device *_IMMDevice) string {
	var store *comObject
	// IMMDevice::OpenPropertyStore
	o := (*comObject)(unsafe.Pointer(device))
	if err := o.call(4, _STGM_READ, uintptr(unsafe.Pointer(&store))); err != nil {
		return "Unnamed device"
	}
	defer store.release()
	var value propText
	// IPropertyStore::GetValue
	if err := store.call(5, uintptr(unsafe.Pointer(&keyFriendlyName)), uintptr(unsafe.Pointer(&value))); err != nil {
		return "Unnamed device"
	}
	defer procPropVariantClear.Call(uintptr(unsafe.Pointer(&value)))
	if value.vt != _VT_LPWSTR || value.value == nil {
		return "Unnamed device"
	}
	return windows.UTF16PtrToString(value.value)
}
