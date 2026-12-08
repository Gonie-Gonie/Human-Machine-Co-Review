//go:build !windows

package settings

import "errors"

var errUnsupported = errors.New("암호화 설정 저장소에는 Windows가 필요합니다.")

func Load() (Data, error)            { return Data{}, errUnsupported }
func Update(func(*Data) error) error { return errUnsupported }
