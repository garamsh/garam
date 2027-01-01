package account

// The actions a delegated token of a registered bot is asked for, one
// set for each route it calls (garam-server ADR-0374 decision 8). A
// route refuses a token whose scope lacks the action it needs, so a
// call asks for that action alone.
const (
	// actionMessageSend is the registered bot's mail, its presence and
	// the record of who opened it.
	actionMessageSend = "iam:message.send"
	// actionDocumentRead and actionDocumentWrite are Cowork's reads and
	// writes, the bot's memory among them.
	actionDocumentRead  = "iam:document.read"
	actionDocumentWrite = "iam:document.write"
	// actionDocumentComment is a comment on a page and the resolving of a
	// conversation, which a bot that may not write the page may do.
	actionDocumentComment = "iam:document.comment"
	// actionTaskRead and actionTaskWrite are the task routes' reads and
	// writes (ADR-0475 decision 24); a comment and an answer need the
	// read alone.
	actionTaskRead  = "iam:task.read"
	actionTaskWrite = "iam:task.write"
	// actionProductRead, actionProductWork and actionProductOrder are
	// the product board's reads, the work on its items, and the orders.
	actionProductRead  = "iam:product.read"
	actionProductWork  = "iam:product.work"
	actionProductOrder = "iam:product.order"
	// actionProductManage is asked for beside actionProductWork only
	// where garam refused the work for want of it: a bot an
	// organization's policy lets manage works items it is no party of.
	actionProductManage = "iam:product.manage"
	// actionSecretUse is a connection's token: no action names a
	// connection, so it is the action for a bot using a secret.
	actionSecretUse = "iam:bot.secret-use"
	// actionToolCall is a tool of an organization's connection, listed
	// and called.
	actionToolCall = "iam:bot.tool-call"
)
