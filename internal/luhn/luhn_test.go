package luhn

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValid(t *testing.T) {
	tests := []struct {
		name   string
		number string
		want   bool
	}{
		{name: "classic valid number", number: "79927398713", want: true},
		{name: "practicum example", number: "12345678903", want: true},
		{name: "valid card number", number: "4561261212345467", want: true},
		{name: "single zero", number: "0", want: true},
		{name: "double zero", number: "00", want: true},
		{name: "empty string", number: "", want: false},
		{name: "wrong check digit", number: "79927398710", want: false},
		{name: "wrong check digit short", number: "12345678901", want: false},
		{name: "letter inside", number: "123a456", want: false},
		{name: "space inside", number: "123 456", want: false},
		{name: "leading space", number: " 12345678903", want: false},
		{name: "trailing newline", number: "12345678903\n", want: false},
		{name: "negative sign", number: "-12345678903", want: false},
		{name: "arabic-indic digits", number: "١٢٣", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Valid(tt.number))
		})
	}
}
