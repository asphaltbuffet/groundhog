// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"errors"
	"fmt"

	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/firmware"
	"github.com/asphaltbuffet/groundhog/internal/job"
)

// checkCutter returns an error if a cutter that gave this report may not run the job. What the user
// overrides is returned as warnings instead. Firmware that wasn't asked for isn't checked.
func checkCutter(report cutter.Report, record firmware.Record, j job.Job, opts runOptions) ([]string, error) {
	if err := checkStatus(report.Status); err != nil {
		return nil, err
	}

	warnings := []string{} // not nil, which would be null in JSON

	if f := report.Firmware; f != nil && !record.IsVerified(f.Value) {
		problem := fmt.Sprintf("the firmware %s isn't verified", newFact(f, "").text())
		if !opts.IgnoreFirmware {
			return nil, fmt.Errorf("%s; use --ignore-firmware-check to run the job anyway", problem)
		}

		warnings = append(warnings, problem)
	}

	if problem := checkTool(report.Tools, j.Tool()); problem != "" {
		if !opts.IgnoreTool {
			return nil, fmt.Errorf(
				"%s; reseat the tool, or use --ignore-tool-check if you are sure that it's the right one", problem,
			)
		}

		warnings = append(warnings, problem)
	}

	return warnings, nil
}

// checkStatus accepts only a cutter that is ready. It never waits for one to become ready.
func checkStatus(status *cutter.Reading) error {
	switch fact := newFact(status, notRead); fact.Value {
	case cutter.Ready:
		return nil
	case cutter.NoMedia:
		return errors.New("no mat is loaded; load it, then try again")
	case cutter.Paused:
		return errors.New("the cutter is paused; finish or cancel its job, then try again")
	case cutter.Busy:
		return errors.New("the cutter is busy; try again when it has finished")
	default:
		return fmt.Errorf("the cutter isn't ready; its status is %s", fact.text())
	}
}

// checkTool says what is wrong with the tool in the job's holder, or returns "". An engraver reports the
// same code as an AutoBlade, so a match doesn't prove that the tool is right.
func checkTool(tools []cutter.Reading, want job.Tool) string {
	var found *cutter.Reading
	if want.Holder <= len(tools) {
		found = &tools[want.Holder-1]
	}

	switch fact := newFact(found, notRead); {
	case found != nil && found.Value != cutter.Unknown && found.Raw == want.Code:
		return ""
	case fact.Value == cutter.Empty:
		return fmt.Sprintf("holder %d is empty, but the job needs a %s", want.Holder, want.Name)
	default:
		return fmt.Sprintf("holder %d reports %s, but the job needs a %s", want.Holder, fact.text(), want.Name)
	}
}
