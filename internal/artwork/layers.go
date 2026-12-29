// SPDX-License-Identifier: GPL-3.0-or-later

package artwork

import (
	"fmt"
	"slices"
	"strings"

	"github.com/xo/okage/roxmltree"
)

const (
	inkscapeSpace = "http://www.inkscape.org/namespaces/inkscape"
	givenID       = "groundhog-layer-" // begins the ids that groundhog gives
)

// nameLayers gives an id to every Inkscape layer that has none, because the library only tells groups apart
// by their ids. It returns the document to use.
func nameLayers(doc *roxmltree.Document, text string) (*roxmltree.Document, error) {
	var at []int // where each such layer's tag begins

	for node := range doc.RootElement().Descendants() {
		isGroup := node.IsElement() && node.TagName().Name() == "g"
		if isGroup && layerName(node) != "" && plainAttributes(node)["id"] == "" {
			at = append(at, node.Range().Start)
		}
	}

	if len(at) == 0 {
		return doc, nil
	}

	var (
		named strings.Builder
		done  int
	)

	for i, start := range at {
		// The id goes right after the tag's name, which ends at a space.
		end := start + strings.IndexAny(text[start:], " \t\r\n")
		named.WriteString(text[done:end])
		fmt.Fprintf(&named, ` id="%s%d"`, givenID, i)
		done = end
	}

	named.WriteString(text[done:])

	return parseText(named.String())
}

// layers returns the named groups of a file by their ids.
func layers(root roxmltree.Node) map[string]*Layer {
	byID := map[string]*Layer{}

	for node := range root.Descendants() {
		if !node.IsElement() || node.TagName().Name() != "g" {
			continue
		}

		id := plainAttributes(node)["id"]
		if id == "" {
			continue
		}

		if name := layerName(node); name != "" {
			byID[id] = &Layer{Name: name, Inkscape: true}
		} else {
			byID[id] = &Layer{Name: id, Inkscape: false}
		}
	}

	// Inkscape's names come first: a group's id that is also a layer's name doesn't name the group.
	var names []string

	for _, layer := range byID {
		if layer.Inkscape {
			names = append(names, layer.Name)
		}
	}

	for id, layer := range byID {
		if !layer.Inkscape && slices.Contains(names, layer.Name) {
			delete(byID, id)
		}
	}

	return byID
}

// layerName returns the name of an Inkscape layer, or "" for anything else.
func layerName(node roxmltree.Node) string {
	var name, mode string

	for a := range node.Attributes() {
		if space, _ := a.Namespace(); space == inkscapeSpace {
			switch a.Name() {
			case "label":
				name = a.Value()
			case "groupmode":
				mode = a.Value()
			}
		}
	}

	if mode != "layer" {
		return ""
	}

	return name
}
