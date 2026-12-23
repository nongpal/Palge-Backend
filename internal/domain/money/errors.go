package money

import "errors"

var (
	ErrInvalidLenCurrency   error = errors.New("len currency code is invalid")
	ErrInvalidASCIICurrency error = errors.New("ascii currency code is invalid")
	ErrUnsupportedCurrency  error = errors.New("currency code does not supported")
)
