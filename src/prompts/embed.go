// Package assets holds the editable prompt files embedded in the application.
package assets

import "embed"

//go:embed general.json criteria.json
var Prompts embed.FS
