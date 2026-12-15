// Package openapi embeds the public API contract (openapi.yaml), served at /openapi.yaml.
// The YAML file is the source of truth for API consumers; update it with every
// change to request or response shapes.
package openapi

import _ "embed"

// Spec is the OpenAPI 3.1 document.
//
//go:embed openapi.yaml
var Spec []byte
