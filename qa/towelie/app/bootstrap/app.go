package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"github.com/rboucheron/ai-labs/qa/towelie/app/commands"
	"github.com/rboucheron/ai-labs/qa/towelie/app/database/migrations"
	"github.com/rboucheron/ai-labs/qa/towelie/app/database/schema"
	"github.com/rboucheron/ai-labs/qa/towelie/app/database/seeders"
	"github.com/rboucheron/ai-labs/qa/towelie/app/jobs"
	"github.com/rboucheron/ai-labs/qa/towelie/app/listeners"
	"github.com/rboucheron/ai-labs/qa/towelie/app/routes"
	"github.com/rboucheron/ai-labs/qa/towelie/app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			API:    routes.API,
			Health: "/up",
		},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}
