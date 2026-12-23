package money

// / TODO: need to write an ADR about [3]byte vs string
// type codeType [3]byte
type codeType string

var supportedCurrency map[codeType]uint8 = map[codeType]uint8{
	"USD": 2,
	"IDR": 0,
	"JPY": 0,
	"SGD": 2,
	"AUD": 2,
	"EUR": 2,
}

type Currency struct {
	code  codeType
	scale uint8
}

func NewCurrency(code string) (Currency, error) {
	if err := validateCurrency(code); err != nil {
		return Currency{}, err
	}

	scale, _ := supportedCurrency[codeType(code)]
	return Currency{
		code:  codeType(code),
		scale: scale,
	}, nil
}

func validateCurrency(input string) error {
	if !isASCIIUpperLetter(input) {
		return ErrInvalidASCIICurrency
	}

	if len(input) != 3 {
		return ErrInvalidLenCurrency
	}

	if _, ok := supportedCurrency[codeType(input)]; !ok {
		return ErrUnsupportedCurrency
	}

	return nil
}

func (c Currency) Code() string {
	return string(c.code)
}

func (c Currency) Scale() uint8 {
	return c.scale
}

func (c Currency) IsZero() bool {
	return c == (Currency{})
}

func isASCIIUpperLetter(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}

	return true
}
