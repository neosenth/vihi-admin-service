package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type PrepareProfessionalImportRequest struct {
	InstagramHandle  string `json:"instagramHandle"`
	Username         string `json:"username"`
	ClaimPhone       string `json:"claimPhone"`
	FirstName        string `json:"firstName"`
	LastName         string `json:"lastName"`
	Bio              string `json:"bio"`
	ConsentReference string `json:"consentReference"`
	StaffID          string `json:"staffId"`
}
type PrepareProfessionalImportResponse struct {
	UserID  string `json:"userId"`
	Created bool   `json:"created"`
}
type ProfessionalImportAccount struct {
	UserID          string `json:"userId"`
	InstagramHandle string `json:"instagramHandle"`
	Username        string `json:"username"`
	ClaimPhone      string `json:"claimPhone"`
	Claimed         bool   `json:"claimed"`
}
type SetImportClaimPhoneRequest struct {
	UserID             string `json:"userId"`
	ExpectedClaimPhone string `json:"expectedClaimPhone"`
	ClaimPhone         string `json:"claimPhone"`
	StaffID            string `json:"staffId"`
}
type ProfessionalImportError struct{ Status int }

func (e *ProfessionalImportError) Error() string {
	return fmt.Sprintf("professional import request failed (%d)", e.Status)
}

func (c *UserClient) importHTTP(ctx context.Context, operation string, payload any, out any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/internal/professional-imports/"+operation, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Service-Name", c.serviceName)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return &ProfessionalImportError{Status: resp.StatusCode}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(out)
}
func (c *UserClient) PrepareProfessionalImport(ctx context.Context, in *PrepareProfessionalImportRequest) (*PrepareProfessionalImportResponse, error) {
	var out PrepareProfessionalImportResponse
	err := c.importHTTP(ctx, "prepare", in, &out)
	return &out, err
}
func (c *UserClient) GetProfessionalImport(ctx context.Context, handle string) (string, error) {
	var out PrepareProfessionalImportResponse
	err := c.importHTTP(ctx, "resolve", map[string]string{"instagramHandle": handle}, &out)
	if err != nil {
		return "", err
	}
	return out.UserID, nil
}

func (c *UserClient) LookupProfessionalImport(ctx context.Context, userID, handle string) (*ProfessionalImportAccount, error) {
	var out ProfessionalImportAccount
	in := map[string]string{}
	if userID != "" {
		in["userId"] = userID
	}
	if handle != "" {
		in["instagramHandle"] = handle
	}
	err := c.importHTTP(ctx, "account", in, &out)
	return &out, err
}
func (c *UserClient) SetProfessionalImportClaimPhone(ctx context.Context, in *SetImportClaimPhoneRequest) (*ProfessionalImportAccount, error) {
	var out ProfessionalImportAccount
	err := c.importHTTP(ctx, "claim-phone", in, &out)
	return &out, err
}
