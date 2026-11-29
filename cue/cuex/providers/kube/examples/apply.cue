// Apply a ConfigMap to the cluster from a component template, outside the component's own outputs, for an object
// the component must make sure exists before its workload starts.
import "vela/kube"

apply: kube.#Apply & {
	$params: resource: {
		apiVersion: "v1"
		kind:       "ConfigMap"
		metadata: {
			name:      "web-settings"
			namespace: "default"
		}
		data: image: "nginx:1.27"
	}
}
