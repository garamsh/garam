package kube_test

// verbList is a verb of a rule.
const verbList = "list"

// verbGet is a verb of a rule.
const verbGet = "get"

// verbWatch is a verb of a rule.
const verbWatch = "watch"

// modelProviders is the plural of the ModelProvider resource.
const modelProviders = "modelproviders"

// apiKeyKey is the key a model provider's Secret keeps its API key under.
const apiKeyKey = "api-key"

// keyField is the field of a model provider's secretRef that names the key.
const keyField = "key"

// nameField is the field of a model provider's secretRef that names the Secret.
const nameField = "name"

// secretRefKey is the field of a model provider's spec that names the Secret its key is read from.
const secretRefKey = "secretRef"

// workspaceKind is the kind of a Workspace.
const workspaceKind = "Workspace"
