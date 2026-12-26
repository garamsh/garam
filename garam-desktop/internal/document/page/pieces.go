package page

import (
	"strconv"
	"strings"

	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// A file is kept in pieces of cowork.PieceSize, each sealed under the
// file's own key and bound to its place (ADR-0387 decision 2), in
// "<page ID>.f<file ID>.<number>.cw".

// pieceName is the name of piece n of the file of the page.
func pieceName(pageID, fileID string, n int) string {
	return pageID + ".f" + fileID + "." + strconv.Itoa(n) + ext
}

// PieceOf reads the page and the file a piece's name says, and false
// for a name that is no piece's. "<id>.file.cw" is none: no number.
func PieceOf(name string) (pageID, fileID string, ok bool) {
	rest, ok := strings.CutSuffix(name, ext)
	if !ok {
		return "", "", false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 3 || !strings.HasPrefix(parts[1], "f") || len(parts[1]) == 1 {
		return "", "", false
	}
	if _, err := strconv.Atoi(parts[2]); err != nil {
		return "", "", false
	}
	return parts[0], parts[1][1:], true
}

func piece(pageID, fileID string, size int64, n int) cowork.Piece {
	return cowork.Piece{File: fileID, Size: size, Number: n, Object: pieceName(pageID, fileID, n)}
}

// PutPiece seals piece n of a file of size bytes and keeps it.
func (v *Vault) PutPiece(pageID, fileID string, key cowork.FileKey, size int64, n int, plain []byte) error {
	if err := v.Locked(); err != nil {
		return err
	}
	at := piece(pageID, fileID, size, n)
	sealed, err := cowork.SealPiece(key, at, plain)
	if err != nil {
		return err
	}
	if v.Fault != nil {
		if err := v.Fault("write", at.Object); err != nil {
			return err
		}
	}
	return v.write(at.Object, sealed)
}

// Piece opens piece n of a file: fs.ErrNotExist where it is not kept.
func (v *Vault) Piece(pageID, fileID string, key cowork.FileKey, size int64, n int) ([]byte, error) {
	at := piece(pageID, fileID, size, n)
	sealed, err := v.read(at.Object)
	if err != nil {
		return nil, err
	}
	return cowork.OpenPiece(key, at, sealed)
}

// RemovePieces deletes the pieces of one file.
func (v *Vault) RemovePieces(pageID, fileID string) error {
	names, err := v.names()
	if err != nil {
		return err
	}
	for _, name := range names {
		if p, f, ok := PieceOf(name); ok && p == pageID && f == fileID {
			if err := v.removeFile(name); err != nil {
				return errorx.Wrap(err, "remove the pieces of a file")
			}
		}
	}
	return nil
}

// Pieces are the files that have pieces on the disk, by page ID.
func (v *Vault) Pieces() (map[string]map[string]bool, error) {
	names, err := v.names()
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]bool{}
	for _, name := range names {
		pageID, fileID, ok := PieceOf(name)
		if !ok {
			continue
		}
		if out[pageID] == nil {
			out[pageID] = map[string]bool{}
		}
		out[pageID][fileID] = true
	}
	return out, nil
}
