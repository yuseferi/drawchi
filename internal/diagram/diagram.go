// Package diagram turns simple structural descriptions into Excalidraw scenes and back.
// It is pure Go (no I/O) so the CLI, the MCP server and the Wasm engine can all use it.
//
// CONTRACT FILE: signatures and types here are shared by parallel lanes. The implementation
// lane may add unexported helpers and new files, but must not change these exported names,
// fields, JSON tags, or semantics without coordinating.
package diagram

import "errors"

// Spec describes a diagram structurally. JSON tags are the MCP tool input schema.
type Spec struct {
	Title     string  `json:"title,omitempty" jsonschema:"optional heading drawn above the diagram"`
	Direction string  `json:"direction,omitempty" jsonschema:"layout direction: LR (left to right, default) or TB (top to bottom)"`
	Nodes     []Node  `json:"nodes" jsonschema:"boxes in the diagram"`
	Edges     []Edge  `json:"edges,omitempty" jsonschema:"arrows between nodes"`
	Groups    []Group `json:"groups,omitempty" jsonschema:"optional labelled containers drawn around member nodes"`
}

type Node struct {
	ID    string `json:"id" jsonschema:"stable identifier used by edges and later updates, e.g. api"`
	Label string `json:"label" jsonschema:"text shown in the node; use \n for line breaks"`
	Shape string `json:"shape,omitempty" jsonschema:"rectangle (default), ellipse, diamond, or text (no border)"`
	Color string `json:"color,omitempty" jsonschema:"fill colour: blue, green, red, yellow, orange, violet, gray, or none (default)"`
	Group string `json:"group,omitempty" jsonschema:"id of the group this node belongs to"`
}

type Edge struct {
	From  string `json:"from" jsonschema:"source node id"`
	To    string `json:"to" jsonschema:"target node id"`
	Label string `json:"label,omitempty" jsonschema:"text on the arrow"`
	Style string `json:"style,omitempty" jsonschema:"solid (default), dashed, or dotted"`
	// Arrowheads: "end" (default), "both", or "none".
	Arrows string `json:"arrows,omitempty" jsonschema:"arrowheads: end (default), both, or none"`
}

type Group struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Build lays out spec (layered/hierarchical layout following Direction; groups drawn as
// labelled background rectangles around their members) and returns a complete .excalidraw
// document (type "excalidraw", version 2, source "drawvault"). Element ids are derived from
// node/edge ids so rebuilding the same spec is deterministic. Node text is bound to its shape
// (containerId), arrows are bound to shapes (startBinding/endBinding) so moving a box in
// Excalidraw keeps arrows attached. Each node element stores its spec id in
// customData.drawvaultId; each arrow stores customData.drawvaultEdge = "from->to".
func Build(spec Spec) ([]byte, error) { return build(spec) }

// Summary is a compact, model-friendly view of any Excalidraw scene (including ones drawn by
// hand, not only those made by Build).
type Summary struct {
	Title    string         `json:"title,omitempty"`
	Nodes    []SummaryNode  `json:"nodes"`
	Edges    []SummaryEdge  `json:"edges"`
	FreeText []string       `json:"freeText"` // text elements not bound to a shape or arrow
	Counts   map[string]int `json:"counts"`   // element type -> count (non-deleted)
}

type SummaryNode struct {
	ID    string `json:"id"`    // customData.drawvaultId if present, else the element id
	Label string `json:"label"` // bound text, "" if none
	Shape string `json:"shape"` // rectangle | ellipse | diamond | image | frame | other
	Color string `json:"color"` // nearest named colour of backgroundColor, or "none"
	Group string `json:"group,omitempty"`
}

type SummaryEdge struct {
	From  string `json:"from"` // node ids (as in SummaryNode.ID); "" if unbound
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
}

// Summarize parses an .excalidraw document (ignoring isDeleted elements).
func Summarize(scene []byte) (Summary, error) { return summarize(scene) }

// Markdown renders a Summary as short Markdown (title, node list, edge list, free text).
func (s Summary) Markdown() string { return s.markdown() }

// Mermaid renders a Summary as a Mermaid flowchart (graph LR) so models can reason about it.
func (s Summary) Mermaid() string { return s.mermaid() }

// Op is one edit for Apply. JSON tags are the MCP tool input schema.
type Op struct {
	// add_node, add_edge, remove_node, remove_edge, relabel, recolor, set_title
	Op    string `json:"op" jsonschema:"add_node, add_edge, remove_node, remove_edge, relabel, recolor, or set_title"`
	Node  *Node  `json:"node,omitempty" jsonschema:"for add_node"`
	Edge  *Edge  `json:"edge,omitempty" jsonschema:"for add_edge and remove_edge (from/to identify it)"`
	ID    string `json:"id,omitempty" jsonschema:"node id (SummaryNode.ID) for remove_node, relabel, recolor"`
	Label string `json:"label,omitempty" jsonschema:"new label for relabel, or title for set_title"`
	Color string `json:"color,omitempty" jsonschema:"new colour for recolor"`
}

// Apply edits an existing scene in place, preserving every element it doesn't touch
// (positions, styles, hand-drawn content). New nodes are placed next to the node they are
// first connected to (or to the right of the drawing's bounding box). remove_node also removes
// its bound text and any arrows bound to it. Unknown ids -> error wrapping ErrNotFound.
func Apply(scene []byte, ops []Op) ([]byte, error) { return apply(scene, ops) }

// Validate checks that scene is an .excalidraw document with an elements array.
func Validate(scene []byte) error { return validate(scene) }

var (
	ErrNotImplemented = errors.New("diagram: not implemented")
	ErrInvalidSpec    = errors.New("diagram: invalid spec")
	ErrNotFound       = errors.New("diagram: not found")
)
