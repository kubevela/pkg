// List the Secrets carrying a label in one namespace, and mount each into the workload's container.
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
	spec: template: spec: {
		// Volume names must be DNS labels, which a Secret's name needn't be, so each is numbered.
		volumes: [for i, s in secrets.$returns.items {
			name: "secret-\(i)"
			secret: secretName: s.metadata.name
		}]
		containers: [{
			name:  "web"
			image: "nginx:1.27"
			volumeMounts: [for i, s in secrets.$returns.items {
				name:      "secret-\(i)"
				mountPath: "/etc/secrets/\(s.metadata.name)"
				readOnly:  true
			}]
		}]
	}
}
