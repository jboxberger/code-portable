//go:build windows

package main

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// Authenticode signatures, read with what Windows has for it (wintrust.dll,
// crypt32.dll). The launcher uses this for one thing: before it replaces
// itself with a download, the new file has to be signed by the same
// publisher as the file that is running.

var (
	wintrustDLL = syscall.NewLazyDLL("wintrust.dll")
	crypt32DLL  = syscall.NewLazyDLL("crypt32.dll")

	procWinVerifyTrust            = wintrustDLL.NewProc("WinVerifyTrust")
	procWTHelperProvDataFromState = wintrustDLL.NewProc("WTHelperProvDataFromStateData")
	procWTHelperGetProvSigner     = wintrustDLL.NewProc("WTHelperGetProvSignerFromChain")
	procWTHelperGetProvCert       = wintrustDLL.NewProc("WTHelperGetProvCertFromChain")
	procCertGetNameString         = crypt32DLL.NewProc("CertGetNameStringW")

	// WINTRUST_ACTION_GENERIC_VERIFY_V2: the check Explorer makes for
	// "Digital Signatures".
	actionGenericVerifyV2 = syscall.GUID{Data1: 0x00AAC56B, Data2: 0xCD44, Data3: 0x11D0,
		Data4: [8]byte{0x8C, 0xC2, 0x00, 0xC0, 0x4F, 0xC2, 0x95, 0xEE}}
)

const (
	wtdUINone                 = 2
	wtdRevokeNone             = 0
	wtdChoiceFile             = 1
	wtdStateActionVerify      = 1
	wtdStateActionClose       = 2
	wtdCacheOnlyURLRetrieval  = 0x1000 // no network access for the check
	certNameSimpleDisplayType = 4
)

// WINTRUST_FILE_INFO
type winTrustFileInfo struct {
	cbStruct       uint32
	pcwszFilePath  *uint16
	hFile          uintptr
	pgKnownSubject uintptr
}

// WINTRUST_DATA
type winTrustData struct {
	cbStruct            uint32
	pPolicyCallbackData uintptr
	pSIPClientData      uintptr
	dwUIChoice          uint32
	fdwRevocationChecks uint32
	dwUnionChoice       uint32
	pFile               *winTrustFileInfo
	dwStateAction       uint32
	hWVTStateData       uintptr
	pwszURLReference    uintptr
	dwProvFlags         uint32
	dwUIContext         uint32
	pSignatureSettings  uintptr
}

// The first two fields of CRYPT_PROVIDER_CERT.
type cryptProviderCert struct {
	cbStruct uint32
	pCert    uintptr // PCCERT_CONTEXT
}

// fromAPI turns an address returned by a Windows function into a pointer.
// (Converting the uintptr directly is what "go vet" warns about; the address
// is not Go memory, so nothing moves it.)
func fromAPI(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// fileSigner checks the Authenticode signature of a file and returns the
// name of its signer (the subject of the signing certificate, as Explorer
// shows it). It is an error if the file has no signature, if the signature
// does not match the file, or if Windows does not trust the certificate.
func fileSigner(path string) (string, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	file := winTrustFileInfo{pcwszFilePath: p}
	file.cbStruct = uint32(unsafe.Sizeof(file))
	data := winTrustData{
		dwUIChoice:          wtdUINone,
		fdwRevocationChecks: wtdRevokeNone,
		dwUnionChoice:       wtdChoiceFile,
		pFile:               &file,
		dwStateAction:       wtdStateActionVerify,
		dwProvFlags:         wtdCacheOnlyURLRetrieval,
	}
	data.cbStruct = uint32(unsafe.Sizeof(data))

	const noWindow = ^uintptr(0) // INVALID_HANDLE_VALUE: no user interface
	status, _, _ := procWinVerifyTrust.Call(noWindow,
		uintptr(unsafe.Pointer(&actionGenericVerifyV2)), uintptr(unsafe.Pointer(&data)))
	// the state of the check holds the certificate; it is released at the end
	defer func() {
		data.dwStateAction = wtdStateActionClose
		procWinVerifyTrust.Call(noWindow,
			uintptr(unsafe.Pointer(&actionGenericVerifyV2)), uintptr(unsafe.Pointer(&data)))
	}()
	if int32(status) != 0 {
		return "", fmt.Errorf("no valid signature (WinVerifyTrust 0x%08X)", uint32(status))
	}

	prov, _, _ := procWTHelperProvDataFromState.Call(data.hWVTStateData)
	if prov == 0 {
		return "", errors.New("the signature could not be read")
	}
	signer, _, _ := procWTHelperGetProvSigner.Call(prov, 0, 0, 0)
	if signer == 0 {
		return "", errors.New("the signature names no signer")
	}
	provCert, _, _ := procWTHelperGetProvCert.Call(signer, 0)
	if provCert == 0 {
		return "", errors.New("the signature has no certificate")
	}
	cert := (*cryptProviderCert)(fromAPI(provCert)).pCert
	if cert == 0 {
		return "", errors.New("the signature has no certificate")
	}
	var name [512]uint16
	n, _, _ := procCertGetNameString.Call(cert, certNameSimpleDisplayType, 0, 0,
		uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	if n <= 1 {
		return "", errors.New("the certificate of the signature has no name")
	}
	return syscall.UTF16ToString(name[:n]), nil
}
