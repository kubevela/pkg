// Check an artifact exists before using it, reading only the status code and headers.
import "vela/http"

parameter: artifact: string

exists: http.#Head & {
	$params: url: parameter.artifact
}

output: {
	apiVersion: "v1"
	kind:       "ConfigMap"
	metadata: name: "artifact"
	data: {
		found: "\(exists.$returns.statusCode == 200)"
		if exists.$returns.header["Content-Length"] != _|_ {
			size: exists.$returns.header["Content-Length"][0]
		}
	}
}
