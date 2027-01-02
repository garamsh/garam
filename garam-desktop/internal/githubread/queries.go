package githubread

// The fixed queries. A bot passes none of its own: it chooses among
// these and gives their variables alone.
const (
	// who is of an actor, whose number tells one app from another.
	who    = ` { __typename login ... on Bot { databaseId } }`
	paging = ` pageInfo { hasNextPage endCursor }`
	// written is what a text is judged and given by.
	written = ` author` + who + ` body lastEditedAt editor` + who +
		` userContentEdits(first: 30) { pageInfo { hasNextPage } nodes { editor` + who + ` } }`
	titled = ` number state updatedAt title author` + who + ` labels(first: 20) { totalCount nodes { name } }` +
		` timelineItems(itemTypes: [RENAMED_TITLE_EVENT], first: 30) { pageInfo { hasNextPage }` +
		` nodes { ... on RenamedTitleEvent { actor` + who + ` } } }`
	// moved says an issue came from another repository, with its text.
	moved    = ` moved: timelineItems(itemTypes: [TRANSFERRED_EVENT], first: 1) { nodes { __typename } }`
	branches = ` author` + who + ` isDraft baseRefName headRefName headRefOid isCrossRepository headRepository { databaseId }` +
		` changedFiles additions deletions`
	// home is read by every query, which names what it read from.
	home = ` repository(owner: $owner, name: $name) { databaseId nameWithOwner`
	// person is who a commit says did it, by the account GitHub matched.
	person = ` { user { __typename login } }`
	// messaged is what a commit's message is judged and given by.
	messaged = ` oid message committedDate parents(first: 1) { totalCount }` +
		` authors(first: 20) { pageInfo { hasNextPage } nodes` + person + ` }` +
		` committer` + person + ` signature { isValid wasSignedByGitHub }`
	entries = ` entries { name mode size }`

	inPull = `query($owner: String!, $name: String!, $number: Int!, $after: String) {` +
		home + ` pullRequest(number: $number) {`
	inIssue = `query($owner: String!, $name: String!, $number: Int!, $after: String) {` +
		home + ` issue(number: $number) {`
	closing = ` } } }`
	// Each query of one takes $after, which GitHub refuses unused.
	once = ` once: comments(first: 1, after: $after) { totalCount }`

	listPulls = `query($owner: String!, $name: String!, $after: String, $states: [PullRequestState!]) {` +
		home +
		` list: pullRequests(first: 30, after: $after, states: $states, orderBy: {field: UPDATED_AT, direction: DESC}) {` +
		paging + ` nodes {` + titled + branches + ` } } } }`
	listIssues = `query($owner: String!, $name: String!, $after: String, $states: [IssueState!]) {` +
		home +
		` list: issues(first: 30, after: $after, states: $states, orderBy: {field: UPDATED_AT, direction: DESC}) {` +
		paging + ` nodes {` + titled + moved + ` } } } }`

	pullOverview  = inPull + titled + branches + written + once + closing
	issueOverview = inIssue + titled + moved + written + once + closing
	pullComments  = inPull + ` list: comments(first: 50, after: $after) {` + paging +
		` nodes { createdAt` + written + ` } }` + closing
	issueComments = inIssue + moved + ` list: comments(first: 50, after: $after) {` + paging +
		` nodes { createdAt` + written + ` } }` + closing
	pullReviews = inPull + ` list: reviews(first: 50, after: $after) {` + paging +
		` nodes { createdAt state` + written + ` } }` + closing
	pullThreads = inPull + branches + ` list: reviewThreads(first: 20, after: $after) {` + paging +
		` nodes { isResolved path line comments(first: 50) { totalCount pageInfo { hasNextPage }` +
		` nodes { createdAt state` + written + ` } } } }` + closing
	pullCommits = inPull + branches + ` list: commits(first: 100, after: $after) { totalCount` + paging +
		` nodes { commit {` + messaged + ` } } }` + closing
	historyQuery = `query($owner: String!, $name: String!, $oid: GitObjectID!, $after: String) {` +
		home + ` list: object(oid: $oid) { ... on Commit { history(first: 50, after: $after) {` + paging +
		` nodes {` + messaged + ` } } } } } }`
	// A folder and a file are asked for by their tree, which alone says
	// a link and a submodule from a file.
	rootQuery = `query($owner: String!, $name: String!, $oid: GitObjectID!) {` +
		home + ` list: object(oid: $oid) { ... on Commit { tree {` + entries + ` } } } } }`
	pathQuery = `query($owner: String!, $name: String!, $oid: GitObjectID!, $path: String!) {` +
		home + ` list: object(oid: $oid) { ... on Commit { file(path: $path) {` +
		` mode size object { ... on Tree {` + entries + ` } } } } } } }`
	pullFiles = inPull + branches + ` list: files(first: 100, after: $after) {` + paging +
		` nodes { path changeType additions deletions } }` + closing
	// opened is what a branch is judged by: the pull requests from it.
	opened = ` associatedPullRequests(first: 100) {` + paging + ` nodes { author` + who +
		` isCrossRepository headRepository { databaseId } } }`
	branchQuery = `query($owner: String!, $name: String!, $ref: String!) {` +
		home + ` list: ref(qualifiedName: $ref) {` + opened + ` } } }`
	branchesQuery = `query($owner: String!, $name: String!, $after: String) {` +
		home + ` list: refs(refPrefix: "refs/heads/", first: 100, after: $after) {` + paging +
		` nodes { name target { oid }` + opened + ` } } } }`
	pullBranches = `query($owner: String!, $name: String!, $number: Int!) {` +
		home + ` pullRequest(number: $number) {` + branches + closing
)
