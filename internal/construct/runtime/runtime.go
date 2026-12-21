package runtime

import _ "embed"

//go:embed runtime.js
var RuntimeJS string

//go:embed next_shims.js
var NextShimsJS string

//go:embed react_compat.js
var ReactCompatJS string

//go:embed jsx_runtime.js
var JSXRuntimeJS string

//go:embed next_server.js
var NextServerJS string

//go:embed rsc_server.js
var RSCServerJS string
