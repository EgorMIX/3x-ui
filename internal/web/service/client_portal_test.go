package service

import (
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestPortalClientFieldError(t *testing.T) {
	stored := &model.ClientRecord{ForwardedPorts: "5000", Reverse: `{"tag":"own"}`}
	for _, tt := range []struct {
		name    string
		current *model.ClientRecord
		client  model.Client
		wantErr string
	}{
		{name: "plain new client"},
		{name: "new client opening ports", client: model.Client{ForwardedPorts: portalPorts("8080")}, wantErr: "forwardedPorts"},
		{name: "new client naming an outbound", client: model.Client{Reverse: &model.ClientReverse{Tag: "direct"}}, wantErr: "reverse"},
		{name: "stored values sent back", current: stored, client: model.Client{ForwardedPorts: portalPorts(" 5000 "), Reverse: &model.ClientReverse{Tag: "own"}}},
		{name: "omitted ports", current: stored, client: model.Client{Reverse: &model.ClientReverse{Tag: "own"}}},
		{name: "cleared reverse", current: stored, wantErr: "reverse"},
		{name: "changed ports", current: stored, client: model.Client{ForwardedPorts: portalPorts("5000,5001")}, wantErr: "forwardedPorts"},
		{name: "changed reverse", current: stored, client: model.Client{Reverse: &model.ClientReverse{Tag: "direct"}}, wantErr: "reverse"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := portalClientFieldError(tt.current, tt.client)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected refusal: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want a refusal naming %s", err, tt.wantErr)
			}
		})
	}
}

func portalPorts(value string) *string { return &value }
