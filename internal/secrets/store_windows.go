//go:build windows

package secrets

import (
	"errors"
	"syscall"
	"unsafe"
)

// credentialManager is the Credential Manager of Windows.
type credentialManager struct{}

// System returns the key store of the system.
func System() Store { return credentialManager{} }

var (
	advapi        = syscall.NewLazyDLL("advapi32.dll")
	procCredWrite = advapi.NewProc("CredWriteW")
	procCredRead  = advapi.NewProc("CredReadW")
	procCredDel   = advapi.NewProc("CredDeleteW")
	procCredFree  = advapi.NewProc("CredFree")
)

const (
	credTypeGeneric       = 1
	credPersistLocalMachn = 2
	errorNotFound         = syscall.Errno(1168)
)

// credential is the structure CREDENTIALW.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func target(account string) (*uint16, error) {
	return syscall.UTF16PtrFromString(service + "/" + account)
}

func (credentialManager) Available() bool {
	return advapi.Load() == nil && procCredRead.Find() == nil
}

func (credentialManager) Get(account string) (string, error) {
	name, err := target(account)
	if err != nil {
		return "", err
	}
	var cred *credential
	r, _, callErr := procCredRead.Call(uintptr(unsafe.Pointer(name)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&cred)))
	if r == 0 {
		if errors.Is(callErr, errorNotFound) {
			return "", ErrNotFound
		}
		return "", callErr
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	blob := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	return string(blob), nil
}

func (credentialManager) Set(account, value string) error {
	name, err := target(account)
	if err != nil {
		return err
	}
	blob := []byte(value)
	user, _ := syscall.UTF16PtrFromString("apcode")
	cred := credential{
		Type: credTypeGeneric, TargetName: name, UserName: user, Persist: credPersistLocalMachn,
		CredentialBlobSize: uint32(len(blob)),
	}
	if len(blob) > 0 {
		cred.CredentialBlob = &blob[0]
	}
	r, _, callErr := procCredWrite.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r == 0 {
		return callErr
	}
	return nil
}

func (credentialManager) Delete(account string) error {
	name, err := target(account)
	if err != nil {
		return err
	}
	r, _, callErr := procCredDel.Call(uintptr(unsafe.Pointer(name)), credTypeGeneric, 0)
	if r == 0 && !errors.Is(callErr, errorNotFound) {
		return callErr
	}
	return nil
}
