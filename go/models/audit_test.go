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
	"reflect"
	"testing"
	"time"
)

func auditTestJwt(t *testing.T, claims map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return header + "." + base64.RawURLEncoding.EncodeToString(body) + ".signature"
}

func TestAuditInfoJsonRoundtrip(t *testing.T) {
	ts := time.Date(2026, 12, 10, 8, 30, 15, 0, time.UTC)
	tests := []struct {
		name     string
		info     AuditInfo
		wantJson string
	}{
		{
			name: "all fields set",
			info: AuditInfo{
				Time:      ts,
				Actor:     AuditActor{Id: "u1", Name: "alice", Type: AuditActorUser, Client: "frontend"},
				RequestId: "req-1",
				Cause:     AuditCauseCascade,
			},
			wantJson: `{"time":"2026-12-10T08:30:15Z","actor":{"id":"u1","name":"alice","type":"user","client":"frontend"},"request_id":"req-1","cause":"cascade"}`,
		},
		{
			name: "empty optional fields are omitted",
			info: AuditInfo{
				Time:  ts,
				Actor: AuditActor{Id: "u1", Type: AuditActorUser},
			},
			wantJson: `{"time":"2026-12-10T08:30:15Z","actor":{"id":"u1","type":"user"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.info)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.wantJson {
				t.Fatalf("marshal mismatch\n got: %s\nwant: %s", got, tt.wantJson)
			}
			var back AuditInfo
			if err := json.Unmarshal(got, &back); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(back, tt.info) {
				t.Fatalf("roundtrip mismatch\n got: %+v\nwant: %+v", back, tt.info)
			}
		})
	}
}

func TestAuditActorFromJwt(t *testing.T) {
	userClaims := map[string]any{"sub": "user-1", "preferred_username": "alice", "azp": "frontend"}
	serviceClaims := map[string]any{"sub": "svc-1", "preferred_username": "service-account-meter", "azp": "meter-extractor"}

	tests := []struct {
		name    string
		token   string
		want    AuditActor
		wantErr bool
	}{
		{
			name:  "bearer prefix",
			token: "Bearer " + auditTestJwt(t, userClaims),
			want:  AuditActor{Id: "user-1", Name: "alice", Type: AuditActorUser, Client: "frontend"},
		},
		{
			name:  "bearer prefix is case-insensitive",
			token: "bearer " + auditTestJwt(t, userClaims),
			want:  AuditActor{Id: "user-1", Name: "alice", Type: AuditActorUser, Client: "frontend"},
		},
		{
			name:  "without bearer prefix",
			token: auditTestJwt(t, userClaims),
			want:  AuditActor{Id: "user-1", Name: "alice", Type: AuditActorUser, Client: "frontend"},
		},
		{
			name:  "service account by preferred_username prefix",
			token: auditTestJwt(t, serviceClaims),
			want:  AuditActor{Id: "svc-1", Name: "service-account-meter", Type: AuditActorService, Client: "meter-extractor"},
		},
		{
			name:    "missing sub",
			token:   auditTestJwt(t, map[string]any{"preferred_username": "alice"}),
			wantErr: true,
		},
		{
			name:    "empty sub",
			token:   auditTestJwt(t, map[string]any{"sub": ""}),
			wantErr: true,
		},
		{
			name:    "two segments",
			token:   "aaaa.bbbb",
			wantErr: true,
		},
		{
			name:    "payload is not valid base64",
			token:   "aaaa.!!!not-base64!!!.cccc",
			wantErr: true,
		},
		{
			name:    "payload is not valid json",
			token:   "aaaa." + base64.RawURLEncoding.EncodeToString([]byte("not json")) + ".cccc",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AuditActorFromJwt(tt.token)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got actor %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAsCascadeDoesNotMutateOriginal(t *testing.T) {
	original := AuditInfo{
		Time:      time.Date(2026, 12, 10, 8, 30, 15, 0, time.UTC),
		Actor:     AuditActor{Id: "u1", Type: AuditActorUser},
		RequestId: "req-3",
	}
	cascaded := original.AsCascade()

	if original.Cause != "" {
		t.Fatalf("original was mutated: Cause = %q", original.Cause)
	}
	if cascaded.Cause != AuditCauseCascade {
		t.Fatalf("copy Cause = %q, want %q", cascaded.Cause, AuditCauseCascade)
	}
	if cascaded.RequestId != original.RequestId || cascaded.Actor != original.Actor || !cascaded.Time.Equal(original.Time) {
		t.Fatalf("copy lost fields: %+v", cascaded)
	}
}
