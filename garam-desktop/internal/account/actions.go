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
	// actionProductRead, actionProductWork and actionProductOrder are
	// the product board's reads, the work on its items, and the orders.
	actionProductRead  = "iam:product.read"
	actionProductWork  = "iam:product.work"
	actionProductOrder = "iam:product.order"
	// actionSecretUse is a connection's token: no action names a
	// connection, so it is the action for a bot using a secret.
	actionSecretUse = "iam:bot.secret-use"
)
