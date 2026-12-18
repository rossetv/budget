//go:build tools

// Package tools keeps the pinned dependencies in go.mod until a package imports each of them.
package tools

import (
	_ "github.com/golang-jwt/jwt/v5"
	_ "github.com/modelcontextprotocol/go-sdk/mcp"
	_ "modernc.org/sqlite"
)
