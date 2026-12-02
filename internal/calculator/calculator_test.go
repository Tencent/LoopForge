package calculator

import (
	"errors"
	"math/big"
	"testing"
)

func rat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("invalid rational %q", s)
	}
	return r
}

func TestAdd(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want string
	}{
		{name: "positives", a: "2", b: "3", want: "5"},
		{name: "negatives", a: "-4", b: "-6", want: "-10"},
		{name: "mixed signs", a: "10", b: "-3", want: "7"},
		{name: "decimals", a: "1/10", b: "2/10", want: "3/10"},
		{name: "zero", a: "0", b: "8", want: "8"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Add(rat(t, tc.a), rat(t, tc.b))
			if got.Cmp(rat(t, tc.want)) != 0 {
				t.Fatalf("Add(%s, %s) = %s, want %s", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestSub(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want string
	}{
		{name: "positives", a: "9", b: "4", want: "5"},
		{name: "negative result", a: "3", b: "8", want: "-5"},
		{name: "negatives", a: "-2", b: "-5", want: "3"},
		{name: "decimals", a: "1/2", b: "1/4", want: "1/4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Sub(rat(t, tc.a), rat(t, tc.b))
			if got.Cmp(rat(t, tc.want)) != 0 {
				t.Fatalf("Sub(%s, %s) = %s, want %s", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestMul(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want string
	}{
		{name: "positives", a: "6", b: "7", want: "42"},
		{name: "by zero", a: "12", b: "0", want: "0"},
		{name: "negatives", a: "-3", b: "-5", want: "15"},
		{name: "mixed signs", a: "-4", b: "2", want: "-8"},
		{name: "fractions", a: "2/3", b: "3/4", want: "1/2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Mul(rat(t, tc.a), rat(t, tc.b))
			if got.Cmp(rat(t, tc.want)) != 0 {
				t.Fatalf("Mul(%s, %s) = %s, want %s", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestDiv(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want string
	}{
		{name: "positives", a: "8", b: "2", want: "4"},
		{name: "fraction", a: "1", b: "4", want: "1/4"},
		{name: "negative dividend", a: "-9", b: "3", want: "-3"},
		{name: "negative divisor", a: "9", b: "-3", want: "-3"},
		{name: "repeating decimal", a: "1", b: "3", want: "1/3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Div(rat(t, tc.a), rat(t, tc.b))
			if err != nil {
				t.Fatalf("Div(%s, %s) error = %v", tc.a, tc.b, err)
			}
			if got.Cmp(rat(t, tc.want)) != 0 {
				t.Fatalf("Div(%s, %s) = %s, want %s", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestDivByZero(t *testing.T) {
	got, err := Div(rat(t, "1"), rat(t, "0"))
	if !errors.Is(err, ErrDivideByZero) {
		t.Fatalf("Div(1, 0) error = %v, want %v", err, ErrDivideByZero)
	}
	if got != nil {
		t.Fatalf("Div(1, 0) = %s, want nil", got)
	}
}
