// SPDX-License-Identifier: GPL-3.0-or-later

package usb

import (
	"errors"
	"fmt"
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// fakeKernel stands in for usbfs and records what it is asked to do.
type fakeKernel struct {
	calls  []string
	bound  string // the driver that holds the interface
	errs   map[string]error
	input  []string
	short  bool
	millis []uint32
}

func (k *fakeKernel) call(name string) error {
	k.calls = append(k.calls, name)

	return k.errs[name]
}

func (k *fakeKernel) driver(uint16) (string, error) { return k.bound, k.errs["driver"] }
func (k *fakeKernel) claim(n uint16) error          { return k.call(fmt.Sprintf("claim %d", n)) }
func (k *fakeKernel) detachAndClaim(n uint16) error {
	return k.call(fmt.Sprintf("detach and claim %d", n))
}
func (k *fakeKernel) release(uint16) error  { return k.call("release") }
func (k *fakeKernel) reattach(uint16) error { return k.call("reattach") }
func (k *fakeKernel) close() error          { return k.call("close") }

func (k *fakeKernel) bulk(endpoint uint32, p []byte, millis uint32) (int, error) {
	k.millis = append(k.millis, millis)

	err := k.call(fmt.Sprintf("bulk %#x %d", endpoint, len(p)))
	if err != nil {
		return 0, err
	}

	if endpoint&directionIn == 0 {
		if k.short {
			return len(p) - 1, nil
		}

		return len(p), nil
	}

	n := copy(p, k.input[0])
	k.input = k.input[1:]

	return n, nil
}

func printer() printerInterface {
	return printerInterface{number: 10, in: 0x84, out: 0x05, packetSize: 64}
}

func TestClaimAndClose(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		bound string
		errs  map[string]error
		want  []string
	}{
		{"no driver", "", nil, []string{"claim 10", "release", "close"}},
		{"usblp", "usblp", nil, []string{"detach and claim 10", "release", "reattach", "close"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			k := &fakeKernel{bound: tt.bound}
			c, err := claim(k, printer())
			require.NoError(t, err)
			require.NoError(t, c.Close())
			assert.Equal(t, tt.want, k.calls)
		})
	}
}

func TestClaimFails(t *testing.T) {
	t.Parallel()

	for errno, want := range map[error]error{
		unix.EBUSY:  ErrBusy,
		unix.ENODEV: ErrDisconnected,
		unix.EACCES: ErrPermission,
	} {
		k := &fakeKernel{bound: "usbfs", errs: map[string]error{"claim 10": errno}}

		_, err := claim(k, printer())

		require.ErrorIs(t, err, want)
		assert.Equal(t, []string{"claim 10", "close"}, k.calls, "nothing was taken, so nothing is given back")
	}
}

// If usblp attaches after groundhog looked for a driver, groundhog must not detach it unknowingly:
// it would not give it back.
func TestDriverAttachesBeforeClaim(t *testing.T) {
	t.Parallel()

	k := &fakeKernel{bound: "", errs: map[string]error{"claim 10": unix.EBUSY}}

	_, err := claim(k, printer())

	require.ErrorIs(t, err, ErrBusy)
	assert.Equal(t, []string{"claim 10", "close"}, k.calls)
}

func TestCloseAfterUnplugging(t *testing.T) {
	t.Parallel()

	k := &fakeKernel{bound: "usblp", errs: map[string]error{"release": unix.ENODEV, "reattach": unix.ENODEV}}
	c, err := claim(k, printer())
	require.NoError(t, err)

	require.NoError(t, c.Close(), "there is nothing left to give back")
	assert.Equal(t, []string{"detach and claim 10", "release", "reattach", "close"}, k.calls)
}

func TestCloseReportsFailure(t *testing.T) {
	t.Parallel()

	errStuck := errors.New("stuck")
	k := &fakeKernel{bound: "usblp", errs: map[string]error{"reattach": errStuck}}
	c, err := claim(k, printer())
	require.NoError(t, err)

	require.ErrorIs(t, c.Close(), errStuck)
	assert.Contains(t, k.calls, "close")
}

func TestReadAsksForOnePacket(t *testing.T) {
	t.Parallel()

	k := &fakeKernel{input: []string{"abcde", "", "f"}}
	c, err := claim(k, printer())
	require.NoError(t, err)

	p := make([]byte, 3)

	var got []string

	for range 4 {
		n, readErr := c.Read(p, time.Second)
		require.NoError(t, readErr)

		got = append(got, string(p[:n]))
	}

	assert.Equal(t, []string{"abc", "de", "", "f"}, got)
	assert.Equal(t, []string{"claim 10", "bulk 0x84 64", "bulk 0x84 64", "bulk 0x84 64"}, k.calls)
}

