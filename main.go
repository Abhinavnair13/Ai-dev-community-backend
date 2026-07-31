package main

import (
	commonutils "developer-community/backend/common/utils"
	"developer-community/backend/config"
	"developer-community/backend/internal/server"
)

func main() {
	appCtx := config.NewAppBuilder().
		WithAppConfig().
		WithAppContext().
		Build()

	srv := server.NewServer(appCtx).AddRoutes()
	srv.StartWorker()
	httpSrv := srv.Start()

	<-commonutils.WaitForTermination(httpSrv)
}
