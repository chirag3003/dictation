//go:build windows

package keystore

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric        = 1
	credPersistLocalMachine = 2
	credTargetPrefix       = "dictation/provider/"
)

// winCredential mirrors Win32 CREDENTIALW.
type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// credBackend is the thin Win32 Credential Manager syscall seam.
type credBackend interface {
	write(target, secret string) error
	read(target string) (string, error)
	del(target string) error
}

// CredentialManager stores Provider API keys in Windows Credential Manager
// (Generic Credentials, per-user persistence).
type CredentialManager struct {
	backend credBackend
}

// NewCredentialManager returns a Store backed by Windows Credential Manager.
func NewCredentialManager() *CredentialManager {
	return &CredentialManager{backend: win32CredBackend{}}
}

func (c *CredentialManager) api() credBackend {
	if c.backend != nil {
		return c.backend
	}
	return win32CredBackend{}
}

func (c *CredentialManager) Save(providerID, key string) error {
	if providerID == "" {
		return errors.New("keystore: empty provider ID")
	}
	return c.api().write(credTargetPrefix+providerID, key)
}

func (c *CredentialManager) Read(providerID string) (string, error) {
	if providerID == "" {
		return "", ErrNotFound
	}
	return c.api().read(credTargetPrefix + providerID)
}

func (c *CredentialManager) Delete(providerID string) error {
	if providerID == "" {
		return nil
	}
	return c.api().del(credTargetPrefix + providerID)
}

var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW = advapi32.NewProc("CredWriteW")
	procCredReadW  = advapi32.NewProc("CredReadW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

type win32CredBackend struct{}

func (win32CredBackend) write(target, secret string) error {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	userPtr, _ := windows.UTF16PtrFromString("dictation")
	blob := []byte(secret)
	var blobPtr *byte
	if len(blob) > 0 {
		blobPtr = &blob[0]
	}
	cred := winCredential{
		Type:               credTypeGeneric,
		TargetName:         targetPtr,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     blobPtr,
		Persist:            credPersistLocalMachine,
		UserName:           userPtr,
	}
	r1, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r1 == 0 {
		if callErr == windows.ERROR_NO_SUCH_LOGON_SESSION {
			return fmt.Errorf("saving the key: %w", ErrUnavailable)
		}
		return fmt.Errorf("keystore: CredWriteW: %w", callErr)
	}
	return nil
}

func (win32CredBackend) read(target string) (string, error) {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return "", err
	}
	var cred *winCredential
	r1, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		credTypeGeneric,
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	if r1 == 0 {
		if errors.Is(callErr, syscall.Errno(windows.ERROR_NOT_FOUND)) {
			return "", ErrNotFound
		}
		if callErr == windows.ERROR_NO_SUCH_LOGON_SESSION {
			return "", fmt.Errorf("reading the key: %w", ErrUnavailable)
		}
		return "", fmt.Errorf("keystore: CredReadW: %w", callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	if cred.CredentialBlobSize == 0 || cred.CredentialBlob == nil {
		return "", nil
	}
	data := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	return string(data), nil
}

func (win32CredBackend) del(target string) error {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	r1, _, callErr := procCredDelete.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		credTypeGeneric,
		0,
	)
	if r1 == 0 {
		if errors.Is(callErr, syscall.Errno(windows.ERROR_NOT_FOUND)) {
			return nil
		}
		if callErr == windows.ERROR_NO_SUCH_LOGON_SESSION {
			return fmt.Errorf("deleting the key: %w", ErrUnavailable)
		}
		return fmt.Errorf("keystore: CredDeleteW: %w", callErr)
	}
	return nil
}

