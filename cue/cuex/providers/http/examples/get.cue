// Read a JSON document while rendering a component, and use one of its values in the workload.
import (
	"encoding/json"
	"vela/http"
)

release: http.#Get & {
	$params: {
		url: "https://releases.example.com/web/latest.json"
		request: header: Accept: "application/json"
	}
}

output: {
	apiVersion: "apps/v1"
	kind:       "Deployment"
	metadata: name: "web"
	spec: template: spec: containers: [{
		name:  "web"
		image: json.Unmarshal(release.$returns.body).image
	}]
}
