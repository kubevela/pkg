// Merge a user's overrides into a Deployment's defaults, using the patch strategies in the patch's comments: here
// the container list is merged by name rather than replaced.
import "vela/cue"

parameter: image: string

merged: cue.#StrategyUnify & {
	$params: {
		value: {
			apiVersion: "apps/v1"
			kind:       "Deployment"
			metadata: name: "web"
			spec: template: spec: containers: [{name: "web", image: "nginx:1.27"}]
		}
		patch: {
			spec: template: spec: {
				// +patchKey=name
				containers: [{name: "web", image: parameter.image}]
			}
		}
	}
}

output: merged.$returns
