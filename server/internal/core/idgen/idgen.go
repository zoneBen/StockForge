// Package idgen wraps a Snowflake node for application-generated BIGINT ids.
package idgen

import (
	"fmt"
	"strconv"

	"github.com/bwmarrin/snowflake"
)

// Generator produces monotonically increasing Snowflake ids.
type Generator struct {
	node *snowflake.Node
}

// New creates a generator for the given node id (0-1023).
func New(node int64) (*Generator, error) {
	n, err := snowflake.NewNode(node)
	if err != nil {
		return nil, fmt.Errorf("create snowflake node: %w", err)
	}
	return &Generator{node: n}, nil
}

// MustNew panics if the node id is invalid (startup-only helper).
func MustNew(node int64) *Generator {
	g, err := New(node)
	if err != nil {
		panic(err)
	}
	return g
}

// Next returns the next id.
func (g *Generator) Next() int64 { return int64(g.node.Generate()) }

// NextString returns the next id as a decimal string (API boundary form).
func (g *Generator) NextString() string { return strconv.FormatInt(g.Next(), 10) }
