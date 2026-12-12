package main

import (
	"log/slog"

	"github.com/BABAR-TAHSEEN55/ralph/internal/command"
	"github.com/BABAR-TAHSEEN55/ralph/internal/config"
	"github.com/BABAR-TAHSEEN55/ralph/internal/persistence"
	"github.com/BABAR-TAHSEEN55/ralph/internal/server"
)

func main() {
	slog.Info("Reading Conf file...")

	conf := config.ReadConf("./redis.conf")
	state := command.NewGlobalAppState(conf)

	if conf.AOFEnabled {
		slog.Info("Syncing AOF records...")
		state.SyncAOF()

	}
	if len(conf.Rdb) > 0 {

		slog.Info("Syncing RDB...")
		persistence.SyncRDB(conf)
	}

	server.ListenAndServe(state)
}
