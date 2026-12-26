// SPDX-License-Identifier: GPL-3.0-or-later

// Package cuttertest has two cutters for tests: one gives scripted answers, the other keeps state.
package cuttertest

import "time"

// Read is what one read from the cutter gives. Without data or an error, it is a zero-length read.
type Read struct {
	After time.Duration // how long the data takes to arrive
	Data  string
	Err   error
}

// Answer is how the cutter reacts to one query.
type Answer struct {
	WriteErr error
	Reads    []Read
}

// Reply is an answer that arrives in the given pieces, one for each read.
func Reply(pieces ...string) Answer {
	var a Answer
	for _, piece := range pieces {
		a.Reads = append(a.Reads, Read{Data: piece})
	}

	return a
}

// Fake is a cutter that gives scripted answers, in order, whatever it is asked. Once it runs out
// of answers it is silent. It sleeps while it waits, so use it in a synctest bubble.
type Fake struct {
	Input    []Read // what can be read now; an answer is added when its query is written
	Answers  []Answer
	CloseErr error

	Sent     []string        // what was written, in order
	Timeouts []time.Duration // of every call to Read
	Closed   bool
}

// Ready is a cutter that is ready and has an AutoBlade in the first holder.
func Ready() *Fake {
	return &Fake{Answers: []Answer{
		Reply("0\x03"), Reply("CAMEO 4 PRO V5.05    \x03"), Reply("0\x03"), Reply(" 2, 0\x03"),
	}}
}

// Write records p and lines up the next answer.
func (f *Fake) Write(p []byte, _ time.Duration) error {
	f.Sent = append(f.Sent, string(p))

	if len(f.Answers) == 0 {
		return nil
	}

	answer := f.Answers[0]
	f.Answers = f.Answers[1:]
	f.Input = append(f.Input, answer.Reads...)

	return answer.WriteErr
}

// Read gives the next piece of data, or nothing if none arrives within the timeout.
func (f *Fake) Read(p []byte, timeout time.Duration) (int, error) {
	f.Timeouts = append(f.Timeouts, timeout)

	if len(f.Input) == 0 {
		time.Sleep(timeout)

		return 0, nil
	}

	next := &f.Input[0]
	if next.After > timeout {
		time.Sleep(timeout)
		next.After -= timeout

		return 0, nil
	}

	time.Sleep(next.After)

	n := copy(p, next.Data)
	if n < len(next.Data) {
		*next = Read{Data: next.Data[n:], Err: next.Err}

		return n, nil
	}

	err := next.Err
	f.Input = f.Input[1:]

	return n, err
}

// Close records that the cutter was closed.
func (f *Fake) Close() error {
	f.Closed = true

	return f.CloseErr
}
