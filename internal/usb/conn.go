// SPDX-License-Identifier: GPL-3.0-or-later

package usb

import (
	"errors"
	"fmt"
	"math"
	"time"

	"golang.org/x/sys/unix"
)

// printerDriver is the kernel's driver for printers, the only one that may be detached.
const printerDriver = "usblp"

// kernel is what a connection needs from usbfs. Its errors are the kernel's own.
type kernel interface {
	// driver names the driver that holds an interface. The name is empty if there is none.
	driver(iface uint16) (string, error)

	// claim takes an interface that nothing holds.
	claim(iface uint16) error

	// detachAndClaim takes an interface from printerDriver. It fails if anything else holds it.
	detachAndClaim(iface uint16) error

	release(iface uint16) error

	// reattach lets the kernel find a driver for an interface.
	reattach(iface uint16) error

	// bulk makes one transfer in the direction that the endpoint's address says.
	bulk(endpoint uint32, p []byte, millis uint32) (int, error)

	close() error
}

// Conn is a claimed printer interface.
type Conn struct {
	kernel   kernel
	printer  printerInterface
	detached bool   // whether printerDriver must get the interface back
	unread   []byte // received, but not yet returned by Read
}

// claim takes the interface. If that fails, it closes k.
func claim(k kernel, printer printerInterface) (*Conn, error) {
	driver, err := k.driver(printer.number)
	detach := driver == printerDriver

	switch {
	case err != nil:
	case detach:
		err = k.detachAndClaim(printer.number)
	default:
		// A driver may have attached in the meantime. This fails then, instead of detaching a
		// driver that Close wouldn't know about.
		err = k.claim(printer.number)
	}

	if err != nil {
		return nil, errors.Join(fmt.Errorf("claiming the printer interface: %w", explain(err)), k.close())
	}

	return &Conn{kernel: k, printer: printer, detached: detach}, nil
}

// Write sends p in a single transfer. If that fails, part of p may have been sent, so nothing is
// ever sent again. Write can't be interrupted before the timeout.
func (c *Conn) Write(p []byte, timeout time.Duration) error {
	n, err := c.kernel.bulk(c.printer.out, p, millis(timeout))

	switch {
	case errors.Is(err, unix.ETIMEDOUT), errors.Is(err, unix.EINTR):
		return fmt.Errorf("%w (%w)", ErrWrite, err)
	case err != nil:
		return fmt.Errorf("sending: %w", explain(err))
	case n != len(p):
		return fmt.Errorf("%w: it took %d of %d bytes", ErrWrite, n, len(p))
	}

	return nil
}

// Read waits up to timeout for data. It returns 0 and no error if there is none yet, which may be
// before the timeout.
func (c *Conn) Read(p []byte, timeout time.Duration) (int, error) {
	if len(c.unread) == 0 {
		// If a transfer times out, the kernel drops what it had received of it. A transfer of a
		// single packet can't be cut off in the middle.
		buf := make([]byte, c.printer.packetSize)

		n, err := c.kernel.bulk(c.printer.in, buf, millis(timeout))
		if errors.Is(err, unix.ETIMEDOUT) || errors.Is(err, unix.EINTR) {
			return 0, nil
		}

		if err != nil {
			return 0, fmt.Errorf("receiving: %w", explain(err))
		}

		c.unread = buf[:n]
	}

	n := copy(p, c.unread)
	c.unread = c.unread[n:]

	return n, nil
}

// Close gives the interface back to whoever had it. It is no error if the device is gone.
func (c *Conn) Close() error {
	errs := []error{c.kernel.release(c.printer.number)}

	if c.detached {
		errs = append(errs, c.kernel.reattach(c.printer.number))
	}

	for i, err := range errs {
		if errors.Is(explain(err), ErrDisconnected) {
			errs[i] = nil
		}
	}

	return errors.Join(append(errs, c.kernel.close())...)
}

// millis converts a timeout for the kernel. It rounds up, because zero would mean no timeout.
func millis(timeout time.Duration) uint32 {
	return uint32(min(max(1, math.Ceil(float64(timeout)/float64(time.Millisecond))), math.MaxInt32))
}
