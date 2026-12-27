// SPDX-License-Identifier: GPL-3.0-or-later

// Package cutter asks a Silhouette cutter about its state and runs jobs on it. It can send only a few
// fixed queries, none of which moves anything or changes a setting, and the commands of a job. There is
// no way to send anything else.
package cutter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"
)

// Every query that groundhog may send to a cutter.
const (
	statusRequest   = "\x1b\x05"
	firmwareRequest = "FG\x03"
	toolsRequest    = "\x1b\x15"
)

const (
	etx = 0x03 // ends every reply, and every command of a job

	replyTimeout    = 5 * time.Second
	firmwareTimeout = 10 * time.Second

	maxSlice   = 250 * time.Millisecond // the longest wait before looking at the context again
	idleWait   = 10 * time.Millisecond  // the pause after a read that gave nothing
	quietTime  = 100 * time.Millisecond // how long the cutter must be silent before a query
	quietLimit = 2 * time.Second        // how long to wait for that silence

	bufferSize = 512
)

var (
	// ErrNoReply means that the cutter didn't answer a query in time.
	ErrNoReply = errors.New("the cutter did not reply in time")

	// ErrNotQuiet means that the cutter sends data that nobody asked for, without stopping.
	ErrNotQuiet = errors.New("the cutter keeps sending data that was not asked for")
)

// Transport carries bytes to and from a cutter.
type Transport interface {
	// Write sends all of p, or fails.
	Write(p []byte, timeout time.Duration) error

	// Read waits up to timeout for data. It returns 0 and no error if there is none yet, which may
	// be before the timeout.
	Read(p []byte, timeout time.Duration) (int, error)

	Close() error
}

// Exchange is a query and everything that came back until the cutter's reply ended. Without Sent,
// it is input that was there before a query and was thrown away.
type Exchange struct {
	Query    string
	Sent     []byte
	Received []byte
}

// Report is what a cutter said about itself. What wasn't read is nil.
type Report struct {
	Status    *Reading // the latest
	Firmware  *Reading
	Tools     []Reading // one for each holder
	Exchanges []Exchange
}

// Paused reports whether the cutter is paused. It then answers only the status query.
func (r Report) Paused() bool {
	return r.Status != nil && r.Status.Value == Paused
}

// Query asks the cutter for its status, firmware and tools. If a query fails, it stops there and
// returns what it has read until then. It doesn't close the transport.
func Query(ctx context.Context, t Transport) (Report, error) {
	// The firmware query can change the status on a new connection, so the status is read again.
	return query(ctx, t, []step{
		statusStep("first status query"), firmwareStep(), statusStep("second status query"), toolsStep(),
	})
}

// Recheck is like Query, but asks only for what can change while a cutter is connected: its status and
// tools.
func Recheck(ctx context.Context, t Transport) (Report, error) {
	return query(ctx, t, []step{statusStep("status query"), toolsStep()})
}

// step is one query, and what to do with its reply.
type step struct {
	name    string
	request string
	timeout time.Duration
	store   func(report *Report, reply string)
}

func statusStep(name string) step {
	return step{name, statusRequest, replyTimeout, func(report *Report, reply string) {
		report.Status = new(decodeStatus(reply))
	}}
}

func firmwareStep() step {
	return step{"firmware query", firmwareRequest, firmwareTimeout, func(report *Report, reply string) {
		report.Firmware = new(decodeFirmware(reply))
	}}
}

func toolsStep() step {
	return step{"tools query", toolsRequest, replyTimeout, func(report *Report, reply string) {
		report.Tools = decodeTools(reply)
	}}
}

func query(ctx context.Context, t Transport, steps []step) (Report, error) {
	var report Report

	link := link{transport: t, exchanges: &report.Exchanges}

	for _, step := range steps {
		reply, err := link.ask(ctx, step.name, step.request, step.timeout)
		if err != nil {
			return report, fmt.Errorf("%s: %w", step.name, err)
		}

		step.store(&report, reply)

		if report.Paused() {
			break
		}
	}

	return report, nil
}

// link sends queries one at a time, and the commands of a job. It keeps a record of the queries, unless
// exchanges is nil.
type link struct {
	transport Transport
	exchanges *[]Exchange
	paused    func() // called when a job's cutter is paused; may be nil
	sent      *bool  // set once a job has sent anything; only jobs have it
	canceling bool   // whether the cutter was told to cancel, so that it may report that it does
}

func (l link) record(e Exchange) {
	if l.exchanges != nil {
		*l.exchanges = append(*l.exchanges, e)
	}
}

// ask sends a request once and returns the reply without its end mark. Replies don't say what they
// answer, so whatever arrived before the request or follows the reply is thrown away.
func (l link) ask(ctx context.Context, name, request string, timeout time.Duration) (string, error) {
	if err := l.discard(ctx); err != nil {
		return "", err
	}

	deadline := time.Now().Add(timeout)
	exchange := Exchange{Query: name, Sent: []byte(request)}

	err := l.transport.Write([]byte(request), timeout)
	for err == nil && !bytes.ContainsRune(exchange.Received, etx) {
		if !time.Now().Before(deadline) {
			err = ErrNoReply

			break
		}

		var data []byte

		data, err = l.read(ctx, time.Until(deadline))
		exchange.Received = append(exchange.Received, data...)
	}

	l.record(exchange)

	// A reply that is complete counts, even if the read also failed.
	reply, _, complete := bytes.Cut(exchange.Received, []byte{etx})
	if complete {
		return string(reply), nil
	}

	return "", err
}

// discard throws away input until the cutter has been silent for a moment.
func (l link) discard(ctx context.Context) error {
	var stale []byte

	defer func() {
		if len(stale) > 0 {
			l.record(Exchange{Query: "discarded input", Received: stale})
		}
	}()

	limit := time.Now().Add(quietLimit)
	quiet := time.Now().Add(quietTime)

	for time.Now().Before(quiet) {
		if time.Now().After(limit) {
			return ErrNotQuiet
		}

		data, err := l.read(ctx, time.Until(quiet))
		stale = append(stale, data...)

		if err != nil {
			return err
		}

		if len(data) > 0 {
			quiet = time.Now().Add(quietTime)
		}
	}

	return ctx.Err()
}

// read waits for data for a short while, and at most for the given time. An empty read isn't the
// end of the input: the data just isn't there yet.
func (l link) read(ctx context.Context, wait time.Duration) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	buf := make([]byte, bufferSize)

	n, err := l.transport.Read(buf, min(wait, maxSlice))
	if n == 0 && err == nil {
		time.Sleep(idleWait)
	}

	return buf[:n], err
}
