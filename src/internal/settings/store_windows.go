package settings

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const dataFile = "settings-v1.dpapi"
const sizeLimit = 1 << 20

type store string

func currentStore() (store, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", err
	}
	return store(filepath.Join(dir, "human-machine-co-review")), nil
}

func Load() (Data, error) {
	s, err := currentStore()
	if err != nil {
		return Data{}, err
	}
	return s.access(nil)
}

// Update holds the interprocess lock from read through replacement. An error from
// change leaves the existing record intact.
func Update(change func(*Data) error) error {
	s, err := currentStore()
	if err != nil {
		return err
	}
	_, err = s.access(change)
	return err
}

func (s store) access(change func(*Data) error) (Data, error) {
	dir := string(s)
	if err := ensurePrivateDir(dir); err != nil {
		return Data{}, err
	}
	// Lock a stable sibling, since replacing the data file changes its identity.
	lock, err := os.OpenFile(filepath.Join(dir, "settings.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return Data{}, err
	}
	defer lock.Close()
	handle := windows.Handle(lock.Fd())
	var offset windows.Overlapped
	if err := windows.LockFileEx(handle, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &offset); err != nil {
		return Data{}, err
	}
	defer windows.UnlockFileEx(handle, 0, 1, 0, &offset)

	path := filepath.Join(dir, dataFile)
	data, err := readData(path)
	if err != nil || change == nil {
		return data, err
	}
	if err := change(&data); err != nil {
		return Data{}, err
	}
	return Data{}, writeData(path, data)
}

// New files inherit access for the current user and LocalSystem.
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
	if err = windows.CreateDirectory(path, &attrs); !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	flags, err := windows.GetFileAttributes(path)
	if err != nil {
		return err
	}
	if flags&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || flags&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return errors.New("설정 저장 위치에 일반 디렉터리가 필요합니다.")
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

func readData(path string) (Data, error) {
	data := Data{Keys: make(map[string]string)}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return data, nil
	}
	if err != nil {
		return Data{}, err
	}
	defer file.Close()
	encrypted, err := io.ReadAll(io.LimitReader(file, sizeLimit+1))
	if err != nil {
		return Data{}, err
	}
	if len(encrypted) == 0 || len(encrypted) > sizeLimit {
		return Data{}, errors.New("암호화된 설정 파일 크기가 올바르지 않습니다.")
	}
	in := windows.DataBlob{Size: uint32(len(encrypted)), Data: &encrypted[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return Data{}, errors.New("현재 Windows 계정으로 저장된 설정을 복호화할 수 없습니다.")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	plain := unsafe.Slice(out.Data, out.Size)
	defer clear(plain)
	if err := json.Unmarshal(plain, &data); err != nil || data.Keys == nil {
		return Data{}, errors.New("저장된 설정을 읽을 수 없습니다.")
	}
	return data, nil
}

func writeData(path string, data Data) error {
	plain, err := json.Marshal(data)
	if err != nil {
		return err
	}
	defer clear(plain)
	if len(plain) > sizeLimit {
		return errors.New("설정이 저장 가능한 크기를 초과했습니다.")
	}
	in := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	var out windows.DataBlob
	// Without CRYPTPROTECT_LOCAL_MACHINE, DPAPI uses the current user's credentials.
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return errors.New("Windows에서 설정을 암호화할 수 없습니다.")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	if out.Size > sizeLimit {
		return errors.New("암호화된 설정이 저장 가능한 크기를 초과했습니다.")
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(unsafe.Slice(out.Data, out.Size)); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	from, err := windows.UTF16PtrFromString(file.Name())
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
