// SPDX-License-Identifier: GPL-3.0-or-later

package usb_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/usb"
)

const silhouette = 0x0b4d

// tree writes files below a new directory that stands in for /sys/bus/usb/devices.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content+"\n"), 0o600))
	}

	return root
}

// cameo is a cutter with a vendor-specific interface before its printer interface, and with
// endpoint numbers that nobody would guess.
func cameo() map[string]string {
	return map[string]string{
		"usb1/idVendor":  "1d6b",
		"usb1/idProduct": "0002",
		"usb1/busnum":    "1",
		"usb1/devnum":    "1",

		"1-2/idVendor":  "0b4d",
		"1-2/idProduct": "1139",
		"1-2/busnum":    "1",
		"1-2/devnum":    "14",

		"1-2:1.0/bInterfaceClass":        "ff",
		"1-2:1.0/bInterfaceNumber":       "00",
		"1-2:1.0/ep_81/bEndpointAddress": "81",
		"1-2:1.0/ep_81/bmAttributes":     "02",
		"1-2:1.0/ep_81/wMaxPacketSize":   "0200",
		"1-2:1.0/ep_01/bEndpointAddress": "01",
		"1-2:1.0/ep_01/bmAttributes":     "02",
		"1-2:1.0/ep_01/wMaxPacketSize":   "0200",

		"1-2:1.1/bInterfaceClass":        "07",
		"1-2:1.1/bInterfaceNumber":       "0a",
		"1-2:1.1/ep_83/bEndpointAddress": "83",
		"1-2:1.1/ep_83/bmAttributes":     "03",
		"1-2:1.1/ep_83/wMaxPacketSize":   "0008",
		"1-2:1.1/ep_84/bEndpointAddress": "84",
		"1-2:1.1/ep_84/bmAttributes":     "02",
		"1-2:1.1/ep_84/wMaxPacketSize":   "0040",
		"1-2:1.1/ep_05/bEndpointAddress": "05",
		"1-2:1.1/ep_05/bmAttributes":     "02",
		"1-2:1.1/ep_05/wMaxPacketSize":   "0200",
	}
}

func TestDevices(t *testing.T) {
	t.Parallel()

	files := cameo()
	files["2-1.3/idVendor"] = "0b4d"
	files["2-1.3/idProduct"] = "1137"
	files["2-1.3/busnum"] = "2"
	files["2-1.3/devnum"] = "3"
	files["3-1/idVendor"] = "0b4d" // it is being unplugged, and its other files are gone

	got, err := usb.NewHost(tree(t, files), "").Devices(silhouette)

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "0b4d:1139", got[0].ID())
	assert.Equal(t, "bus 1 device 14", got[0].Location())
	assert.Equal(t, "0b4d:1137", got[1].ID())
	assert.Equal(t, "bus 2 device 3", got[1].Location())
}

func TestNoDevices(t *testing.T) {
	t.Parallel()

	got, err := usb.NewHost(tree(t, nil), "").Devices(silhouette)

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestNoSysfs(t *testing.T) {
	t.Parallel()

	_, err := usb.NewHost(filepath.Join(t.TempDir(), "missing"), "").Devices(silhouette)

	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestOpenErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files func(files map[string]string)
		node  func(t *testing.T, path string)
		want  error
	}{
		{
			name:  "no printer interface",
			files: func(files map[string]string) { files["1-2:1.1/bInterfaceClass"] = "ff" },
			want:  usb.ErrNoPrinter,
		},
		{
			name:  "no bulk input",
			files: func(files map[string]string) { files["1-2:1.1/ep_84/bmAttributes"] = "03" },
			want:  usb.ErrNoPrinter,
		},
		{
			name:  "no bulk output",
			files: func(files map[string]string) { files["1-2:1.1/ep_05/bmAttributes"] = "03" },
			want:  usb.ErrNoPrinter,
		},
		{
			name: "unplugged since the scan",
			want: usb.ErrDisconnected,
		},
		{
			name: "no permission",
			node: func(t *testing.T, path string) {
				t.Helper()

				if os.Geteuid() == 0 {
					t.Skip("root may open everything")
				}

				require.NoError(t, os.WriteFile(path, nil, 0o000))
			},
			want: usb.ErrPermission,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := cameo()
			if tt.files != nil {
				tt.files(files)
			}

			dev := t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(dev, "001"), 0o750))

			if tt.node != nil {
				tt.node(t, filepath.Join(dev, "001", "014"))
			}

			host := usb.NewHost(tree(t, files), dev)
			devices, err := host.Devices(silhouette)
			require.NoError(t, err)
			require.Len(t, devices, 1)

			_, err = host.Open(devices[0])

			require.ErrorIs(t, err, tt.want)
		})
	}
}
