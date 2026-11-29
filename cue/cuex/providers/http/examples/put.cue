// Replace a record in an external service with the component's current settings.
import (
	"encoding/json"
	"vela/http"
)

parameter: replicas: int

record: http.#Put & {
	$params: {
		url: "https://inventory.example.com/api/services/\(context.name)"
		request: {
			header: "Content-Type": "application/json"
			body: json.Marshal({replicas: parameter.replicas})
		}
	}
}
