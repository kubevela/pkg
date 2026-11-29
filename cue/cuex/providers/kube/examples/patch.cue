// Patch a Deployment's replica count in place with a merge patch, leaving the rest of it as it is.
import "vela/kube"

parameter: replicas: int

scale: kube.#Patch & {
	$params: {
		resource: {
			apiVersion: "apps/v1"
			kind:       "Deployment"
			metadata: {
				name:      "web"
				namespace: "default"
			}
		}
		patch: {
			type: "merge"
			data: spec: replicas: parameter.replicas
		}
	}
}
