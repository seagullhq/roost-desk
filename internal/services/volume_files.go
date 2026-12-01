package services

import (
	"context"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// FileVolume is a volume the file browser can show.
type FileVolume struct {
	Service string
	Label   string // readable name of what it holds
	Path    string
}

var volumeLabels = map[string]map[string]string{
	"wordpress":   {"site": "Site files"},
	"ghost":       {"content": "Content"},
	"uptime-kuma": {"data": "App data"},
}

// databaseFiles identify the data folder of a database: all the patterns of one line
// must match. PostgreSQL 18 keeps its files two folders below.
var databaseFiles = [][]string{
	{"PG_VERSION"}, {"*/PG_VERSION"}, {"*/*/PG_VERSION"}, // PostgreSQL
	{"ibdata1"}, {"mysql.ibd"}, {"aria_log_control"}, // MySQL, MariaDB
	{"appendonlydir"}, {"appendonly.aof"}, {"dump.rdb"}, {"dump-*summary.dfs"}, // Redis and alike, Dragonfly
	{"WiredTiger.wt"},                  // MongoDB
	{"metadata", "store"},              // ClickHouse
	{"influxd.bolt"}, {"meta/meta.db"}, // InfluxDB 2 and 1
	{"node.lock", "_state"}, {"nodes/0/_state"}, // Elasticsearch, OpenSearch
	{"_dbs.couch"},                                       // CouchDB
	{"data/system", "commitlog"},                         // Cassandra
	{"databases/*/neostore"},                             // Neo4j
	{"data.ms"},                                          // Meilisearch
	{"raft_state.json", "collections"},                   // Qdrant
	{"mnesia/rabbit@*"},                                  // RabbitMQ
	{"member/snap/db"},                                   // etcd
	{"COCKROACHDB_DATA_FORMAT"}, {"STORAGE_MIN_VERSION"}, // CockroachDB
}

// editable reports whether the folder of a volume has files that aren't the data of a
// database. A volume without files is not: a database may be about to initialise it.
// What can't be read isn't either.
func editable(dir string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	// relative to the folder, so the characters of its path aren't part of a pattern
	missing := func(pattern string) bool {
		found, err := fs.Glob(root.FS(), pattern)
		return err != nil || len(found) == 0
	}
	for _, all := range databaseFiles {
		if !slices.ContainsFunc(all, missing) {
			return false
		}
	}
	found, seen := false, 0
	fs.WalkDir(root.FS(), ".", func(_ string, d fs.DirEntry, err error) error {
		if seen++; seen > 1000 {
			return fs.SkipAll
		}
		if err == nil && !d.IsDir() {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// FileVolumes lists the volumes with files a person can work on. The data of a
// database is left out: changing it while the database runs corrupts it. It is
// recognised from the template, else from the files inside.
func (m *Manager) FileVolumes(ctx context.Context) []FileVolume {
	all := m.Volumes(ctx)
	if len(all) == 0 {
		return nil
	}
	list, err := m.list()
	if err != nil {
		// without the templates a new, still empty database volume could be shown
		log.Println("services:", err)
		return nil
	}
	templates := map[string]string{}
	for _, s := range list {
		templates[s.ID] = s.Spec.Template
	}
	var out []FileVolume
	for _, v := range all {
		// podman-compose doesn't label a volume with its name in the Compose file
		name := strings.TrimPrefix(v.Name, "rd-"+v.Service+"_")
		template := templates[v.Service]
		if databaseTemplates[template] || (template != "" && name == "database") || !editable(v.Path) {
			continue
		}
		label := volumeLabels[template][name]
		if label == "" {
			label = name
		}
		out = append(out, FileVolume{v.Service, label, filepath.Clean(v.Path)})
	}
	return out
}
