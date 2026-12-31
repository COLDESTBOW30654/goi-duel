//go:build !windows

package main

import "errors"

func (s *Store) ApplyStagedUpdateAndRestart(_ string, _ int) error {
	return errors.New("自动替换仅支持 Windows，请从发布页手动下载替换")
}
