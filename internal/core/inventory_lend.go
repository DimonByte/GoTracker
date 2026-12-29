package core

import (
	"database/sql"
	"errors"
)

// Copies can be checked out: who has it, since when, and when it is due back.
// The name is personal, so the vault encrypts it like a copy's place and notes.

// LentOut reports whether the copy is with somebody.
func (it *InventoryItem) LentOut() bool { return it.LentTo != "" }

// Overdue reports whether it should have been back before today.
func (it *InventoryItem) Overdue() bool {
	return it.LentTo != "" && it.DueAt != "" && it.DueAt < Today()
}

// InventoryByID returns one of the user's copies.
func (s *Store) InventoryByID(userID, id int64) (*InventoryItem, error) {
	it, err := scanInv(s.DB.QueryRow(`SELECT `+invCols+` FROM inventory i WHERE i.id=? AND i.user_id=?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	it.Photos = s.Attachments(userID, it.EntryID, it.ID)
	return it, nil
}

// PutBackInventory undoes a change to a copy: it gets its old details again,
// or, if it was removed, comes back under its old number with its photos.
func (s *Store) PutBackInventory(it *InventoryItem) error {
	if _, err := s.InventoryByID(it.UserID, it.ID); err == nil {
		return s.SaveInventory(it)
	}
	old, back := it.ID, *it
	back.ID = 0
	if err := s.SaveInventory(&back); err != nil {
		return err
	}
	// removed rows leave their number free
	if _, err := s.DB.Exec(`UPDATE inventory SET id=?, created_at=? WHERE id=? AND user_id=?`, old, it.CreatedAt, back.ID, it.UserID); err != nil {
		old = back.ID // the number was taken again: the new one stays
	}
	for _, p := range it.Photos {
		p.InventoryID = old
		if err := s.AddAttachment(&p); err != nil {
			return err
		}
	}
	return nil
}
