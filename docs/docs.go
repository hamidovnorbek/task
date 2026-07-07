// Package docs embeds the OpenAPI specification so the binary can serve it
// without shipping the file separately.
package docs

import _ "embed"

//go:embed openapi.yaml
var OpenAPISpec []byte
