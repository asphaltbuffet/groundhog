// SPDX-License-Identifier: GPL-3.0-or-later

package artwork_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/artwork"
)

func TestReadSVGRoundsScaledPointsOnce(t *testing.T) {
	t.Parallel()

	const doc = `<svg xmlns="http://www.w3.org/2000/svg" width="100mm" height="100mm" viewBox="0 0 100 100">` +
		`<path d="M10.0004 20 h147.4" fill="none" stroke="red"/></svg>`

	art, err := artwork.ReadSVG([]byte(doc), 2)
	require.NoError(t, err)
	require.Len(t, art.Shapes, 1)

	outline := art.Shapes[0].Outline
	require.Len(t, outline, 2)
	assert.InDelta(t, 10.0, outline[0].X, 1e-9)
	assert.InDelta(t, 304.8, outline[1].X, 1e-9)
}
