// List the Secrets carrying a label in one namespace, to mount each into the workload.
import "vela/kube"

secrets: kube.#List & {
	$params: {
		resource: {
			apiVersion: "v1"
			kind:       "Secret"
		}
		filter: {
			namespace: "default"
			matchingLabels: "app.oam.dev/mount": "true"
		}
	}
}

output: {
	apiVersion: "apps/v1"
	kind:       "Deployment"
	metadata: name: "web"
	spec: template: spec: volumes: [for s in secrets.$returns.items {
		name: s.metadata.name
		secret: secretName: s.metadata.name
	}]
}
