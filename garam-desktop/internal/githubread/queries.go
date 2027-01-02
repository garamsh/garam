package githubread

// The fixed queries. A bot passes none of its own: it chooses among
// these and gives their variables alone.
const (
	who    = ` { __typename login }`
	paging = ` pageInfo { hasNextPage endCursor }`
	// written is what a text is judged and given by.
	written = ` author` + who + ` body lastEditedAt editor` + who +
		` userContentEdits(first: 30) { pageInfo { hasNextPage } nodes { editor` + who + ` } }`
	titled = ` number state updatedAt title author` + who + ` labels(first: 20) { nodes { name } }` +
		` timelineItems(itemTypes: [RENAMED_TITLE_EVENT], first: 30) { pageInfo { hasNextPage }` +
		` nodes { ... on RenamedTitleEvent { actor` + who + ` } } }`
	branches = ` isDraft baseRefName headRefName headRefOid isCrossRepository headRepository { databaseId }` +
		` changedFiles additions deletions`
	// home is read by every query, which names what it read from.
	home = ` repository(owner: $owner, name: $name) { databaseId`
	// person is who a commit says did it, by the account GitHub matched.
	person = ` { user` + who + ` }`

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
		paging + ` nodes {` + titled + ` } } } }`

	pullOverview  = inPull + titled + branches + written + once + closing
	issueOverview = inIssue + titled + written + once + closing
	pullComments  = inPull + ` list: comments(first: 50, after: $after) {` + paging +
		` nodes { createdAt` + written + ` } }` + closing
	issueComments = inIssue + ` list: comments(first: 50, after: $after) {` + paging +
		` nodes { createdAt` + written + ` } }` + closing
	pullReviews = inPull + ` list: reviews(first: 50, after: $after) {` + paging +
		` nodes { createdAt state` + written + ` } }` + closing
	pullThreads = inPull + branches + ` list: reviewThreads(first: 20, after: $after) {` + paging +
		` nodes { isResolved path line comments(first: 50) { pageInfo { hasNextPage }` +
		` nodes { createdAt` + written + ` } } } }` + closing
	pullCommits = inPull + branches + ` list: commits(first: 100, after: $after) { totalCount` + paging +
		` nodes { commit { oid message committedDate author` + person + ` committer` + person +
		` committedViaWeb signature { isValid wasSignedByGitHub } } } }` + closing
	historyQuery = `query($owner: String!, $name: String!, $oid: GitObjectID!, $after: String) {` +
		home + ` list: object(oid: $oid) { ... on Commit { history(first: 50, after: $after) {` + paging +
		` nodes { oid message committedDate author` + person + ` committer` + person +
		` signature { isValid wasSignedByGitHub } } } } } } }`
	pullFiles = inPull + branches + ` list: files(first: 100, after: $after) {` + paging +
		` nodes { path changeType additions deletions } }` + closing
	pullBranches = `query($owner: String!, $name: String!, $number: Int!) {` +
		home + ` pullRequest(number: $number) {` + branches + closing
)
