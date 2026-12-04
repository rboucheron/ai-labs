package main

import (
	laravel "go.laravel.com"

	"github.com/rboucheron/ai-labs/qa/towelie/app/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