func TestReadErrors(t *testing.T) {
	t.Parallel()

	for errno, want := range map[error]error{
		unix.ETIMEDOUT: nil,
		unix.EINTR:     nil,
		unix.ENODEV:    ErrDisconnected,
		unix.ESHUTDOWN: ErrDisconnected,
		unix.EPIPE:     unix.EPIPE,
	} {
		k := &fakeKernel{errs: map[string]error{"bulk 0x84 64": errno}}
		c, err := claim(k, printer())
		require.NoError(t, err)

		n, err := c.Read(make([]byte, 10), time.Second)

		assert.Zero(t, n)
		require.ErrorIs(t, err, want)
	}
}

func TestWrite(t *testing.T) {
	t.Parallel()

	k := &fakeKernel{}
	c, err := claim(k, printer())
	require.NoError(t, err)

	require.NoError(t, c.Write([]byte("ab"), 5*time.Second))
	assert.Equal(t, []string{"claim 10", "bulk 0x5 2"}, k.calls)

	k.short = true
	require.ErrorIs(t, c.Write([]byte("ab"), 5*time.Second), ErrWrite)
	assert.Len(t, k.calls, 3, "the rest is not sent on its own")
}

func TestWriteIsNeverRepeated(t *testing.T) {
	t.Parallel()

	for _, errno := range []error{unix.ETIMEDOUT, unix.EINTR} {
		k := &fakeKernel{errs: map[string]error{"bulk 0x5 2": errno}}
		c, err := claim(k, printer())
		require.NoError(t, err)

		require.ErrorIs(t, c.Write([]byte("ab"), time.Second), ErrWrite)
		assert.Len(t, k.calls, 2)
	}
}

// For usbfs a timeout of zero means forever.
func TestTimeoutIsNeverZero(t *testing.T) {
	t.Parallel()

	k := &fakeKernel{input: []string{"", "", ""}}
	c, err := claim(k, printer())
	require.NoError(t, err)

	for _, timeout := range []time.Duration{0, time.Microsecond, 250 * time.Millisecond} {
		_, err = c.Read(make([]byte, 1), timeout)
		require.NoError(t, err)
	}

	assert.Equal(t, []uint32{1, 1, 250}, k.millis)
}

// The expected values come from a C program that printed them from the kernel's
// linux/usbdevice_fs.h on amd64. The same values were checked as static assertions in C for arm64.
func TestMatchesKernelHeader(t *testing.T) {
	t.Parallel()

	assert.EqualValues(t, 0xc0185502, reqBulk)
	assert.EqualValues(t, 0x41045508, reqGetDriver)
	assert.EqualValues(t, 0x8004550f, reqClaimInterface)
	assert.EqualValues(t, 0x80045510, reqReleaseInterface)
	assert.EqualValues(t, 0xc0105512, reqIoctl)
	assert.EqualValues(t, 0x5517, reqConnect)
	assert.EqualValues(t, 0x8108551b, reqDisconnectClaim)

	assert.EqualValues(t, 24, unsafe.Sizeof(bulkTransfer{}))
	assert.EqualValues(t, 0, unsafe.Offsetof(bulkTransfer{}.endpoint))
	assert.EqualValues(t, 4, unsafe.Offsetof(bulkTransfer{}.length))
	assert.EqualValues(t, 8, unsafe.Offsetof(bulkTransfer{}.timeout))
	assert.EqualValues(t, 16, unsafe.Offsetof(bulkTransfer{}.data))

	assert.EqualValues(t, 260, unsafe.Sizeof(getDriver{}))
	assert.EqualValues(t, 4, unsafe.Offsetof(getDriver{}.driver))

	assert.EqualValues(t, 16, unsafe.Sizeof(driverIoctl{}))
	assert.EqualValues(t, 4, unsafe.Offsetof(driverIoctl{}.code))
	assert.EqualValues(t, 8, unsafe.Offsetof(driverIoctl{}.data))

	assert.EqualValues(t, 264, unsafe.Sizeof(disconnectClaim{}))
	assert.EqualValues(t, 4, unsafe.Offsetof(disconnectClaim{}.flags))
	assert.EqualValues(t, 8, unsafe.Offsetof(disconnectClaim{}.driver))
}

// These don't compile if a size is wrong, so that vetting for arm64 checks it too.
var (
	_ [24]byte  = [unsafe.Sizeof(bulkTransfer{})]byte{}
	_ [260]byte = [unsafe.Sizeof(getDriver{})]byte{}
	_ [16]byte  = [unsafe.Sizeof(driverIoctl{})]byte{}
	_ [264]byte = [unsafe.Sizeof(disconnectClaim{})]byte{}
)
