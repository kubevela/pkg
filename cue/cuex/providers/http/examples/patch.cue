// Change one field of a record in an external service, leaving the rest as they are.
import (
	"encoding/json"
	"vela/http"
)

parameter: owner: string

owner: http.#Patch & {
	$params: {
		url: "https://inventory.example.com/api/services/\(context.name)"
		request: {
			header: "Content-Type": "application/merge-patch+json"
			body: json.Marshal({owner: parameter.owner})
		}
	}
}

// The call's result: the status code the service answered with.
output: {
	apiVersion: "v1"
	kind:       "ConfigMap"
	metadata: name: "\(context.name)-inventory"
	data: status:   "\(owner.$returns.statusCode)"
}
