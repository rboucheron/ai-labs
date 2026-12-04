package seeders

import (
	"context"

	laravel "go.laravel.com"

	"github.com/rboucheron/ai-labs/qa/towelie/app/database/factories"
	"github.com/rboucheron/ai-labs/qa/towelie/app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
}

func database(ctx context.Context) error {
	// _, err := factories.User.CreateMany(ctx, 10)

	_, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Email = "test@example.com"
	})

	return err
}
