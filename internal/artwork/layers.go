// SPDX-License-Identifier: GPL-3.0-or-later

package artwork

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/xo/okage/roxmltree"
)

const (
	inkscapeSpace = "http://www.inkscape.org/namespaces/inkscape"
	givenID       = "groundhog-layer-" // begins the ids that groundhog gives
)

// nameLayers gives an id to every Inkscape layer that has none, because the library only tells groups apart
// by their ids. It returns the document to use, and the ids that it gave.
func nameLayers(doc *roxmltree.Document, text string) (*roxmltree.Document, map[string]bool, error) {
	var at []idPlace

	if selectsByID(doc.RootElement()) {
		return doc, nil, nil
	}

	for node := range doc.RootElement().Descendants() {
		isGroup := node.IsElement() && node.TagName().Name() == "g"
		if isGroup && layerName(node) != "" && plainAttributes(node)["id"] == "" {
			at = append(at, placeForID(node))
		}
	}

	if len(at) == 0 {
		return doc, nil, nil
	}

	var (
		named   strings.Builder
		done, n int
		taken   = ids(doc.RootElement())
		given   = map[string]bool{}
	)

	for _, place := range at {
		for taken[givenID+strconv.Itoa(n)] {
			n++
		}

		pos, format := place.pos, "%s%d"
		if !place.empty {
			// The id goes right after the tag's name, which ends at a space.
			pos += strings.IndexAny(text[pos:], " \t\r\n")
			format = ` id="%s%d"`
		}

		named.WriteString(text[done:pos])
		fmt.Fprintf(&named, format, givenID, n)
		given[givenID+strconv.Itoa(n)] = true
		done = pos
		n++
	}

	named.WriteString(text[done:])

	doc, err := parseText(named.String())

	return doc, given, err
}

// selectsByID reports whether a style sheet could select an id that groundhog adds, which could change what
// is shown. It can with an attribute selector, with an escape that hides one, or by naming the id.
func selectsByID(root roxmltree.Node) bool {
	for style := range root.Descendants() {
		if !style.IsElement() || style.TagName().Name() != styleName {
			continue
		}

		var sheet strings.Builder

		for node := range style.Descendants() {
			if node.IsText() {
				text, _ := node.Text()
				sheet.WriteString(text)
			}
		}

		if strings.ContainsAny(sheet.String(), `[\`) || strings.Contains(sheet.String(), givenID) {
			return true
		}
	}

	return false
}

// ids returns the ids that the file has.
func ids(root roxmltree.Node) map[string]bool {
	taken := map[string]bool{}

	for node := range root.Descendants() {
		if node.IsElement() {
			taken[plainAttributes(node)["id"]] = true
		}
	}

	return taken
}

// idPlace is where in the text a group gets its id.
type idPlace struct {
	pos   int  // where the tag begins, or the empty value of its id
	empty bool // it has an id attribute, without a value
}

func placeForID(node roxmltree.Node) idPlace {
	for a := range node.Attributes() {
		if _, namespaced := a.Namespace(); !namespaced && a.Name() == "id" {
			return idPlace{pos: a.RangeValue().Start, empty: true}
		}
	}

	return idPlace{pos: node.Range().Start, empty: false}
}

// layers returns the named groups of a file by their ids. Those that groundhog gave are not the groups' own.
func layers(root roxmltree.Node, given map[string]bool) map[string]*Layer {
	byID := map[string]*Layer{}

	for node := range root.Descendants() {
		if !node.IsElement() || node.TagName().Name() != "g" {
			continue
		}

		id := plainAttributes(node)["id"]
		if id == "" {
			continue
		}

		own := id
		if given[id] {
			own = ""
		}

		if name := layerName(node); name != "" {
			byID[id] = &Layer{Name: name, Inkscape: true, ID: own}
		} else {
			byID[id] = &Layer{Name: id, Inkscape: false, ID: own}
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

// layerNames returns the names of all Inkscape layers, hidden ones too.
func layerNames(root roxmltree.Node) map[string]bool {
	names := map[string]bool{}

	for node := range root.Descendants() {
		if node.IsElement() && node.TagName().Name() == "g" {
			if name := layerName(node); name != "" {
				names[name] = true
			}
		}
	}

	return names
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
