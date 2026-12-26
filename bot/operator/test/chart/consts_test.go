package chart

// The words the chart's tests repeat: the verbs of a rule, the kind of a role, the Pod Security level a
// workspace namespace is held to, and the names of the two renderings the tests set against each other.
const (
	verbGet    = "get"
	verbList   = "list"
	verbWatch  = "watch"
	verbCreate = "create"
	verbUpdate = "update"
	verbDelete = "delete"

	kindRole = "Role"
	// definitionsResource is the resource of the kinds' definitions.
	definitionsResource = "customresourcedefinitions"

	resourcePods    = "pods"
	resourceSecrets = "secrets"

	podSecurityRestricted = "restricted"

	connectorOffFlag = "--set=connector.enabled=false"
	caseGaramOff     = "garam off"
	caseConnectorOff = "the connector off"
)
