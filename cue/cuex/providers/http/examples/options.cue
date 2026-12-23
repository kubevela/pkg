// Ask a server which methods an endpoint allows.
import "vela/http"

allowed: http.#OPTIONS & {
	$params: url: "https://inventory.example.com/api/services"
}

output: {
	apiVersion: "v1"
	kind:       "ConfigMap"
	metadata: name: "inventory-methods"
	if allowed.$returns.header.Allow != _|_ {
		data: allow: allowed.$returns.header.Allow[0]
	}
}
