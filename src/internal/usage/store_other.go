//go:build !windows

package usage

import "errors"

var errUnsupported = errors.New("암호화된 사용량 기록을 사용하려면 Windows가 필요합니다.")

func currentStore() (store, error) { return "", errUnsupported }

func (s store) access(func(*[]Session) error) ([]Session, error) { return nil, errUnsupported }
