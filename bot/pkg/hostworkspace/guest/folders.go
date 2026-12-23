package guest

// PrepareRequest is what the "prepare" command reads on its standard input: the folders of one
// workspace and of the login it runs on, each a path inside the sandbox prepare runs in. An empty
// path leaves that folder out. A Bot wrote or could have written in every one of them, so prepare
// runs in a sandbox that shows these folders alone, and follows no link in them.
type PrepareRequest struct {
	// Home is the workspace's HOME, and HomeFolders the folders below it that are to be real ones,
	// each after the one it lies in: the way to the engine folder's mount point.
	Home        string   `json:"home,omitempty"`
	HomeFolders []string `json:"homeFolders,omitempty"`
	// Engine is the workspace's engine folder, and Remove the patterns of filepath.Match of its
	// entries that configure the engine, which are taken out before each start.
	Engine string   `json:"engine,omitempty"`
	Remove []string `json:"remove,omitempty"`
	// Link is an entry of Engine made anew as a link to LinkTarget; with LinkTarget empty, an entry
	// of that name that is a link is taken out, and a file the workspace wrote itself stays.
	Link       string `json:"link,omitempty"`
	LinkTarget string `json:"linkTarget,omitempty"`
	// Login is the login folder of an engine account.
	Login *LoginFolder `json:"login,omitempty"`
	// Empty is a folder everything is taken out of.
	Empty string `json:"empty,omitempty"`
}

// LoginFolder is an engine account's login folder. It holds the engine's login file and the locks
// and temporary files the engine keeps beside it while it renews the login, and prepare removes
// everything else, so nothing a Bot put there is ever read as configuration.
type LoginFolder struct {
	Path string `json:"path"`
	// Folder is the folder below Path the login file is in, empty where it is Path itself. It is
	// made where it is missing or is no folder.
	Folder string `json:"folder,omitempty"`
	// File is the login file, relative to Path. One that is no regular file is removed.
	File string `json:"file"`
	// Unused is set where nothing runs on the login: then all but the login file is removed.
	Unused bool `json:"unused,omitempty"`
	// Keep are the patterns, relative to Path, of the engine's own files beside the login, which a
	// workspace that runs may be writing now. Of the regular files of these names maxKept are kept,
	// each of at most maxKeptSize bytes, so that they carry little from one Bot to the next.
	Keep []string `json:"keep,omitempty"`
	// LockFiles are the names, relative to Path, of the files the engine locks. One stays, emptied.
	LockFiles []string `json:"lockFiles,omitempty"`
	// Locks are the patterns, relative to Path, of the folders the engine makes as locks. One may be
	// held now, so it stays, emptied: the engine puts nothing in it. One dated further ahead of now
	// than an engine dates its own (datedAhead), which none would take for a lock left behind until
	// then, is dated an hour ago, so that the next engine takes it over.
	Locks []string `json:"locks,omitempty"`
}

// PrepareAnswer is what prepare writes on its standard output.
type PrepareAnswer struct {
	Login LoginFile `json:"login"`
	// Left are what could not be removed, each a path inside the sandbox. It keeps no workspace from
	// starting: every one of an account's would be stopped by what one Bot left.
	Left []string `json:"left,omitempty"`
}

// LoginFile is what tells one state of a login file from the next, read without opening it. A
// replaced file has another inode, and a file written in place another change time, which, unlike
// the modification time, no program sets.
type LoginFile struct {
	Present bool   `json:"present"`
	Inode   uint64 `json:"inode,omitempty"`
	Changed int64  `json:"changed,omitempty"`
	Size    int64  `json:"size,omitempty"`
}
