package points

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPointsString(t *testing.T) {
	tests := []struct {
		name string
		p    Points
		want string
	}{
		{name: "zero", p: 0, want: "0"},
		{name: "one hundredth", p: 1, want: "0.01"},
		{name: "one tenth", p: 10, want: "0.1"},
		{name: "whole points", p: 4200, want: "42"},
		{name: "one decimal", p: 50050, want: "500.5"},
		{name: "two decimals", p: 72998, want: "729.98"},
		{name: "negative hundredth", p: -1, want: "-0.01"},
		{name: "negative whole", p: -4200, want: "-42"},
		{name: "negative two decimals", p: -72998, want: "-729.98"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.p.String())

			encoded, err := json.Marshal(tt.p)
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(encoded))
		})
	}
}

func TestPointsRoundTrip(t *testing.T) {
	values := []Points{0, 1, 10, 99, 100, 4200, 50050, 72998, -1, -72998, math.MaxInt64, math.MinInt64 + 1}

	for _, want := range values {
		t.Run(want.String(), func(t *testing.T) {
			encoded, err := json.Marshal(want)
			require.NoError(t, err)

			var got Points
			require.NoError(t, json.Unmarshal(encoded, &got))

			assert.Equal(t, want, got)
		})
	}
}

func TestPointsUnmarshalAcceptedForms(t *testing.T) {
	tests := []struct {
		raw  string
		want Points
	}{
		{raw: "0", want: 0},
		{raw: "500", want: 50000},
		{raw: "500.5", want: 50050},
		{raw: "500.50", want: 50050},
		{raw: "729.98", want: 72998},
		{raw: "0.01", want: 1},
		{raw: "0.1", want: 10},
		{raw: "42", want: 4200},
		{raw: "-729.98", want: -72998},
		{raw: "5e2", want: 50000},
		{raw: "5.005e2", want: 50050},
		{raw: "0.0", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			var got Points
			require.NoError(t, json.Unmarshal([]byte(tt.raw), &got))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPointsUnmarshalRejectsTooMuchPrecision(t *testing.T) {
	for _, raw := range []string{"10.005", "0.001", "729.9801", "1e-3"} {
		t.Run(raw, func(t *testing.T) {
			var got Points
			err := json.Unmarshal([]byte(raw), &got)

			require.ErrorContains(t, err, "more than two decimal places")
			assert.Zero(t, got)
		})
	}
}

func TestPointsUnmarshalRejectsNonNumbers(t *testing.T) {
	for _, raw := range []string{`"500"`, `"500.5"`, "true", "[]", "{}", `""`} {
		t.Run(raw, func(t *testing.T) {
			var got Points
			require.Error(t, json.Unmarshal([]byte(raw), &got))
			assert.Zero(t, got)
		})
	}
}

func TestPointsUnmarshalRejectsOutOfRange(t *testing.T) {
	for _, raw := range []string{"99999999999999999999", "1e30", "-1e30"} {
		t.Run(raw, func(t *testing.T) {
			var got Points
			require.ErrorContains(t, json.Unmarshal([]byte(raw), &got), "out of range")
			assert.Zero(t, got)
		})
	}
}

func TestPointsUnmarshalHugeExponentDoesNotHang(t *testing.T) {
	var got Points
	require.Error(t, json.Unmarshal([]byte("1e1000000000"), &got))
	assert.Zero(t, got)
}

func TestPointsUnmarshalNullKeepsValue(t *testing.T) {
	got := Points(4200)
	require.NoError(t, json.Unmarshal([]byte("null"), &got))
	assert.Equal(t, Points(4200), got)
}

func TestPointsIsExactWhereFloat64IsNot(t *testing.T) {
	var tenth, fifth Points
	require.NoError(t, json.Unmarshal([]byte("0.1"), &tenth))
	require.NoError(t, json.Unmarshal([]byte("0.2"), &fifth))

	assert.Equal(t, Points(10), tenth)
	assert.Equal(t, Points(20), fifth)

	sum := tenth + fifth
	assert.Equal(t, Points(30), sum)
	assert.Equal(t, "0.3", sum.String())

	floatTenth, floatFifth := 0.1, 0.2
	assert.NotEqual(t, 0.3, floatTenth+floatFifth)
}

func TestPointsAccumulatesWithoutDrift(t *testing.T) {
	var total Points
	for range 100 {
		total += 1
	}

	assert.Equal(t, Points(100), total)
	assert.Equal(t, "1", total.String())

	var floatTotal float64
	for range 100 {
		floatTotal += 0.01
	}
	assert.NotEqual(t, 1.0, floatTotal)
}

func TestPointsHundredths(t *testing.T) {
	assert.Equal(t, int64(72998), Points(72998).Hundredths())
	assert.Equal(t, int64(0), Points(0).Hundredths())
	assert.Equal(t, int64(-1), Points(-1).Hundredths())
}

func TestPointsPointerFieldOmitEmpty(t *testing.T) {
	type payload struct {
		Accrual *Points `json:"accrual,omitempty"`
	}

	encoded, err := json.Marshal(payload{})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(encoded))

	accrual := Points(72998)
	encoded, err = json.Marshal(payload{Accrual: &accrual})
	require.NoError(t, err)
	assert.JSONEq(t, `{"accrual":729.98}`, string(encoded))

	var decoded payload
	require.NoError(t, json.Unmarshal([]byte(`{"accrual":null}`), &decoded))
	assert.Nil(t, decoded.Accrual)

	require.NoError(t, json.Unmarshal([]byte(`{"accrual":500.5}`), &decoded))
	require.NotNil(t, decoded.Accrual)
	assert.Equal(t, Points(50050), *decoded.Accrual)
}
