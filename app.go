package main

import (
	"context"
	"errors"
	"fmt"

	"yoke/internal/profiles"
	"yoke/internal/s3"
)

// App is the Wails binding layer between the frontend and the
// profile store / S3 client.
type App struct {
	ctx     context.Context
	store   *profiles.Store
	client  *s3.Client
	initErr error
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.store, a.initErr = profiles.NewStore()
}

func (a *App) requireStore() error {
	if a.initErr != nil {
		return fmt.Errorf("profile store unavailable: %w", a.initErr)
	}
	if a.store == nil {
		return errors.New("profile store not initialised")
	}
	return nil
}

func (a *App) ListProfiles() ([]profiles.Profile, error) {
	if err := a.requireStore(); err != nil {
		return nil, err
	}
	return a.store.List(), nil
}

// SaveProfile creates or updates a profile. An empty secretKey on an
// existing profile keeps the stored secret.
func (a *App) SaveProfile(p profiles.Profile, secretKey string) (profiles.Profile, error) {
	if err := a.requireStore(); err != nil {
		return profiles.Profile{}, err
	}
	return a.store.Save(p, secretKey)
}

func (a *App) DeleteProfile(id string) error {
	if err := a.requireStore(); err != nil {
		return err
	}
	return a.store.Delete(id)
}

// Connect opens an S3 session for the given profile and verifies it
// by listing the bucket.
func (a *App) Connect(id string) error {
	if err := a.requireStore(); err != nil {
		return err
	}
	p, err := a.store.Get(id)
	if err != nil {
		return err
	}
	secret, err := a.store.Secret(id)
	if err != nil {
		return err
	}
	client, err := s3.Connect(s3.Config{
		Endpoint:  p.Endpoint,
		AccessKey: p.AccessKey,
		SecretKey: secret,
		Bucket:    p.Bucket,
		Region:    p.Region,
	})
	if err != nil {
		return err
	}
	a.client = client
	return nil
}

func (a *App) Disconnect() {
	a.client = nil
}

// List returns one page of the current bucket's listing under prefix.
func (a *App) List(prefix, token string) (s3.ListPage, error) {
	if a.client == nil {
		return s3.ListPage{}, errors.New("not connected")
	}
	return a.client.List(prefix, token, 500)
}
