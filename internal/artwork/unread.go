// SPDX-License-Identifier: GPL-3.0-or-later

package artwork

import (
	"regexp"
	"strings"

	"github.com/xo/okage/roxmltree"
)

// The library leaves out some things, or draws them in the wrong place, without saying so. They are
// looked for in the XML instead. It only knows what hides an element from its own attributes, so such a
// thing that a style sheet hides is still reported.

var (
	// transformRule is CSS that moves things. The library only reads the transform attribute.
	transformRule = regexp.MustCompile(`(?:^|[;{}\s])(?:transform|translate|rotate|scale)\s*:\s*([^;}]*)`)
	// shapeClipRule is CSS that clips to something other than a clipPath, which the library ignores.
	shapeClipRule = regexp.MustCompile(`(?:^|[;{}\s])clip-path\s*:\s*([^;}]*)`)
	hiddenRule    = regexp.MustCompile(`(?:^|;)\s*display\s*:\s*none`)
)

// unread looks through an element for what the library would get wrong.
func (r *reader) unread(node roxmltree.Node) {
	if !node.IsElement() {
		return
	}

	attributes := map[string]string{}

	for a := range node.Attributes() {
		if _, namespaced := a.Namespace(); !namespaced {
			attributes[a.Name()] = a.Value()
		}
	}

	style := attributes["style"]
	// The library ignores what asks for an extension, as some programs do for their own data.
	_, extension := attributes["requiredExtensions"]
	_, feature := attributes["requiredFeatures"]

	if attributes["display"] == "none" || hiddenRule.MatchString(style) || extension || feature {
		return
	}

	name := node.TagName().Name()
	switch name {
	// What is only defined here is drawn where it is used, if it is.
	case "defs", "clipPath", "mask", "marker", "pattern":
		return
	case "flowRoot", "foreignObject":
		if hasContent(node, name) {
			r.texts = append(r.texts, attributes["id"])
		}

		return
	case "style":
		for child := range node.Children() {
			if sheet, ok := child.Text(); ok {
				r.css(sheet, attributes["id"])
			}
		}
	}

	r.css(style, attributes["id"])

	for child := range node.Children() {
		r.unread(child)
	}
}

// css notes what CSS asks for that the library doesn't do.
func (r *reader) css(text, id string) {
	asks := func(rule *regexp.Regexp, but string) bool {
		for _, match := range rule.FindAllStringSubmatch(text, -1) {
			if value := strings.TrimSpace(match[1]); value != "none" && !strings.HasPrefix(value, but) {
				return true
			}
		}

		return false
	}

	if asks(transformRule, "none") {
		r.transforms = append(r.transforms, id)
	}

	if asks(shapeClipRule, "url(") {
		r.clips = append(r.clips, id)
	}
}

// hasContent reports whether there is anything to see in flowed text or in a foreign object. Editors
// leave empty flowed text behind, and the region that text flows into isn't drawn.
func hasContent(node roxmltree.Node, name string) bool {
	for child := range node.Descendants() {
		if child == node {
			continue
		}

		if child.IsElement() && name == "foreignObject" {
			return true
		}

		if text, ok := child.Text(); ok && child.IsText() && strings.TrimSpace(text) != "" {
			return true
		}
	}

	return false
}
