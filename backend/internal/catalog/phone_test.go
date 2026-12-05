package catalog

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCustomerPhone(t *testing.T) {
	for in, want := range map[string]string{
		"9876543210":       "9876543210",
		" 98765 43210 ":    "9876543210",
		"+91 98765-43210":  "9876543210",
		"+919876543210":    "9876543210",
		"919876543210":     "9876543210",
		"09876543210":      "9876543210",
		"(98765) 43210":    "9876543210",
		"6000000000":       "6000000000",
		"98765\u00a043210": "9876543210",
	} {
		got, err := customerPhone(in, false)
		require.NoError(t, err, in)
		require.Equal(t, want, got, in)
	}
	for _, bad := range []string{"", "  ", "12345", "5876543210", "98765432100", "+1 415 555 0100", "98765abcde", "020 2345 6789"} {
		_, err := customerPhone(bad, false)
		require.Error(t, err, bad)
	}
	// The walk-in customer needs no phone.
	got, err := customerPhone("", true)
	require.NoError(t, err)
	require.Equal(t, "", got)
	got, err = customerPhone(" anything ", true)
	require.NoError(t, err)
	require.Equal(t, "anything", got)
}

func TestSupplierPhone(t *testing.T) {
	for _, ok := range []string{"9876543210", "020 2345 6789", "+91 98765 43210", "(022) 2345-6789", "+44 20 7946 0958"} {
		got, err := supplierPhone(" " + ok + " ")
		require.NoError(t, err, ok)
		require.Equal(t, ok, got)
	}
	for _, bad := range []string{"", "12345", "98765 4321x", "1234567890123456", "98+76543210", "phone 9876543210"} {
		_, err := supplierPhone(bad)
		require.Error(t, err, bad)
	}
}
