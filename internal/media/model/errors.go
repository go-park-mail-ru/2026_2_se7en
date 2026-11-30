package models

import "errors"

var (
	ErrInvalidFile   = errors.New("invalid file")
	ErrInvalidAvatar = errors.New("invalid avatar")
	ErrFileTooLarge  = errors.New("file too large")
)
