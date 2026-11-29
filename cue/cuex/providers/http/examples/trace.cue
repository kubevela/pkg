// Send a TRACE to see the request as the server received it, after any proxies in between.
import "vela/http"

echo: http.#TRACE & {
	$params: url: "https://inventory.example.com/"
}

output: {
	apiVersion: "v1"
	kind:       "ConfigMap"
	metadata: name: "trace"
	data: received: echo.$returns.body
}
