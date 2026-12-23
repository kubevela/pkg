// Read a ConfigMap from the cluster while rendering a component, and use one of its values in the workload.
import "vela/kube"

parameter: settings: string

settings: kube.#Get & {
	$params: resource: {
		apiVersion: "v1"
		kind:       "ConfigMap"
		metadata: {
			name:      parameter.settings
			namespace: "default"
		}
	}
}

output: {
	apiVersion: "apps/v1"
	kind:       "Deployment"
	metadata: name: "web"
	spec: template: spec: containers: [{
		name:  "web"
		image: settings.$returns.data.image
	}]
}
