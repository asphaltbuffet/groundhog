// SPDX-License-Identifier: GPL-3.0-or-later

// Package usb finds devices on Linux and exchanges data with those that have a printer interface.
// It uses usbfs, so it needs neither the usblp driver nor libusb.
package usb

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

var (
	// ErrNoPrinter means that the device has no printer interface with bulk input and output.
	ErrNoPrinter = errors.New("the device has no usable printer interface")

	// ErrPermission means that the user may not open the device.
	ErrPermission = errors.New("no permission to use the device")

	// ErrBusy means that another program or driver holds the device.
	ErrBusy = errors.New("the device is in use")

	// ErrDisconnected means that the device is gone.
	ErrDisconnected = errors.New("the device was disconnected")

	// ErrWrite means that the device didn't take everything that was sent.
	ErrWrite = errors.New("the device did not accept the data")
)

const (
	classPrinter = 0x07

	directionIn      = 0x80 // the bit in an endpoint's address that marks input
	transferTypeMask = 0x03
	transferTypeBulk = 0x02
	packetSizeMask   = 0x07ff
)

// Device is a connected USB device.
type Device struct {
	Vendor, Product uint16
	Bus, Address    int

	name string // its directory in sysfs
}

// ID returns the vendor and product, such as "0b4d:1139".
func (d Device) ID() string {
	return fmt.Sprintf("%04x:%04x", d.Vendor, d.Product)
}

// Location says where the device is, in the same terms as lsusb.
func (d Device) Location() string {
	return fmt.Sprintf("bus %d device %d", d.Bus, d.Address)
}

// Host is a computer's USB system.
type Host struct {
	sysfs, devfs string
}

// NewHost returns the USB system that is described in the sysfs directory and whose device nodes
// are in the devfs directory.
func NewHost(sysfs, devfs string) Host {
	return Host{sysfs: sysfs, devfs: devfs}
}

// System returns the USB system of this computer.
func System() Host {
	return NewHost("/sys/bus/usb/devices", "/dev/bus/usb")
}

// Devices finds a vendor's devices. It needs no permission and sends nothing to them.
func (h Host) Devices(vendor uint16) ([]Device, error) {
	entries, err := os.ReadDir(h.sysfs)
	if err != nil {
		return nil, fmt.Errorf("looking for USB devices: %w", err)
	}

	var devices []Device

	for _, entry := range entries {
		// Names with a colon are interfaces.
		if strings.Contains(entry.Name(), ":") {
			continue
		}

		// A device that can't be read is being unplugged.
		device, readErr := h.device(entry.Name())
		if readErr == nil && device.Vendor == vendor {
			devices = append(devices, device)
		}
	}

	slices.SortFunc(devices, func(a, b Device) int {
		return cmp.Or(cmp.Compare(a.Bus, b.Bus), cmp.Compare(a.Address, b.Address))
	})

	return devices, nil
}

// Open claims the device's printer interface. Close the connection to give it back.
func (h Host) Open(d Device) (*Conn, error) {
	printer, err := h.printerInterface(d)
	if err != nil {
		return nil, err
	}

	node := filepath.Join(h.devfs, fmt.Sprintf("%03d", d.Bus), fmt.Sprintf("%03d", d.Address))

	fd, err := unix.Open(node, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", node, explain(err))
	}

	return claim(usbfs(fd), printer)
}

func (h Host) device(name string) (Device, error) {
	const (
		decimal = 10
		hex     = 16
	)

	dir := filepath.Join(h.sysfs, name)

	vendor, vendorErr := readNumber(dir, "idVendor", hex)
	product, productErr := readNumber(dir, "idProduct", hex)
	bus, busErr := readNumber(dir, "busnum", decimal)
	address, addressErr := readNumber(dir, "devnum", decimal)

	return Device{
		Vendor: vendor, Product: product, Bus: int(bus), Address: int(address), name: name,
	}, errors.Join(vendorErr, productErr, busErr, addressErr)
}

// printerInterface is what is needed to talk to a printer-class interface.
type printerInterface struct {
	number     uint16
	in, out    uint32 // endpoint addresses
	packetSize int    // the most that the input endpoint sends at once
}

func (h Host) printerInterface(d Device) (printerInterface, error) {
	dirs, err := filepath.Glob(filepath.Join(h.sysfs, d.name+":*"))
	if err != nil {
		return printerInterface{}, fmt.Errorf("looking for the interfaces of %s: %w", d.ID(), err)
	}

	for _, dir := range dirs {
		if p, ok := readPrinterInterface(dir); ok {
			return p, nil
		}
	}

	return printerInterface{}, ErrNoPrinter
}

// readPrinterInterface reads an interface from sysfs. It reports false if that isn't a printer
// interface with bulk endpoints for both directions.
func readPrinterInterface(dir string) (printerInterface, bool) {
	const hex = 16

	class, classErr := readNumber(dir, "bInterfaceClass", hex)
	number, numberErr := readNumber(dir, "bInterfaceNumber", hex)

	if classErr != nil || numberErr != nil || class != classPrinter {
		return printerInterface{}, false
	}

	p := printerInterface{number: number}

	endpoints, _ := filepath.Glob(filepath.Join(dir, "ep_*")) // the pattern is valid
	for _, endpoint := range endpoints {
		address, addressErr := readNumber(endpoint, "bEndpointAddress", hex)
		attributes, attributesErr := readNumber(endpoint, "bmAttributes", hex)
		size, sizeErr := readNumber(endpoint, "wMaxPacketSize", hex)

		if errors.Join(addressErr, attributesErr, sizeErr) != nil || attributes&transferTypeMask != transferTypeBulk {
			continue
		}

		switch {
		case address&directionIn == 0 && p.out == 0:
			p.out = uint32(address)
		case address&directionIn != 0 && p.in == 0:
			p.in, p.packetSize = uint32(address), int(size&packetSizeMask)
		}
	}

	return p, p.in != 0 && p.out != 0 && p.packetSize != 0
}

func readNumber(dir, name string, base int) (uint16, error) {
	const bits = 16

	text, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return 0, fmt.Errorf("reading a USB device: %w", err)
	}

	n, err := strconv.ParseUint(strings.TrimSpace(string(text)), base, bits)
	if err != nil {
		return 0, fmt.Errorf("reading %s of a USB device: %w", name, err)
	}

	return uint16(n), nil
}

// explain turns the kernel's error into one of this package's, if there is one for it.
func explain(err error) error {
	var known error

	switch {
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
		known = ErrPermission
	case errors.Is(err, unix.EBUSY):
		known = ErrBusy
	case errors.Is(err, unix.ENODEV), errors.Is(err, unix.ENOENT), errors.Is(err, unix.ESHUTDOWN):
		known = ErrDisconnected
	default:
		return err
	}

	return fmt.Errorf("%w (%w)", known, err)
}
