// Register the component with an external inventory when it renders.
import (
	"encoding/json"
	"vela/http"
)

parameter: owner: string

register: http.#Post & {
	$params: {
		url: "https://inventory.example.com/api/services"
		request: {
			header: "Content-Type": "application/json"
			body: json.Marshal({name: context.name, owner: parameter.owner})
		}
	}
}
