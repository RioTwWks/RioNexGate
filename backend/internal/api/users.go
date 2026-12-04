package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"rionexgate/internal/db"
	"rionexgate/internal/models"

	"github.com/go-chi/chi/v5"
)

type UserDTO struct {
	ID                uint      `json:"id"`
	UUID              string    `json:"uuid"`
	TelegramUsername  string    `json:"telegram_username"`
	TelegramID        *int64    `json:"telegram_id,omitempty"`
	TrafficGB         int64     `json:"traffic_gb"`
	UsedGB            float64   `json:"used_gb"`
	ExpiresAt         time.Time `json:"expires_at"`
	Active            bool      `json:"active"`
	EntryNodeID       *uint     `json:"entry_node_id,omitempty"`
	ExitNodeID        *uint     `json:"exit_node_id,omitempty"`
	ExitNodeIDs       []uint    `json:"exit_node_ids,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	SubscriptionToken string    `json:"subscription_token,omitempty"`
	SubscriptionURL   string    `json:"subscription_url,omitempty"`
}

func toUserDTO(u models.User) UserDTO {
	return UserDTO{
		ID:                u.ID,
		UUID:              u.UUID,
		TelegramUsername:  u.TelegramUsername,
		TelegramID:        u.TelegramID,
		TrafficGB:         u.TrafficGB,
		UsedGB:            float64(u.UsedBytes) / (1024 * 1024 * 1024),
		ExpiresAt:         u.ExpiresAt,
		Active:            u.Active,
		EntryNodeID:       u.EntryNodeID,
		ExitNodeID:        u.ExitNodeID,
		CreatedAt:         u.CreatedAt,
		SubscriptionToken: u.SubscriptionToken,
	}
}

func (h *Handler) enrichUserDTO(r *http.Request, dto UserDTO) UserDTO {
	if dto.SubscriptionToken == "" {
		token, err := h.db.EnsureSubscriptionToken(dto.ID)
		if err == nil && token != "" {
			dto.SubscriptionToken = token
		}
	}
	if dto.SubscriptionToken != "" {
		dto.SubscriptionURL = h.subscriptionURL(r, dto.SubscriptionToken)
	}
	if rows, err := h.db.ListUserExits(dto.ID); err == nil && len(rows) > 0 {
		ids := make([]uint, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.NodeID)
		}
		dto.ExitNodeIDs = ids
		if dto.ExitNodeID == nil && len(ids) > 0 {
			id := ids[0]
			dto.ExitNodeID = &id
		}
	} else if dto.ExitNodeID != nil {
		dto.ExitNodeIDs = []uint{*dto.ExitNodeID}
	}
	// Prefer higher of stored used_bytes and RioNexTunnel client reports.
	if clientBytes, err := h.db.ClientReportedBytesForUser(dto.ID); err == nil && clientBytes > 0 {
		clientGB := float64(clientBytes) / (1024 * 1024 * 1024)
		if clientGB > dto.UsedGB {
			dto.UsedGB = clientGB
		}
	}
	return dto
}

type CreateUserRequest struct {
	TelegramUsername string `json:"telegram_username"`
	TelegramID       *int64 `json:"telegram_id"`
	TrafficGB        int64  `json:"traffic_gb"`
	ExpireDays       int    `json:"expire_days"`
}

type UpdateUserRequest struct {
	TelegramUsername *string    `json:"telegram_username"`
	TelegramID       *int64     `json:"telegram_id"`
	TrafficGB        *int64     `json:"traffic_gb"`
	ExpireDays       *int       `json:"expire_days"`
	Active           *bool      `json:"active"`
	ExpiresAt        *time.Time `json:"expires_at"`
	EntryNodeID      *uint      `json:"entry_node_id"`
	ExitNodeID       *uint      `json:"exit_node_id"`
	ClearChain       bool       `json:"clear_chain"`
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.db.ListUsers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	dtos := make([]UserDTO, len(users))
	for i, u := range users {
		dtos[i] = h.enrichUserDTO(r, toUserDTO(u))
	}
	writeJSON(w, http.StatusOK, dtos)
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.TrafficGB == 0 {
		req.TrafficGB = h.cfg.Limits.DefaultTrafficGB
	}
	if req.ExpireDays == 0 {
		req.ExpireDays = h.cfg.Limits.DefaultExpireDays
	}
	user, err := h.db.CreateUser(db.CreateUserInput{
		TelegramUsername: req.TelegramUsername,
		TelegramID:       req.TelegramID,
		TrafficGB:        req.TrafficGB,
		ExpireDays:       req.ExpireDays,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.core.Reload(); err != nil {
		writeError(w, http.StatusInternalServerError, "user created but reload failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, h.enrichUserDTO(r, toUserDTO(*user)))
}

func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
	user, err := h.getUserParam(r)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, h.enrichUserDTO(r, toUserDTO(*user)))
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	in := db.UpdateUserInput{
		TelegramUsername: req.TelegramUsername,
		TelegramID:       req.TelegramID,
		TrafficGB:        req.TrafficGB,
		Active:           req.Active,
		ExpiresAt:        req.ExpiresAt,
		EntryNodeID:      req.EntryNodeID,
		ExitNodeID:       req.ExitNodeID,
		ClearChain:       req.ClearChain,
	}
	if req.EntryNodeID != nil {
		node, err := h.db.GetNode(*req.EntryNodeID)
		if err != nil || node.Role != models.NodeRoleEntry {
			writeError(w, http.StatusBadRequest, "invalid entry node")
			return
		}
	}
	if req.ExitNodeID != nil {
		node, err := h.db.GetNode(*req.ExitNodeID)
		if err != nil || node.Role != models.NodeRoleExit {
			writeError(w, http.StatusBadRequest, "invalid exit node")
			return
		}
	}
	if req.ExpireDays != nil {
		t := time.Now().AddDate(0, 0, *req.ExpireDays)
		in.ExpiresAt = &t
	}
	user, err := h.db.UpdateUser(id, in)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	h.notifyUserDevicesRefresh(user.ID)
	if err := h.core.Reload(); err != nil {
		writeError(w, http.StatusInternalServerError, "updated but reload failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, h.enrichUserDTO(r, toUserDTO(*user)))
}

func (h *Handler) GetUserProfiles(w http.ResponseWriter, r *http.Request) {
	user, err := h.getUserParam(r)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	profiles, err := h.core.GetClientLinkProfiles(strconv.FormatUint(uint64(user.ID), 10))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type profileDTO struct {
		ID        string   `json:"id"`
		Name      string   `json:"name"`
		Transport string   `json:"transport"`
		Tags      []string `json:"tags"`
		Priority  int      `json:"priority"`
		Link      string   `json:"link"`
		Config    string   `json:"config,omitempty"`
	}
	dtos := make([]profileDTO, 0, len(profiles))
	for _, p := range profiles {
		tags := []string{}
		if p.Tags != "" {
			for _, t := range strings.Split(p.Tags, ",") {
				if trimmed := strings.TrimSpace(t); trimmed != "" {
					tags = append(tags, trimmed)
				}
			}
		}
		transport := p.Transport
		if transport == "tcp" && strings.Contains(p.Profile, "vision") {
			transport = "vision"
		}
		dtos = append(dtos, profileDTO{
			ID:        p.Profile,
			Name:      p.Profile,
			Transport: transport,
			Tags:      tags,
			Priority:  p.Priority,
			Link:      p.Link,
			Config:    p.Config,
		})
	}
	writeJSON(w, http.StatusOK, dtos)
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.db.DeleteUser(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := h.core.Reload(); err != nil {
		writeError(w, http.StatusInternalServerError, "deleted but reload failed: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetUserLink(w http.ResponseWriter, r *http.Request) {
	user, err := h.getUserParam(r)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	proto := r.URL.Query().Get("proto")
	if proto == "" {
		proto = "vless"
	}
	all := r.URL.Query().Get("all") == "true" || r.URL.Query().Get("profile") == "all"
	if all {
		profiles, err := h.core.GetClientLinkProfiles(strconv.FormatUint(uint64(user.ID), 10))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		link := ""
		if len(profiles) > 0 {
			link = profiles[0].Link
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"link":     link,
			"protocol": proto,
			"links":    profiles,
		})
		return
	}
	link, err := h.core.GetClientLink(strconv.FormatUint(uint64(user.ID), 10), proto)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"link": link, "protocol": proto})
}

func (h *Handler) GetUserQR(w http.ResponseWriter, r *http.Request) {
	user, err := h.getUserParam(r)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	proto := r.URL.Query().Get("proto")
	if proto == "" {
		proto = "vless"
	}
	link, err := h.core.GetClientLink(strconv.FormatUint(uint64(user.ID), 10), proto)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	png, err := generateQR(link)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(png)
}

func (h *Handler) getUserParam(r *http.Request) (*models.User, error) {
	id, err := parseID(chi.URLParam(r, "id"))
	if err != nil {
		return nil, err
	}
	return h.db.GetUser(id)
}

func parseID(s string) (uint, error) {
	id, err := strconv.ParseUint(s, 10, 64)
	return uint(id), err
}
