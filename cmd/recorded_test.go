// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

// The files hold what 'groundhog status --verbose' printed with a real Cameo 4 Pro. The same
// replies must give the same output again.
func TestRecordedReplies(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("testdata/*/*.txt")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	received := regexp.MustCompile(`(?m)^  received  ((?:[0-9a-f]{2} )+) "`)

	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			t.Parallel()

			want, readErr := os.ReadFile(file)
			require.NoError(t, readErr)

			fake := &cuttertest.Fake{}

			for _, match := range received.FindAllStringSubmatch(string(want), -1) {
				reply, decodeErr := hex.DecodeString(strings.ReplaceAll(match[1], " ", ""))
				require.NoError(t, decodeErr)

				fake.Answers = append(fake.Answers, cuttertest.Reply(string(reply)))
			}

			got := run(t, hostWith(fake), "status --verbose")

			assert.Equal(t, 0, got.Code)
			assert.Equal(t, string(want), got.Stdout)
		})
	}
}
