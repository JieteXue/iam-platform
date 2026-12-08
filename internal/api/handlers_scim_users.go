package api

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/scim"
)

// --- users ------------------------------------------------------------------

func (s *Server) scimListUsers(w http.ResponseWriter, r *http.Request) {
	req, err := scimListRequest(r)
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	resp, err := s.scimService().ListUsers(r.Context(), req)
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	writeSCIM(w, http.StatusOK, resp)
}

func (s *Server) scimCreateUser(w http.ResponseWriter, r *http.Request) {
	var body scim.User
	if !decodeSCIM(w, r, &body) {
		return
	}
	out, err := s.scimService().CreateUser(r.Context(), body)
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	w.Header().Set("Location", scim.BasePath+"/Users/"+out.ID)
	writeSCIM(w, http.StatusCreated, out)
}

func (s *Server) scimGetUser(w http.ResponseWriter, r *http.Request) {
	out, err := s.scimService().GetUser(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	writeSCIM(w, http.StatusOK, out)
}

func (s *Server) scimPatchUser(w http.ResponseWriter, r *http.Request) {
	var body scim.PatchRequest
	if !decodeSCIM(w, r, &body) {
		return
	}
	out, err := s.scimService().PatchUser(r.Context(), chi.URLParam(r, "id"), body)
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	writeSCIM(w, http.StatusOK, out)
}

func (s *Server) scimDeleteUser(w http.ResponseWriter, r *http.Request) {
	if err := s.scimService().DeleteUser(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeSCIMError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListUsers resolves the equality filter by scanning candidate pages (the SQL
// layer only offers substring search) and then applies the window.
func (a *scimStore) ListUsers(ctx context.Context, f *scim.Filter, limit, offset int) ([]scim.UserRecord, int, error) {
	if f == nil {
		if limit <= 0 {
			users, total, err := a.st.ListUsers(ctx, "", "", 1, 0)
			if err != nil {
				return nil, 0, asSCIMError(err)
			}
			_ = users
			return nil, total, nil
		}
		users, total, err := a.st.ListUsers(ctx, "", "", limit, offset)
		if err != nil {
			return nil, 0, asSCIMError(err)
		}
		return userRecords(users), total, nil
	}
	matched, err := a.scanUsers(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	total := len(matched)
	if limit <= 0 || offset >= total {
		return nil, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return userRecords(matched[offset:end]), total, nil
}

func (a *scimStore) scanUsers(ctx context.Context, f *scim.Filter) ([]model.User, error) {
	matched := make([]model.User, 0, 8)
	for page := 0; page < scimMaxScan; page++ {
		users, total, err := a.st.ListUsers(ctx, f.Value, "", scimMaxPage, page*scimMaxPage)
		if err != nil {
			return nil, asSCIMError(err)
		}
		for _, u := range users {
			if f.MatchesUser(u.Username, u.Email) {
				matched = append(matched, u)
			}
		}
		if len(users) < scimMaxPage || (page+1)*scimMaxPage >= total {
			break
		}
	}
	return matched, nil
}

func (a *scimStore) CreateUser(ctx context.Context, in scim.NewUser) (scim.UserRecord, error) {
	u, err := a.st.CreateUser(ctx, model.CreateUserInput{
		Username:    in.UserName,
		DisplayName: in.DisplayName,
		Email:       in.Email,
	}, a.actor(ctx))
	if err != nil {
		return scim.UserRecord{}, asSCIMError(err)
	}
	return toSCIMUser(u), nil
}

func (a *scimStore) GetUser(ctx context.Context, id string) (scim.UserRecord, error) {
	uid, err := parseSCIMID(id)
	if err != nil {
		return scim.UserRecord{}, err
	}
	u, err := a.st.GetUser(ctx, uid)
	if err != nil {
		return scim.UserRecord{}, asSCIMError(err)
	}
	return toSCIMUser(u), nil
}

func (a *scimStore) UpdateUser(ctx context.Context, id string, in scim.UserUpdate) (scim.UserRecord, error) {
	uid, err := parseSCIMID(id)
	if err != nil {
		return scim.UserRecord{}, err
	}
	u, err := a.st.UpdateUser(ctx, uid, model.UpdateUserInput{DisplayName: in.DisplayName, Email: in.Email}, a.actor(ctx))
	if err != nil {
		return scim.UserRecord{}, asSCIMError(err)
	}
	return toSCIMUser(u), nil
}

func (a *scimStore) SetUserActive(ctx context.Context, id string, active bool) (scim.UserRecord, error) {
	uid, err := parseSCIMID(id)
	if err != nil {
		return scim.UserRecord{}, err
	}
	var u model.User
	if active {
		u, err = a.st.EnableUser(ctx, uid, a.actor(ctx))
	} else {
		u, err = a.st.DisableUser(ctx, uid, a.actor(ctx))
	}
	if err != nil {
		return scim.UserRecord{}, asSCIMError(err)
	}
	return toSCIMUser(u), nil
}
