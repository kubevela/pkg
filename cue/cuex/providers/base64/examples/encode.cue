// Base64-encode a value in a component template, for a Secret's data field, which takes encoded strings.
import "vela/base64"

parameter: password: string

encoded: base64.#Encode & {$params: parameter.password}

output: {
	apiVersion: "v1"
	kind:       "Secret"
	metadata: name: "app-credentials"
	data: password: encoded.$returns
}
