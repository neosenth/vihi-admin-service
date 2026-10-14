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
type ProfessionalImportError struct{ Status int }

func (e *ProfessionalImportError) Error() string {
	return fmt.Sprintf("professional import request failed (%d)", e.Status)
}

func (c *UserClient) importHTTP(ctx context.Context, operation string, payload any) (*PrepareProfessionalImportResponse, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/internal/professional-imports/"+operation, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Service-Name", c.serviceName)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, &ProfessionalImportError{Status: resp.StatusCode}
	}
	var out PrepareProfessionalImportResponse
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *UserClient) PrepareProfessionalImport(ctx context.Context, in *PrepareProfessionalImportRequest) (*PrepareProfessionalImportResponse, error) {
	return c.importHTTP(ctx, "prepare", in)
}
func (c *UserClient) GetProfessionalImport(ctx context.Context, handle string) (string, error) {
	out, err := c.importHTTP(ctx, "resolve", map[string]string{"instagramHandle": handle})
	if err != nil {
		return "", err
	}
	return out.UserID, nil
}
