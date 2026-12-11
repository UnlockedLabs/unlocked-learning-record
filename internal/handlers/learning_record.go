package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/UnlockedLabs/unlocked-contracts/users"
	"github.com/UnlockedLabs/unlocked-learning-record/internal/models"
)

type learningRecordFacility struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// maxFacilityOtherRunes caps the free-text location. It prints as a single
// line on the transcript, and the column itself is unbounded text.
const maxFacilityOtherRunes = 120

/*
validateLocation normalizes and checks the achievement location on an
incoming entry or draft:

  - facility_id and facility_other are alternatives on the transcript, so only
    one may be set. This is checked here instead of trusting the client.
  - An unknown facility_id gets a 400 rather than a foreign key error, and so
    does an A location such as Central Office, which the picker leaves out.
  - facility_name is replaced with the name on record, so a client can't label
    a facility as something it isn't.
*/
func (srv *server) validateLocation(entry *models.LearningRecordEntry) error {
	// Whitespace-only text is the same as no text: the resident may have opened
	// the "Other" field and typed nothing meaningful into it yet.
	entry.FacilityOther = strings.TrimSpace(entry.FacilityOther)
	entry.FacilityName = ""
	if utf8.RuneCountInString(entry.FacilityOther) > maxFacilityOtherRunes {
		return newBadRequestServiceError(nil,
			fmt.Sprintf("location must be %d characters or fewer", maxFacilityOtherRunes))
	}
	if entry.FacilityID == nil {
		return nil
	}
	if entry.FacilityOther != "" {
		return newBadRequestServiceError(nil, "location must be either a facility or free text, not both")
	}
	facility, err := srv.db.GetLocationFacility(*entry.FacilityID)
	if err != nil {
		return newDatabaseServiceError(err)
	}
	if facility == nil {
		return newBadRequestServiceError(nil, "facility_id does not match a known facility")
	}
	if facility.LocationType != users.Institution {
		return newBadRequestServiceError(nil, "facility_id must be an institution")
	}
	entry.FacilityName = facility.Name
	return nil
}

// The main facilities routes are admin-only, so residents read the list
// through here, gated on the learning_record feature.
func (srv *server) handleIndexFacilities(w http.ResponseWriter, r *http.Request, log sLog) error {
	facilities, err := srv.db.GetInstitutionsOrdered()
	if err != nil {
		return newDatabaseServiceError(err)
	}
	results := make([]learningRecordFacility, 0, len(facilities))
	for _, f := range facilities {
		results = append(results, learningRecordFacility{ID: f.ID, Name: f.Name})
	}
	return writeJsonResponse(w, http.StatusOK, results)
}

func (srv *server) handleIndexEntries(w http.ResponseWriter, r *http.Request, log sLog) error {
	userID := claimsFrom(r).UserID
	entries, err := srv.db.GetEntries(userID)
	if err != nil {
		log.add("user_id", userID)
		return newDatabaseServiceError(err)
	}
	return writeJsonResponse(w, http.StatusOK, entries)
}

func (srv *server) handleCreateEntry(w http.ResponseWriter, r *http.Request, log sLog) error {
	var entry models.LearningRecordEntry
	if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
		return newJSONReqBodyServiceError(err)
	}
	entry.UserID = claimsFrom(r).UserID
	if err := srv.validateLocation(&entry); err != nil {
		log.add("user_id", entry.UserID)
		return err
	}
	if err := srv.db.CreateEntry(r.Context(), &entry); err != nil {
		log.add("user_id", entry.UserID)
		return newDatabaseServiceError(err)
	}
	return writeJsonResponse(w, http.StatusCreated, entry)
}

func (srv *server) handleUpdateEntry(w http.ResponseWriter, r *http.Request, log sLog) error {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return newInvalidIdServiceError(err, "entry ID")
	}
	var entry models.LearningRecordEntry
	if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
		return newJSONReqBodyServiceError(err)
	}
	entry.ID = uint(id)
	entry.UserID = claimsFrom(r).UserID
	if err := srv.validateLocation(&entry); err != nil {
		log.add("entry_id", id)
		log.add("user_id", entry.UserID)
		return err
	}
	if err := srv.db.UpdateEntry(r.Context(), &entry); err != nil {
		log.add("entry_id", id)
		log.add("user_id", entry.UserID)
		return newDatabaseServiceError(err)
	}
	return writeJsonResponse(w, http.StatusOK, entry)
}

func (srv *server) handleDeleteEntry(w http.ResponseWriter, r *http.Request, log sLog) error {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return newInvalidIdServiceError(err, "entry ID")
	}
	userID := claimsFrom(r).UserID
	if err := srv.db.DeleteEntry(r.Context(), uint(id), userID); err != nil {
		log.add("entry_id", id)
		log.add("user_id", userID)
		return newDatabaseServiceError(err)
	}
	return writeJsonResponse(w, http.StatusOK, "Entry deleted successfully")
}

func (srv *server) handleGetDraft(w http.ResponseWriter, r *http.Request, log sLog) error {
	userID := claimsFrom(r).UserID
	draft, err := srv.db.GetDraft(userID)
	if err != nil {
		log.add("user_id", userID)
		return newDatabaseServiceError(err)
	}
	return writeJsonResponse(w, http.StatusOK, draft)
}

func (srv *server) handleUpsertDraft(w http.ResponseWriter, r *http.Request, log sLog) error {
	var draft models.LearningRecordEntry
	if err := json.NewDecoder(r.Body).Decode(&draft); err != nil {
		return newJSONReqBodyServiceError(err)
	}
	draft.UserID = claimsFrom(r).UserID
	if err := srv.validateLocation(&draft); err != nil {
		log.add("user_id", draft.UserID)
		log.add("client_id", draft.ClientID)
		return err
	}
	if err := srv.db.UpsertDraft(r.Context(), &draft); err != nil {
		log.add("user_id", draft.UserID)
		log.add("client_id", draft.ClientID)
		return newDatabaseServiceError(err)
	}
	return writeJsonResponse(w, http.StatusOK, draft)
}

func (srv *server) handleDeleteDraft(w http.ResponseWriter, r *http.Request, log sLog) error {
	userID := claimsFrom(r).UserID
	clientID := r.URL.Query().Get("client_id")
	if clientID == "" {
		return newBadRequestServiceError(nil, "client_id query parameter is required")
	}
	if err := srv.db.DeleteDraft(r.Context(), userID, clientID); err != nil {
		log.add("user_id", userID)
		log.add("client_id", clientID)
		return newDatabaseServiceError(err)
	}
	return writeJsonResponse(w, http.StatusOK, "Draft deleted successfully")
}
