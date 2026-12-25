// SPDX-License-Identifier: GPL-3.0-or-later

package usb

import (
	"bytes"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The structs mirror those in the kernel's linux/usbdevice_fs.h.

const driverNameSize = 256

type bulkTransfer struct {
	endpoint uint32
	length   uint32
	timeout  uint32 // in milliseconds
	data     unsafe.Pointer
}

type getDriver struct {
	iface  uint32
	driver [driverNameSize]byte
}

type driverIoctl struct {
	iface int32
	code  int32
	data  unsafe.Pointer
}

type disconnectClaim struct {
	iface  uint32
	flags  uint32
	driver [driverNameSize]byte
}

// claimIfDriver makes a claim fail if the interface has a driver other than the one named.
const claimIfDriver = 0x01

// Request numbers are built as in the kernel's asm-generic/ioctl.h, which both amd64 and arm64 use:
// the direction, the size of the argument, the letter U and a number.
const (
	dirWrite = 1 << 30
	dirRead  = 2 << 30
	letter   = 'U' << 8
	sizeBit  = 16

	reqBulk             = dirRead | dirWrite | unsafe.Sizeof(bulkTransfer{})<<sizeBit | letter | 2
	reqGetDriver        = dirWrite | unsafe.Sizeof(getDriver{})<<sizeBit | letter | 8
	reqClaimInterface   = dirRead | unsafe.Sizeof(uint32(0))<<sizeBit | letter | 15
	reqReleaseInterface = dirRead | unsafe.Sizeof(uint32(0))<<sizeBit | letter | 16
	reqIoctl            = dirRead | dirWrite | unsafe.Sizeof(driverIoctl{})<<sizeBit | letter | 18
	reqConnect          = letter | 23
	reqDisconnectClaim  = dirRead | unsafe.Sizeof(disconnectClaim{})<<sizeBit | letter | 27
)

var errNotReattached = errors.New("no driver took the printer interface back; reconnect the device to restore it")

// usbfs is the file descriptor of an open device node.
type usbfs int

func (fd usbfs) driver(iface uint16) (string, error) {
	arg := getDriver{iface: uint32(iface)}

	_, err := fd.ioctl(reqGetDriver, unsafe.Pointer(&arg))
	if errors.Is(err, unix.ENODATA) {
		return "", nil
	}

	name, _, _ := bytes.Cut(arg.driver[:], []byte{0})

	return string(name), err
}

func (fd usbfs) claim(iface uint16) error {
	arg := uint32(iface)

	_, err := fd.ioctl(reqClaimInterface, unsafe.Pointer(&arg))

	return err
}

func (fd usbfs) detachAndClaim(iface uint16) error {
	arg := disconnectClaim{iface: uint32(iface), flags: claimIfDriver}
	copy(arg.driver[:], printerDriver)

	_, err := fd.ioctl(reqDisconnectClaim, unsafe.Pointer(&arg))

	return err
}

func (fd usbfs) release(iface uint16) error {
	arg := uint32(iface)

	_, err := fd.ioctl(reqReleaseInterface, unsafe.Pointer(&arg))

	return err
}

func (fd usbfs) reattach(iface uint16) error {
	arg := driverIoctl{iface: int32(iface), code: reqConnect}

	bound, err := fd.ioctl(reqIoctl, unsafe.Pointer(&arg))
	if err == nil && bound == 0 {
		return errNotReattached
	}

	return err
}

func (fd usbfs) bulk(endpoint uint32, p []byte, millis uint32) (int, error) {
	arg := bulkTransfer{
		endpoint: endpoint,
		length:   uint32(len(p)), //nolint:gosec // buffers here are a few hundred bytes
		timeout:  millis,
		data:     unsafe.Pointer(unsafe.SliceData(p)),
	}

	return fd.ioctl(reqBulk, unsafe.Pointer(&arg))
}

func (fd usbfs) close() error {
	if err := unix.Close(int(fd)); err != nil {
		return fmt.Errorf("closing the device: %w", err)
	}

	return nil
}

// ioctl makes a usbfs request. arg points to the struct that belongs to it.
func (fd usbfs) ioctl(request uintptr, arg unsafe.Pointer) (int, error) {
	n, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, uintptr(arg))
	if errno != 0 {
		return 0, errno
	}

	return int(n), nil
}
