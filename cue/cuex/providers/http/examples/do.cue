// Send a request whose method comes from a parameter, and read the status code back.
import "vela/http"

parameter: {
	method: *"GET" | "POST"
	url:    string
}

call: http.#Do & {
	$params: {
		method: parameter.method
		url:    parameter.url
	}
}

output: {
	apiVersion: "v1"
	kind:       "ConfigMap"
	metadata: name: "last-call"
	data: status:   "\(call.$returns.statusCode)"
}
