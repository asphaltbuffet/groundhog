// SPDX-License-Identifier: GPL-3.0-or-later

package cuttertest

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// What a [Machine] can be asked.
const (
	StatusQuery   = "\x1b\x05"
	FirmwareQuery = "FG\x03"
	ToolsQuery    = "\x1b\x15"
	CancelRequest = "\x1b\x09"
)

// The states that a [Machine] can be put in, as status codes.
const (
	StateReady     = "0"
	StateBusy      = "1"
	StateNoMat     = "2"
	StatePaused    = "3"
	StateCanceling = "4"
)

// bytesPerSecond is how fast a real Cameo 4 Pro takes data.
const bytesPerSecond = 780

// ErrNotTaken means that a write's timeout was too short for the cutter.
var ErrNotTaken = errors.New("the fake cutter did not take the data in time")

// Machine is a cutter that keeps state, so it can be asked for its status any number of times. It takes
// data as slowly as the real one, and sleeps while it does, so use it in a synctest bubble.
type Machine struct {
	State    string // the status code when it isn't moving
	Firmware string // with its padding
	Tools    string // the reply about both holders, without its end mark

	// Moving is how long each write of commands keeps it busy.
	Moving time.Duration

	OnCommands func(text string) // called for each write of commands, once it was carried out
	OnStatus   func(code string) // called for each status query, once it was answered
	WriteErr   error             // what every write gives, if it isn't nil

	Writes []string // everything that was sent, in order
	Faults []string // what would be wrong to send to a real cutter
	Closed bool

	input     string
	busyUntil time.Time
	resumeAt  time.Time
	canceled  bool // whether it was told to cancel, which it reports while it still moves
}

// WithPen is a ready machine that has a pen in the first holder.
func WithPen() *Machine {
	const moving = 3 * time.Second

	return &Machine{
		State: StateReady, Firmware: "CAMEO 4 PRO V1.20    ", Tools: " 7, 0", Moving: moving,
	}
}

// Commands returns the writes that weren't queries.
func (m *Machine) Commands() []string {
	var commands []string

	for _, write := range m.Writes {
		if write != StatusQuery && write != FirmwareQuery && write != ToolsQuery {
			commands = append(commands, write)
		}
	}

	return commands
}

// Write takes p at the speed of a real cutter, or fails if the timeout is too short for that.
func (m *Machine) Write(p []byte, timeout time.Duration) error {
	text := string(p)
	m.Writes = append(m.Writes, text)

	if m.WriteErr != nil {
		return m.WriteErr
	}

	needed := time.Duration(len(p)) * time.Second / bytesPerSecond
	time.Sleep(min(needed, timeout))

	if needed > timeout {
		return ErrNotTaken
	}

	switch text {
	case StatusQuery:
		code := m.status()
		m.input += code + "\x03"

		if m.OnStatus != nil {
			m.OnStatus(code)
		}
	case FirmwareQuery:
		m.answer(m.Firmware)
	case ToolsQuery:
		m.answer(m.Tools)
	case CancelRequest:
		// It finishes the line that it is drawing, and forgets the rest. A paused one reports that it is
		// for a moment longer.
		left := min(m.Moving, max(0, time.Until(m.busyUntil)))

		if m.status() == StatePaused {
			m.resumeAt = time.Now().Add(time.Second)
			left += time.Second
		}

		m.canceled = true
		m.busyUntil = time.Now().Add(left)
	default:
		m.obey(text)

		if m.OnCommands != nil {
			m.OnCommands(text)
		}
	}

	return nil
}

// Read gives what it has to say, or nothing once the timeout is over.
func (m *Machine) Read(p []byte, timeout time.Duration) (int, error) {
	if m.input == "" {
		time.Sleep(timeout)

		return 0, nil
	}

	n := copy(p, m.input)
	m.input = m.input[n:]

	return n, nil
}

// Close records that the connection was closed.
func (m *Machine) Close() error {
	m.Closed = true

	return nil
}

// Pause is somebody pressing the pause button, and pressing it again after the given time.
func (m *Machine) Pause(d time.Duration) { m.resumeAt = time.Now().Add(d) }

func (m *Machine) status() string {
	now := time.Now()

	switch {
	case m.State != StateReady:
		return m.State
	case now.Before(m.resumeAt):
		return StatePaused
	case now.Before(m.busyUntil) && m.canceled:
		return StateCanceling
	case now.Before(m.busyUntil):
		return StateBusy
	default:
		return StateReady
	}
}

// answer replies to a query, unless the machine is paused: it then answers only the status query.
func (m *Machine) answer(reply string) {
	if m.status() == StatePaused {
		m.faultf("a query other than for the status was sent while paused")

		return
	}

	m.input += reply + "\x03"
}

// obey checks commands as strictly as it can, because a real cutter would just do something wrong.
func (m *Machine) obey(text string) {
	known := regexp.MustCompile(`^(TG1|FN0|TB50,0|\\0,0|Z\d+,\d+|J[01]|FX\d+,1|TJ3|!\d+,1|FC0,1,1|FE0,1|FF0,0,1|` +
		`M\d+,\d+|D\d+,\d+|L0)$`)

	commands := strings.Split(text, "\x03")
	last := len(commands) - 1

	if commands[last] != "" {
		m.faultf("a write ends inside a command: %q", text)
	}

	for _, command := range commands[:last] {
		if !known.MatchString(command) {
			m.faultf("unknown command %q", command)
		}
	}

	// Only the rest of a stroke may follow while the cutter is still moving.
	if m.status() != StateReady && !strings.HasPrefix(text, "D") {
		m.faultf("%q was sent while the status was %s", text, m.status())
	}

	m.canceled = false
	m.busyUntil = time.Now().Add(max(0, time.Until(m.busyUntil)) + m.Moving)
}

func (m *Machine) faultf(format string, args ...any) {
	m.Faults = append(m.Faults, fmt.Sprintf(format, args...))
}
