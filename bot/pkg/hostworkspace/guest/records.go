package guest

// SetAsideRequest is what the "set-aside" command reads: an engine account's folder that was the
// engine's whole folder before, and is to hold its login alone.
type SetAsideRequest struct {
	// Path is the folder both others are in, a path inside the sandbox. Folder is the account's
	// folder and Aside the one everything but the login goes to, each a name in Path.
	Path   string `json:"path"`
	Folder string `json:"folder"`
	Aside  string `json:"aside"`
	// File is the login file, a name in Folder. One that is no regular file is set aside too.
	File string `json:"file"`
}

// The kinds of run records an engine keeps in its folder, by where it keeps them.
const (
	// RecordsByFolder: a folder below projects/ for each working folder, named after it, as Claude
	// Code keeps them.
	RecordsByFolder = "folder"
	// RecordsByFile: a file below sessions/ for each run, whose first line says the working folder,
	// as Codex keeps them.
	RecordsByFile = "file"
)

// RecordsRequest is what the "records" command reads: an engine's folder and how it keeps its runs'
// records.
type RecordsRequest struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	// Root is the working folder whose runs are asked for, with every folder below it: no other
	// record is answered, since the others are the person's own.
	Root string `json:"root"`
}

// RecordsAnswer is what records writes: the runs' records of the folder below the request's Root.
type RecordsAnswer struct {
	Records []Record `json:"records"`
	// Unread is how many files and folders of the records could not be read, and so whose are not told.
	Unread int `json:"unread,omitempty"`
}

// Record is one record an engine kept.
type Record struct {
	// Path is the folder or the file of the record, relative to the engine's folder.
	Path string `json:"path"`
	// Workdir is the working folder of the run, as the engine wrote it: for RecordsByFolder its name
	// in the engine's own spelling, which FolderName answers for a path.
	Workdir string `json:"workdir"`
	// Notes is set where the folder also holds the engine's own notes on the working folder, which
	// are never copied: more than one Bot may have written them.
	Notes bool `json:"notes,omitempty"`
}

// notesFolder is the folder of a record's folder that holds the engine's own notes.
const notesFolder = "memory"

// CopyRequest is what the "copy-records" command reads: the records of the folder From to put at the
// same place in the folder To. A file To has already is left as it is. Kind and Root are those of the
// RecordsRequest that answered Paths; a path that is none of its records is refused.
type CopyRequest struct {
	From  string   `json:"from"`
	Kind  string   `json:"kind"`
	Root  string   `json:"root"`
	To    string   `json:"to"`
	Paths []string `json:"paths"`
}

// CopyAnswer is what copy-records writes: how many files it put in the folder.
type CopyAnswer struct {
	Files int `json:"files"`
	// Unread is how many files and folders of the records could not be read. The others are put.
	Unread int `json:"unread,omitempty"`
}

// FolderName is the name Claude Code gives the folder of a working folder's records: the path with
// every character that is no letter or digit made "-". Two paths may have one name.
func FolderName(path string) string {
	name := []byte(path)
	for i, c := range name {
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			name[i] = '-'
		}
	}

	return string(name)
}
