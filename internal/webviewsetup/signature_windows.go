package webviewsetup

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wintrust     = windows.NewLazySystemDLL("wintrust.dll")
	provDataOf   = wintrust.NewProc("WTHelperProvDataFromStateData")
	provSignerOf = wintrust.NewProc("WTHelperGetProvSignerFromChain")
)

// microsoft is the name in Microsoft's own certificates.
const microsoft = "Microsoft Corporation"

// provSigner and provCert are the beginnings of Windows' CRYPT_PROVIDER_SGNR
// and CRYPT_PROVIDER_CERT.
type provSigner struct {
	size   uint32
	asOf   windows.Filetime
	certs  uint32
	signer *provCert // the first of the chain: who signed the file
}

type provCert struct {
	size uint32
	cert *windows.CertContext
}

// signedByMicrosoft fails unless the file carries a signature Windows trusts,
// made by Microsoft, over exactly these bytes.
func signedByMicrosoft(path string) error {
	name, err := signer(path)
	if err != nil {
		return err
	}
	if name != microsoft {
		return fmt.Errorf("the installer is signed by %q, not by Microsoft", name)
	}
	return nil
}

// signer checks the file's signature and returns the name it was made with.
func signer(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	data := &windows.WinTrustData{
		Size:             uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:         windows.WTD_UI_NONE,
		RevocationChecks: windows.WTD_REVOKE_NONE,
		UnionChoice:      windows.WTD_CHOICE_FILE,
		StateAction:      windows.WTD_STATEACTION_VERIFY,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&windows.WinTrustFileInfo{
			Size:     uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})),
			FilePath: p,
		}),
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	defer func() {
		data.StateAction = windows.WTD_STATEACTION_CLOSE
		_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	}()
	if err != nil {
		return "", fmt.Errorf("signature: %w", err)
	}
	prov, _, _ := provDataOf.Call(uintptr(data.StateData))
	if prov == 0 {
		return "", fmt.Errorf("signature: no signer")
	}
	r, _, _ := provSignerOf.Call(prov, 0, 0, 0)
	s := *(**provSigner)(unsafe.Pointer(&r)) // the memory is Windows' own
	if s == nil || s.certs == 0 || s.signer == nil || s.signer.cert == nil {
		return "", fmt.Errorf("signature: no signer")
	}
	name := make([]uint16, 256)
	const simpleName = 4 // CERT_NAME_SIMPLE_DISPLAY_TYPE
	windows.CertGetNameString(s.signer.cert, simpleName, 0, nil, &name[0], uint32(len(name)))
	return windows.UTF16ToString(name), nil
}
