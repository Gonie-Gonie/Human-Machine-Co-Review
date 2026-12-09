package usage

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	dataFile  = "usage-v1.dpapi"
	lockFile  = "usage.lock"
	sizeLimit = 16 << 20
)

func currentStore() (store, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", errRead
	}
	return store(filepath.Join(dir, "human-machine-co-review")), nil
}

// This follows the settings store's protected directory / stable lock pattern,
// but keeps usage in a separate file so a logging failure cannot damage keys.
func (s store) access(change func(*[]Session) error) ([]Session, error) {
	dir := string(s)
	failure := errRead
	if change != nil {
		failure = errWrite
	}
	if err := ensurePrivateDir(dir); err != nil {
		return nil, failure
	}
	lock, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, failure
	}
	defer lock.Close()
	handle := windows.Handle(lock.Fd())
	var offset windows.Overlapped
	if err := windows.LockFileEx(handle, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &offset); err != nil {
		return nil, failure
	}
	defer windows.UnlockFileEx(handle, 0, 1, 0, &offset)

	path := filepath.Join(dir, dataFile)
	sessions, err := readData(path)
	if err != nil || change == nil {
		return sessions, err
	}
	if err := change(&sessions); err != nil {
		return nil, err
	}
	return nil, writeData(path, sessions)
}

// Files created in this directory inherit access only for the current Windows
// user and LocalSystem; a reparse point is not accepted as a storage directory.
func ensurePrivateDir(dir string) error {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	attrs := windows.SecurityAttributes{SecurityDescriptor: sd}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	if err = windows.CreateDirectory(path, &attrs); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	flags, err := windows.GetFileAttributes(path)
	if err != nil {
		return err
	}
	if flags&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || flags&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return errWrite
	}
	existing, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	if existing.String() == sd.String() {
		return nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func readData(path string) ([]Session, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return []Session{}, nil
	}
	if err != nil {
		return nil, errRead
	}
	defer file.Close()
	encrypted, err := io.ReadAll(io.LimitReader(file, sizeLimit+1))
	if err != nil || len(encrypted) == 0 || len(encrypted) > sizeLimit {
		return nil, errRead
	}
	in := windows.DataBlob{Size: uint32(len(encrypted)), Data: &encrypted[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, errRead
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	plain := unsafe.Slice(out.Data, out.Size)
	defer clear(plain)
	if len(plain) > sizeLimit {
		return nil, errRead
	}
	var sessions []Session
	if err := json.Unmarshal(plain, &sessions); err != nil || validate(sessions) != nil {
		return nil, errRead
	}
	if sessions == nil {
		sessions = []Session{}
	}
	return sessions, nil
}

func writeData(path string, sessions []Session) error {
	if err := validate(sessions); err != nil {
		return errWrite
	}
	plain, err := json.Marshal(sessions)
	if err != nil {
		return errWrite
	}
	defer clear(plain)
	if len(plain) > sizeLimit {
		return errTooLarge
	}
	in := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	var out windows.DataBlob
	// No MACHINE flag: only this current Windows user's DPAPI can decrypt.
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return errWrite
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	if out.Size > sizeLimit {
		return errTooLarge
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".usage-*.tmp")
	if err != nil {
		return errWrite
	}
	defer os.Remove(file.Name())
	ciphertext := unsafe.Slice(out.Data, out.Size)
	if n, writeErr := file.Write(ciphertext); writeErr == nil && n == len(ciphertext) {
		err = file.Sync()
	} else {
		err = errWrite
	}
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return errWrite
	}
	from, err := windows.UTF16PtrFromString(file.Name())
	if err != nil {
		return errWrite
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return errWrite
	}
	if err := windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return errWrite
	}
	return nil
}
