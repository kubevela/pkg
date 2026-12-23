// Remove a record from an external service, sending a token from a parameter.
import "vela/http"

parameter: token: string

remove: http.#Delete & {
	$params: {
		url: "https://inventory.example.com/api/services/\(context.name)"
		request: header: Authorization: "Bearer \(parameter.token)"
	}
}

// The call's result: the status code the service answered with.
output: {
	apiVersion: "v1"
	kind:       "ConfigMap"
	metadata: name: "\(context.name)-inventory"
	data: status:   "\(remove.$returns.statusCode)"
}
