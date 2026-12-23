package money

import (
	"errors"
	"testing"
)

func TestCurrency(t *testing.T) {
	t.Run("valid currency code USD", validInputCurrency)
	t.Run("non-ASCII input code", nonASCIICode)
	t.Run("non-supported input code", nonSupportedCode)
	t.Run("non-standard code length", nonStandardCodeLength)
}

func validInputCurrency(t *testing.T) {
	curr, err := NewCurrency("USD")

	if err != nil {
		t.Errorf("[error] NewCurrency() Expected = %v, got %v", nil, err)
	}

	if curr.IsZero() {
		t.Errorf("Currency Expected should be valid, but got zero value object")
	}

	if curr.Code() != "USD" {
		t.Errorf("[code] Expected = %v, got %v", "USD", curr.Code())
	}
}

func nonASCIICode(t *testing.T) {
	curr, err := NewCurrency("中文文")

	if err == nil {
		t.Errorf("[error] Expected error = %v, got nil", err)
	}

	if !curr.IsZero() {
		t.Errorf("[Currency] Expected not to be created")
	}

	if !errors.Is(err, ErrInvalidASCIICurrency) {
		t.Errorf("[error] Expected error = %v, got %v", ErrInvalidASCIICurrency, err)
	}
}

func nonSupportedCode(t *testing.T) {
	curr, err := NewCurrency("XXX")

	if err == nil {
		t.Errorf("[error] Expected error = %v, got nil", err)
	}

	if !curr.IsZero() {
		t.Errorf("[Currency] Expected not to be created")
	}

	if !errors.Is(err, ErrUnsupportedCurrency) {
		t.Errorf("[error] Expected error = %v, got %v", ErrUnsupportedCurrency, err)
	}
}

func nonStandardCodeLength(t *testing.T) {
	curr, err := NewCurrency("UX")

	if err == nil {
		t.Errorf("[error] Expected error = %v, got nil", err)
	}

	if !curr.IsZero() {
		t.Errorf("[Currency] Expected not to be created")
	}

	if !errors.Is(err, ErrInvalidLenCurrency) {
		t.Errorf("[error] Expected error = %v, got %v", ErrInvalidLenCurrency, err)
	}
}
