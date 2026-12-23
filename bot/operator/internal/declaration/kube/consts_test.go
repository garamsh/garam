package kube_test

// verbList is a verb of a rule.
const verbList = "list"

// verbGet is a verb of a rule.
const verbGet = "get"

// verbWatch is a verb of a rule.
const verbWatch = "watch"

// egressRoutes is the plural of the EgressRoute resource.
const egressRoutes = "egressroutes"

// llmKey is the field of a route's spec that describes its model API.
const llmKey = "llm"

// apiKeyKey is the key a route's Secret keeps its API key under.
const apiKeyKey = "api-key"

// keyField is the field of a route's secretRef that names the key.
const keyField = "key"

// nameField is the field of a route's secretRef that names the Secret.
const nameField = "name"

// secretRefKey is the field of a route's spec that names the Secret its key is read from.
const secretRefKey = "secretRef"
