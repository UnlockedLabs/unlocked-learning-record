package database

import (
	"github.com/UnlockedLabs/unlocked-contracts/users"
	"github.com/UnlockedLabs/unlocked-learning-record/internal/models"
)

// Learning Record's reads of core's facilities table, for the
// achievement-location picker and to check an entry's facility_id. Its one
// write to a core table, the user_account_history row an entry delete adds,
// is in DeleteEntry, in the delete's transaction.

/*
GetLocationFacility resolves a facility id used as an achievement location,
returning the facility, or nil if there is none. The lookup is unscoped on
purpose: an achievement can point at a facility that has since been
soft-deleted, and the foreign key still holds, so rejecting those would block
edits to older records.
*/
func (db *DB) GetLocationFacility(id uint) (*models.Facility, error) {
	var facilities []models.Facility
	if err := db.Unscoped().Where("id = ?", id).Limit(1).Find(&facilities).Error; err != nil {
		return nil, newGetRecordsDBError(err, "facilities")
	}
	if len(facilities) == 0 {
		return nil, nil
	}
	return &facilities[0], nil
}

// GetInstitutionsOrdered is every facility Learning Record's location picker
// offers, alphabetical: institutions only, as no resident learns at an A
// location such as Central Office. GORM's default scope excludes a
// soft-deleted one.
func (db *DB) GetInstitutionsOrdered() ([]models.Facility, error) {
	var facilities []models.Facility
	if err := db.Where("location_type = ?", users.Institution).Order("name").Find(&facilities).Error; err != nil {
		return nil, newGetRecordsDBError(err, "facilities")
	}
	return facilities, nil
}
