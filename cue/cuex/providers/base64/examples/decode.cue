// Decode a base64 string passed in as a parameter, to use its plain text in a ConfigMap.
import "vela/base64"

parameter: encodedGreeting: string

decoded: base64.#Decode & {$params: parameter.encodedGreeting}

output: {
	apiVersion: "v1"
	kind:       "ConfigMap"
	metadata: name: "greeting"
	data: greeting: decoded.$returns
}
