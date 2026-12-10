/*
 * Copyright 2026 InfAI (CC SES)
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package models

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type AuditActorType string

const (
	AuditActorUser    AuditActorType = "user"
	AuditActorService AuditActorType = "service"
	AuditActorSystem  AuditActorType = "system"
	AuditActorUnknown AuditActorType = "unknown"
)

type AuditActor struct {
	Id     string         `json:"id"`
	Name   string         `json:"name,omitempty"`
	Type   AuditActorType `json:"type"`
	Client string         `json:"client,omitempty"`
}

// AuditCauseCascade marks an event that was caused by another event, e.g. a
// device command triggered by a meter-extractor apply.
const AuditCauseCascade = "cascade"

// AuditCauseResync marks an event that republishes a stored state without a
// recorded change, e.g. a sync retry of a record written before auditing
// existed. Its previous state is unknown, so it must not be read as a creation.
const AuditCauseResync = "resync"

type AuditInfo struct {
	Time      time.Time  `json:"time"`
	Actor     AuditActor `json:"actor"`
	RequestId string     `json:"request_id,omitempty"`
	Cause     string     `json:"cause,omitempty"`
}

// AuditActorFromJwt builds an AuditActor from the claims of a JWT. The token
// may carry a "Bearer " prefix (case-insensitive) or not.
//
// The signature is NOT verified here. The gateway verifies the token upstream
// before a request reaches a service; this function only reads the claims.
// Do not use it on tokens that have not passed that check.
func AuditActorFromJwt(token string) (AuditActor, error) {
	token = strings.TrimSpace(token)
	if len(token) >= len("Bearer ") && strings.EqualFold(token[:len("Bearer ")], "Bearer ") {
		token = token[len("Bearer "):]
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return AuditActor{}, errors.New("malformed jwt: expected 3 segments")
	}

	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return AuditActor{}, fmt.Errorf("malformed jwt payload: %w", err)
	}

	var claims struct {
		Sub               string `json:"sub"`
		PreferredUsername string `json:"preferred_username"`
		Azp               string `json:"azp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return AuditActor{}, fmt.Errorf("malformed jwt claims: %w", err)
	}
	if claims.Sub == "" {
		return AuditActor{}, errors.New("jwt has no sub claim")
	}

	actor := AuditActor{
		Id:     claims.Sub,
		Name:   claims.PreferredUsername,
		Type:   AuditActorUser,
		Client: claims.Azp,
	}
	if strings.HasPrefix(claims.PreferredUsername, "service-account-") {
		actor.Type = AuditActorService
	}
	return actor, nil
}

// SystemAuditInfo returns audit metadata for an action initiated by the
// platform itself rather than by a user or service.
func SystemAuditInfo(requestId string) AuditInfo {
	return AuditInfo{
		Time:      time.Now().UTC(),
		Actor:     AuditActor{Type: AuditActorSystem},
		RequestId: requestId,
	}
}

// ResyncAuditInfo is SystemAuditInfo with Cause set to AuditCauseResync.
func ResyncAuditInfo(requestId string) AuditInfo {
	a := SystemAuditInfo(requestId)
	a.Cause = AuditCauseResync
	return a
}

// AsCascade returns a copy of a with Cause set to AuditCauseCascade. The
// receiver is not modified.
func (a AuditInfo) AsCascade() AuditInfo {
	a.Cause = AuditCauseCascade
	return a
}
