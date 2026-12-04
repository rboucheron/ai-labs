package feature_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/rboucheron/ai-labs/qa/towelie/app/bootstrap"
	"github.com/rboucheron/ai-labs/qa/towelie/app/tests"
)

func TestTheAPIReportsLaravelsVersion(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/version").AssertOK().AssertJSON(map[string]string{"laravel": laravel.Version})
}

func TestTheRootDoesNotServeWebPages(t *testing.T) {
	laraveltest.New(t, bootstrap.Options()).Get("/").AssertNotFound()
}
